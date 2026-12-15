package video

import (
	"bytes"
	"errors"
	apierror "feedsys/internal/errors"
	"image/jpeg"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func requireFFmpeg(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffprobe", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required for the media integration test", tool)
		}
	}
}

func TestSaveUploadMidpointCover(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mp4")
	// Only the middle second is green. Both ends of the video are red.
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-nostdin", "-v", "error",
		"-f", "lavfi", "-i", "color=c=red:s=960x540:r=10:d=3",
		"-vf", "drawbox=color=lime:t=fill:enable='between(t,1,2)'",
		"-c:v", "mpeg4", "-threads", "1", source)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create sample: %v: %s", err, out)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0"), data[:len(data)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1"), data[len(data)/2:], 0o600); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "upload")
	if err := saveUpload(t.Context(), dir, 2, base); err != nil {
		t.Fatal(err)
	}
	if merged, err := os.ReadFile(base + ".mp4"); err != nil || !bytes.Equal(merged, data) {
		t.Fatalf("unexpected merged video: %v", err)
	}
	cover, err := os.ReadFile(base + ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(cover))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 640 || b.Dy() != 360 {
		t.Fatalf("unexpected cover dimensions: %v", b)
	}
	r, g, b, _ := img.At(320, 180).RGBA()
	if g < 50000 || r > 10000 || b > 10000 {
		t.Fatalf("expected a green midpoint, got RGB(%d, %d, %d)", r, g, b)
	}
	if err := CreateCover(t.Context(), base+".mp4"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected to skip existing cover, got %v", err)
	}
}

func TestFailedCoverPreservesChunks(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int
	}{
		{"invalid MP4", http.StatusBadRequest},
		{"missing FFmpeg", http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.want == http.StatusServiceUnavailable {
				t.Setenv("PATH", dir)
			} else {
				requireFFmpeg(t)
			}
			chunk := filepath.Join(dir, "0")
			if err := os.WriteFile(chunk, []byte("bad MP4"), 0o600); err != nil {
				t.Fatal(err)
			}
			base := filepath.Join(dir, "upload")
			err := saveUpload(t.Context(), dir, 1, base)
			if got := apierror.ClassifyHTTPStatus(err); got != tc.want {
				t.Fatalf("want HTTP %d, got %d: %v", tc.want, got, err)
			}
			for _, suffix := range []string{".mp4", ".jpg"} {
				if _, err := os.Stat(base + suffix); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("partial file %s was not cleaned up: %v", suffix, err)
				}
			}
			if data, err := os.ReadFile(chunk); err != nil || string(data) != "bad MP4" {
				t.Fatalf("expected original chunk for retry: %v", err)
			}
		})
	}
}
