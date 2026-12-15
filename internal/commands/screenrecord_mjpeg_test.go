package commands

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestMJPEGRecordingFFmpeg(t *testing.T) {
	ffmpeg, err := recordingFFmpeg()
	if err != nil {
		t.Skip(err)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 64, 96)), nil); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", jpg.Len())
				w.Write(jpg.Bytes())
				fmt.Fprint(w, "\r\n")
				w.(http.Flusher).Flush()
			}
		}
	}))
	defer srv.Close()
	for _, manual := range []bool{false, true} {
		stop := make(chan struct{})
		ready := make(chan error, 1)
		req := ScreenRecordRequest{OutputPath: filepath.Join(t.TempDir(), "out.mp4"), TimeLimit: 1, StopChan: stop, Ready: ready, Silent: true}
		if manual {
			req.TimeLimit = 0
			go func() { <-ready; time.Sleep(600 * time.Millisecond); close(stop) }()
		}
		got, err := recordMJPEGWithFFmpeg(ffmpeg, srv.URL, req, newScreenRecordProgress(req))
		if err != nil {
			t.Fatal(err)
		}
		if got.FrameCount < 4 {
			t.Fatalf("too few frames: %+v", got)
		}
		b, err := os.ReadFile(req.OutputPath)
		if err != nil || !bytes.Contains(b, []byte("ftyp")) || !bytes.Contains(b, []byte("moov")) {
			t.Fatalf("invalid MP4: %v", err)
		}
	}
}

func TestMJPEGRecordingRates(t *testing.T) {
	ffmpeg, err := recordingFFmpeg()
	if err != nil {
		t.Skip(err)
	}
	var images [][]byte
	for n := 0; n < 4; n++ {
		img := image.NewRGBA(image.Rect(0, 0, 828, 1792))
		for y := 0; y < 1792; y++ {
			for x := 0; x < 828; x++ {
				i := y*img.Stride + x*4
				img.Pix[i] = uint8((x/8 + n*25) % 256)
				img.Pix[i+1] = uint8((y/8 + n*40) % 256)
				img.Pix[i+2] = uint8((x + y + n*45) % 256)
				img.Pix[i+3] = 255
			}
		}
		var jpg bytes.Buffer
		if err := jpeg.Encode(&jpg, img, &jpeg.Options{Quality: 60}); err != nil {
			t.Fatal(err)
		}
		images = append(images, jpg.Bytes())
	}

	for _, fps := range []int{10, 15, 24, 30, 60} {
		t.Run(fmt.Sprint(fps), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
				ticker := time.NewTicker(time.Second / time.Duration(fps))
				defer ticker.Stop()
				n := 0
				for {
					select {
					case <-r.Context().Done():
						return
					case <-ticker.C:
						jpg := images[n%len(images)]
						n++
						if _, err := fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(jpg)); err != nil {
							return
						}
						if _, err := w.Write(jpg); err != nil {
							return
						}
						if _, err := fmt.Fprint(w, "\r\n"); err != nil {
							return
						}
						w.(http.Flusher).Flush()
					}
				}
			}))
			defer srv.Close()
			req := ScreenRecordRequest{OutputPath: filepath.Join(t.TempDir(), "out.mp4"), TimeLimit: 2, FPS: fps, Silent: true}
			start := time.Now()
			got, err := recordMJPEGWithFFmpeg(ffmpeg, srv.URL, req, newScreenRecordProgress(req))
			if err != nil {
				t.Fatal(err)
			}
			if got.FrameCount != fps*2 || got.SourceFrames < fps || got.SourceFPS <= 0 || got.EndReason != "" {
				t.Fatalf("unexpected result: %+v", got)
			}
			if output, err := exec.Command(ffmpeg, "-v", "error", "-i", req.OutputPath, "-f", "null", "-").CombinedOutput(); err != nil {
				t.Fatalf("invalid MP4: %v: %s", err, output)
			}
			t.Logf("target=%d encoded=%d source=%d sourceFPS=%.2f duration=%s wall=%s", fps, got.FrameCount, got.SourceFrames, got.SourceFPS, got.Duration, time.Since(start))
		})
	}
}
