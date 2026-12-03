package anim

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"strings"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/render"
	"github.com/zachbonham/dvr-cli/internal/theme"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

const ms = time.Millisecond

func newRenderer(t *testing.T) *render.Renderer {
	t.Helper()
	r, err := render.New(render.Options{Theme: theme.Default})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// typing is a recording of "abcdef" typed one key every 100ms, then a
// 5 second pause, then "!".
func typing() (cast.Header, []cast.Event) {
	h := cast.Header{Width: 10, Height: 2}
	var events []cast.Event
	for i, c := range "abcdef" {
		events = append(events, cast.Event{Time: time.Duration(i+1) * 100 * ms, Code: cast.Output, Data: string(c)})
	}
	events = append(events, cast.Event{Time: 5600 * ms, Code: cast.Output, Data: "!"})
	return h, events
}

// starts returns the start times of the frames Frames emits, with the
// text of each frame's screen.
func starts(t *testing.T, h cast.Header, events []cast.Event, e Edit) (string, time.Duration) {
	t.Helper()
	r := newRenderer(t)
	// Frames gives images; to know which screen each shows, replay the
	// recording alongside and match images to screens.
	screens := map[string]string{}
	render.Play(h, events, func(_ time.Duration, term *vt.Terminal) error {
		screens[string(r.Image(term).Pix)] = strings.TrimSpace(term.String())
		return nil
	})
	var got []string
	end, err := Frames(h, events, r, e, func(img *image.RGBA, start time.Duration) error {
		got = append(got, fmt.Sprintf("%v %q", start, screens[string(img.Pix)]))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(got, ", "), end
}

func TestFrames(t *testing.T) {
	h, events := typing()
	tests := []struct {
		name    string
		edit    Edit
		want    string
		wantEnd time.Duration
	}{
		{
			"no idle limit", Edit{FPS: 50},
			`0s "", 100ms "a", 200ms "ab", 300ms "abc", 400ms "abcd", 500ms "abcde", 600ms "abcdef", 5.6s "abcdef!"`,
			5600*ms + EndHold,
		},
		{
			"idle limit", Edit{FPS: 50, MaxIdle: time.Second},
			`0s "", 100ms "a", 200ms "ab", 300ms "abc", 400ms "abcd", 500ms "abcde", 600ms "abcdef", 1.6s "abcdef!"`,
			1600*ms + EndHold,
		},
		{
			// At 4 fps (250ms slots), keys land: a,b in [0,250) with the
			// blank screen; c,d in [250,500); e,f in [500,750).
			"fps cap", Edit{FPS: 4},
			`0s "ab", 250ms "abcd", 500ms "abcdef", 5.5s "abcdef!"`,
			5500*ms + EndHold,
		},
		{
			"trim start", Edit{FPS: 50, TrimStart: 350 * ms},
			// Times start a 20ms slot, so 50ms shows from 40ms.
			`0s "abc", 40ms "abcd", 140ms "abcde", 240ms "abcdef", 5.24s "abcdef!"`,
			5240*ms + EndHold,
		},
		{
			"trim end", Edit{FPS: 50, TrimEnd: 5100 * ms},
			`0s "", 100ms "a", 200ms "ab", 300ms "abc", 400ms "abcd", 500ms "abcde"`,
			500*ms + EndHold,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, end := starts(t, h, events, tt.edit)
			if got != tt.want {
				t.Errorf("frames:\n%s\nwant:\n%s", got, tt.want)
			}
			if end != tt.wantEnd {
				t.Errorf("end = %v, want %v", end, tt.wantEnd)
			}
		})
	}
}

func TestFramesMergesIdentical(t *testing.T) {
	// Writing a character and erasing it brings back the same screen.
	h := cast.Header{Width: 10, Height: 1}
	events := []cast.Event{
		{Time: 100 * ms, Code: cast.Output, Data: "a"},
		{Time: 200 * ms, Code: cast.Output, Data: "\b \b"},
		{Time: 300 * ms, Code: cast.Output, Data: "\x1b[H"}, // cursor already there
		{Time: 400 * ms, Code: cast.Output, Data: "b"},
	}
	got, _ := starts(t, h, events, Edit{FPS: 50})
	want := `0s "", 100ms "a", 200ms "", 400ms "b"`
	if got != want {
		t.Errorf("frames:\n%s\nwant:\n%s", got, want)
	}
}

func TestSkipBlankStart(t *testing.T) {
	// A shell that sets modes and clears the screen before its prompt.
	h := cast.Header{Width: 10, Height: 2}
	events := []cast.Event{
		{Time: 100 * ms, Code: cast.Output, Data: "\x1b[?1004h\x1b[2J\x1b[H"},
		{Time: 900 * ms, Code: cast.Output, Data: "$ "},
		{Time: 1500 * ms, Code: cast.Output, Data: "ls"},
	}
	got, end := starts(t, h, events, Edit{FPS: 50, SkipBlankStart: true})
	if want := `0s "$", 600ms "$ ls"`; got != want {
		t.Errorf("frames: %s, want %s", got, want)
	}
	if end != 600*ms+EndHold {
		t.Errorf("end = %v", end)
	}
}

func TestCrop(t *testing.T) {
	h := cast.Header{Width: 80, Height: 24}
	tests := []struct {
		name       string
		data       string
		cols, rows int
	}{
		{"text and cursor", "hello\r\nworld!", 7, 2},        // the cursor is after "world!"
		{"hidden cursor", "hello\r\nworld!\x1b[?25l", 6, 2}, // only the text
		{"wide character", "ab世\x1b[?25l", 4, 1},
		{"background", "\x1b[3;10H\x1b[44m \x1b[m\x1b[?25l", 10, 3},
		{"trailing spaces", "hi    \x1b[?25l", 2, 1},
		{"cleared", "a lot of text|\x1b[2J\x1b[H\x1b[?25l", 14, 1}, // text and cursor were shown before the clear
	}
	r := newRenderer(t)
	cw, ch := r.CellSize()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// "|" splits the data into events a second apart.
			var events []cast.Event
			for i, d := range strings.Split(tt.data, "|") {
				events = append(events, cast.Event{Time: time.Duration(i+1) * time.Second, Code: cast.Output, Data: d})
			}
			var size image.Point
			_, err := Frames(h, events, r, Edit{Crop: true}, func(img *image.RGBA, _ time.Duration) error {
				size = img.Bounds().Size()
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if want := r.Size(tt.cols, tt.rows); size != want {
				t.Errorf("size = %v, want %v (%dx%d cells of %dx%d)", size, want, tt.cols, tt.rows, cw, ch)
			}
		})
	}
}

func TestEditErrors(t *testing.T) {
	h, events := typing()
	r := newRenderer(t)
	for _, e := range []Edit{{FPS: 51}, {FPS: -1}, {MaxIdle: -1}, {TrimStart: -1}, {TrimEnd: -1}} {
		if _, err := Frames(h, events, r, e, func(*image.RGBA, time.Duration) error { return nil }); err == nil {
			t.Errorf("Frames accepted %+v", e)
		}
	}
}

func TestPaletteExact(t *testing.T) {
	h := histogram{}
	for i := range 10 {
		h[color.RGBA{uint8(i), 0, 0, 0xff}] = i + 1
	}
	pal := h.palette(255)
	if len(pal) != 10 || pal[0] != (color.RGBA{9, 0, 0, 0xff}) {
		t.Errorf("palette = %v, want all 10 colors, most common first", pal)
	}
}

func TestPaletteReduces(t *testing.T) {
	h := histogram{}
	bg := color.RGBA{0x0c, 0x0c, 0x0c, 0xff}
	h[bg] = 1_000_000
	for r := range 32 {
		for g := range 32 {
			h[color.RGBA{uint8(r * 8), uint8(g * 8), 0x80, 0xff}] = 1 + r
		}
	}
	pal := h.palette(255)
	if len(pal) != 255 {
		t.Fatalf("palette has %d colors, want 255", len(pal))
	}
	if pal[0] != bg {
		t.Errorf("most common color %v not kept exactly: %v", bg, pal[0])
	}
	// Deterministic.
	again := h.palette(255)
	for i := range pal {
		if pal[i] != again[i] {
			t.Fatalf("palette differs between runs at %d", i)
		}
	}
	// Every color maps to a near one.
	m := newMapper(pal)
	for c := range h {
		p := pal[m.index(c)]
		if d := absDiff(c.R, p.R) + absDiff(c.G, p.G) + absDiff(c.B, p.B); d > 48 {
			t.Errorf("%v maps to %v", c, p)
		}
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestChanged(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 10, 10))
	b := image.NewRGBA(a.Bounds())
	if r := changed(a, b); !r.Empty() {
		t.Errorf("changed(same) = %v", r)
	}
	b.Set(2, 3, color.White)
	b.Set(7, 5, color.White)
	if r, want := changed(a, b), image.Rect(2, 3, 8, 6); r != want {
		t.Errorf("changed = %v, want %v", r, want)
	}
}

func TestGIF(t *testing.T) {
	h, events := typing()
	events = append(events, cast.Event{Time: 5700 * ms, Code: cast.Output, Data: "\r\n\x1b[1;31mred\x1b[0m ┌─┐"})
	h.Theme = theme.Default.Cast()
	r := newRenderer(t)
	var buf bytes.Buffer
	stats, err := GIF(&buf, h, events, r, Edit{MaxIdle: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Frames != len(g.Image) || len(g.Image) != 9 {
		t.Errorf("frames: stats %d, gif %d, want 9", stats.Frames, len(g.Image))
	}
	if g.LoopCount != 0 {
		t.Errorf("LoopCount = %d, want 0 (forever)", g.LoopCount)
	}
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	// 1.7s of recording with idle limited, plus the end hold.
	if want := int((1700*ms + EndHold) / (10 * ms)); total != want {
		t.Errorf("total delay = %d cs, want %d", total, want)
	}
	// At the default 30 fps, times start a 33.3ms slot.
	if d := 1700*ms + EndHold - stats.Duration; d < 0 || d >= time.Second/DefaultFPS {
		t.Errorf("duration = %v", stats.Duration)
	}

	size := r.Size(10, 2)
	if b := g.Image[0].Bounds(); b != (image.Rectangle{Max: size}) {
		t.Errorf("first frame %v, want the whole screen %v", b, size)
	}
	if b := g.Image[1].Bounds(); b.Dx() >= size.X/2 {
		t.Errorf("second frame %v is not just the changed part", b)
	}

	// Playing the frames over each other gives the last screen.
	canvas := image.NewRGBA(image.Rectangle{Max: size})
	for _, frame := range g.Image {
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
	}
	term := vt.New(10, 2)
	for _, e := range events {
		term.Write([]byte(e.Data))
	}
	want := r.Image(term)
	bad := 0
	for i := 0; i < len(want.Pix); i += 4 {
		if absDiff(want.Pix[i], canvas.Pix[i])+absDiff(want.Pix[i+1], canvas.Pix[i+1])+absDiff(want.Pix[i+2], canvas.Pix[i+2]) > 24 {
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%d pixels of the played GIF differ from the last screen", bad)
	}
}

func TestGIFEmpty(t *testing.T) {
	r := newRenderer(t)
	var buf bytes.Buffer
	stats, err := GIF(&buf, cast.Header{Width: 5, Height: 1}, nil, r, Edit{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Frames != 1 {
		t.Errorf("frames = %d, want 1 (the blank screen)", stats.Frames)
	}
}
