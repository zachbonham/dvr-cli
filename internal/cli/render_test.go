package cli

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

// writeCast writes a short recording and returns its path.
func writeCast(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.cast")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := cast.NewWriter(f, cast.Header{Width: 20, Height: 3})
	if err != nil {
		t.Fatal(err)
	}
	ms := time.Millisecond
	w.Output(100*ms, []byte("$ "))
	w.Output(300*ms, []byte("echo hi\r\n"))
	w.Resize(400*ms, 30, 4)
	w.Output(500*ms, []byte("hi\r\n$ "))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRenderPNG(t *testing.T) {
	in := writeCast(t)
	dir := filepath.Join(t.TempDir(), "frames")
	code, _, stderr := run([]string{"render", "-png", dir, "-scale", "2", in, "out.gif"}, "")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "Wrote 5 frames to "+dir) {
		t.Errorf("stderr = %q", stderr)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"frame-00001-0ms.png", "frame-00002-100ms.png", "frame-00003-300ms.png",
		"frame-00004-400ms.png", "frame-00005-500ms.png",
	}
	if len(files) != len(want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
	for i, f := range files {
		if filepath.Base(f) != want[i] {
			t.Errorf("file %d = %s, want %s", i, filepath.Base(f), want[i])
		}
	}

	// Every frame is the size of the largest screen, 30x4.
	first := decodePNG(t, files[0]).Bounds()
	last := decodePNG(t, files[len(files)-1]).Bounds()
	if first != last || first.Dx() <= first.Dy() {
		t.Errorf("frame sizes %v and %v", first, last)
	}
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestRenderErrors(t *testing.T) {
	in := writeCast(t)
	dir := t.TempDir()
	notFont := filepath.Join(dir, "font.ttf")
	os.WriteFile(notFont, []byte("not a font"), 0o644)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing recording", []string{"-png", dir, filepath.Join(dir, "nope.cast"), "x.gif"}, "nope.cast"},
		{"not a recording", []string{"-png", dir, notFont, "x.gif"}, "font.ttf"},
		{"bad font", []string{"-png", dir, "-font", notFont, in, "x.gif"}, "font"},
		{"missing font", []string{"-png", dir, "-font", filepath.Join(dir, "nope.ttf"), in, "x.gif"}, "nope.ttf"},
		{"zero font size", []string{"-png", dir, "-font-size", "0", in, "x.gif"}, "-font-size must be positive"},
		{"zero scale", []string{"-png", dir, "-scale", "0", in, "x.gif"}, "-scale must be at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := run(append([]string{"render"}, tt.args...), "")
			if code != ExitError || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit %d, stderr %q; want exit %d mentioning %q", code, stderr, ExitError, tt.want)
			}
		})
	}
}
