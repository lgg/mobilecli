package commands

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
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
