package commands

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"
)

const defaultMJPEGRecordingFPS = 10

func mjpegFPS(fps int) int {
	if fps == 0 {
		return defaultMJPEGRecordingFPS
	}
	return fps
}

const maxMJPEGFrame = 8 << 20

func recordingFFmpeg() (string, error) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, nil
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("DeviceKit broadcast app is absent; install FFmpeg on the host or place %s next to mobilecli to record from MJPEG", name)
	}
	return p, nil
}

// readMJPEGFrames keeps only the newest complete JPEG. Cancellation closes
// the HTTP body even if the device has stopped sending frames.
func readMJPEGFrames(ctx context.Context, url string, frames chan []byte, received *atomic.Int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("MJPEG returned HTTP %d", resp.StatusCode)
	}
	media, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "multipart/x-mixed-replace" || params["boundary"] == "" {
		return fmt.Errorf("invalid MJPEG content type")
	}
	reader := multipart.NewReader(resp.Body, params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return err
		}
		frame, err := io.ReadAll(io.LimitReader(part, maxMJPEGFrame+1))
		if err != nil {
			return err
		}
		if len(frame) > maxMJPEGFrame {
			return fmt.Errorf("MJPEG frame exceeds size limit")
		}
		if len(frame) < 4 || frame[0] != 0xff || frame[1] != 0xd8 {
			return fmt.Errorf("invalid JPEG frame")
		}
		received.Add(1)
		select {
		case frames <- frame:
		default:
			select {
			case <-frames:
			default:
			}
			select {
			case frames <- frame:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

func screenRecordMJPEG(deviceID, url string, req ScreenRecordRequest, progress *screenRecordProgress) *CommandResponse {
	release, err := claimNativeRecorder(deviceID)
	if err != nil {
		req.signalReady(err)
		return NewErrorResponse(err)
	}
	defer release()
	ffmpeg, err := recordingFFmpeg()
	if err != nil {
		req.signalReady(err)
		return NewErrorResponse(err)
	}
	result, err := recordMJPEGWithFFmpeg(ffmpeg, url, req, progress)
	if err != nil {
		req.signalReady(err)
		return NewErrorResponse(err)
	}
	return NewSuccessResponse(result)
}

// Encode a constant-rate video on the host; repeat the last frame when the
// phone is momentarily slow so the timeline tracks elapsed wall time.
func recordMJPEGWithFFmpeg(ffmpeg, url string, req ScreenRecordRequest, progress *screenRecordProgress) (ScreenRecordResponse, error) {
	var result ScreenRecordResponse
	fps := mjpegFPS(req.FPS)
	if fps < 1 || fps > 60 {
		return result, fmt.Errorf("invalid MJPEG recording fps: %d", fps)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	frames := make(chan []byte, 1)
	streamDone := make(chan error, 1)
	var received atomic.Int64
	go func() { streamDone <- readMJPEGFrames(ctx, url, frames, &received) }()

	startup := time.NewTimer(10 * time.Second)
	defer startup.Stop()
	var current []byte
	select {
	case current = <-frames:
	case err := <-streamDone:
		return result, fmt.Errorf("opening MJPEG stream: %w", err)
	case <-startup.C:
		return result, fmt.Errorf("timed out waiting for MJPEG frame")
	case <-req.StopChan:
		return result, fmt.Errorf("recording stopped before first frame")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(current))
	if err != nil {
		return result, fmt.Errorf("decode first MJPEG frame: %w", err)
	}
	w, h := cfg.Width/2*2, cfg.Height/2*2
	if w < 2 || h < 2 || w > 8192 || h > 8192 {
		return result, fmt.Errorf("invalid MJPEG frame dimensions")
	}

	temp, err := os.CreateTemp(filepath.Dir(req.OutputPath), ".screenrecord-*.mp4")
	if err != nil {
		return result, err
	}
	tmp := temp.Name()
	if err := temp.Close(); err != nil {
		_ = os.Remove(tmp)
		return result, err
	}
	defer os.Remove(tmp)

	// A fixed canvas also keeps the MP4 valid if the phone rotates.
	filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1", w, h, w, h)
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-nostats",
		"-f", "image2pipe", "-framerate", strconv.Itoa(fps), "-vcodec", "mjpeg", "-i", "pipe:0",
		"-an", "-filter_threads", "2", "-vf", filter, "-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-threads", "4", "-crf", "22", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-y", tmp)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return result, err
	}
	if err := cmd.Start(); err != nil {
		_ = pipe.Close()
		return result, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waited := false
	queue := make(chan []byte, fps*3)
	queueClosed := false
	closeQueue := func() {
		if !queueClosed {
			close(queue)
			queueClosed = true
		}
	}
	var queuedBytes atomic.Int64
	writeDone := make(chan error, 1)
	go func() {
		defer pipe.Close()
		for frame := range queue {
			if _, err := pipe.Write(frame); err != nil {
				writeDone <- err
				return
			}
			queuedBytes.Add(-int64(len(frame)))
		}
		writeDone <- nil
	}()
	defer func() {
		closeQueue()
		if !waited {
			_ = cmd.Process.Kill()
			<-done
		}
	}()

	// Bound the encoder backlog; capturing must never block on a slow encoder.
	// Keep the most recent source frame for each output tick, including repeats.
	count := 0
	enqueue := func(target int) bool {
		for count < target {
			if queuedBytes.Load()+int64(len(current)) > 64<<20 {
				return false
			}
			queuedBytes.Add(int64(len(current)))
			select {
			case queue <- current:
				count++
			default:
				queuedBytes.Add(-int64(len(current)))
				return false
			}
		}
		return true
	}
	if !enqueue(1) {
		return result, fmt.Errorf("starting FFmpeg: encoder queue is full")
	}
	start := time.Now()
	initialReceived := received.Load()
	lastFrame := start
	progress.started()
	progress.startTicker()
	defer progress.stopTicker()
	req.signalReady(nil)
	tick := time.NewTicker(time.Second / time.Duration(fps))
	defer tick.Stop()
	var limit <-chan time.Time
	var deadline time.Time
	if req.TimeLimit > 0 {
		deadline = start.Add(time.Duration(req.TimeLimit) * time.Second)
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		limit = timer.C
	}
	endReason := ""
capture:
	for {
		select {
		case <-req.StopChan:
			break capture
		case <-limit:
			break capture
		case frame := <-frames:
			current = frame
			lastFrame = time.Now()
		case <-streamDone:
			endReason = "stream_ended"
			break capture
		case err := <-done:
			waited = true
			return result, fmt.Errorf("FFmpeg exited before capture stopped: %v: %s", err, stderr.String())
		case err := <-writeDone:
			return result, fmt.Errorf("writing frame to FFmpeg: %v", err)
		case now := <-tick.C:
			if now.Sub(lastFrame) > 5*time.Second {
				endReason = "stream_ended"
				break capture
			}
			if !deadline.IsZero() && !now.Before(deadline) {
				break capture
			}
			target := int(now.Sub(start)*time.Duration(fps)/time.Second) + 1
			if req.TimeLimit > 0 {
				target = min(target, req.TimeLimit*fps)
			}
			if !enqueue(target) {
				endReason = "encoder_overload"
				break capture
			}
		}
	}
	sourceElapsed := time.Since(start)
	elapsed := sourceElapsed
	sourceFrames := received.Load() - initialReceived
	cancel()
	if !deadline.IsZero() && elapsed > deadline.Sub(start) {
		elapsed = deadline.Sub(start)
	}
	if endReason == "" {
		// Complete the final interval, even if stop arrived between frame ticks.
		target := int((elapsed*time.Duration(fps) + time.Second - 1) / time.Second)
		if !enqueue(target) {
			endReason = "encoder_overload"
		}
	}
	progress.recordingEnded()
	closeQueue()
	select {
	case err = <-done:
		waited = true
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		waited = true
		return result, fmt.Errorf("timed out finalizing MP4")
	}
	if err != nil {
		return result, fmt.Errorf("FFmpeg failed: %w: %s", err, stderr.String())
	}
	if writeErr := <-writeDone; writeErr != nil {
		return result, fmt.Errorf("writing frame to FFmpeg: %w", writeErr)
	}
	if info, err := os.Stat(tmp); err != nil || info.Size() == 0 {
		return result, fmt.Errorf("FFmpeg produced no MP4")
	}
	if err := os.Rename(tmp, req.OutputPath); err != nil {
		return result, fmt.Errorf("save MP4: %w", err)
	}
	duration := (time.Duration(count) * time.Second / time.Duration(fps)).Round(time.Millisecond)
	return ScreenRecordResponse{Output: req.OutputPath, FrameCount: count, Duration: duration.String(), SourceFrames: int(sourceFrames), SourceFPS: float64(sourceFrames) / sourceElapsed.Seconds(), EndReason: endReason}, nil
}
