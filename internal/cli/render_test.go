package cli

import (
	"image"
	"image/gif"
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
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "frames")
	out := filepath.Join(tmp, "out.gif")
	// Flags after the arguments work too.
	code, _, stderr := run([]string{"render", "-png", dir, "-scale", "2", in, out, "-fps", "50", "-crop=false"}, "")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	// The empty screen before the first output is left out, so the
	// animation starts at 100ms. The resize at 400ms shows nothing new, so
	// its frame is merged.
	if !strings.Contains(stderr, "Wrote "+out+": 3 frames, 3.4s, ") {
		t.Errorf("stderr = %q", stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 {
		t.Errorf("GIF has %d frames, want 3", len(g.Image))
	}
	if leftovers, _ := filepath.Glob(filepath.Join(tmp, ".dvr-*")); len(leftovers) > 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"frame-00001-0ms.png", "frame-00002-200ms.png", "frame-00003-400ms.png",
	}
	if len(files) != len(want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
	for i, f := range files {
		if filepath.Base(f) != want[i] {
			t.Errorf("file %d = %s, want %s", i, filepath.Base(f), want[i])
		}
	}

	// Without cropping, every frame is the size of the largest screen,
	// 30x4; with it, the GIF is only as wide as "echo hi".
	first := decodePNG(t, files[0]).Bounds()
	last := decodePNG(t, files[len(files)-1]).Bounds()
	if first != last || first.Dx() <= first.Dy() {
		t.Errorf("frame sizes %v and %v", first, last)
	}
	cropped := filepath.Join(tmp, "cropped.gif")
	if code, _, stderr := run([]string{"render", "-scale", "2", in, cropped}, ""); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	f, err = os.Open(cropped)
	if err != nil {
		t.Fatal(err)
	}
	c, err := gif.DecodeConfig(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if c.Width >= first.Dx() || c.Height >= first.Dy() {
		t.Errorf("cropped GIF is %dx%d, full size %v", c.Width, c.Height, first.Size())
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
		{"fps too high", []string{"-fps", "60", in, "x.gif"}, "-fps must be between 1 and 50"},
		{"output folder missing", []string{in, filepath.Join(dir, "no", "x.gif")}, "no"},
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

func TestSecondsFlag(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"2", 2 * time.Second, true},
		{"0.5", 500 * time.Millisecond, true},
		{"1.5s", 1500 * time.Millisecond, true},
		{"250ms", 250 * time.Millisecond, true},
		{"0", 0, true},
		{"-1", 0, false},
		{"-1s", 0, false},
		{"soon", 0, false},
	}
	for _, tt := range tests {
		var s seconds
		err := s.Set(tt.in)
		if (err == nil) != tt.ok || (tt.ok && time.Duration(s) != tt.want) {
			t.Errorf("Set(%q) = %v, %v; want %v, ok %v", tt.in, time.Duration(s), err, tt.want, tt.ok)
		}
	}
	s := seconds(1500 * time.Millisecond)
	if got := s.String(); got != "1.5" {
		t.Errorf("String = %q, want 1.5", got)
	}
}
