// Package anim turns a recording into an animation: it edits the timing
// (trimming, idle limits, a frame rate cap), drops frames that change
// nothing, and encodes the result as a GIF.
package anim

import (
	"bytes"
	"errors"
	"image"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/render"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

// Defaults for Edit.
const (
	DefaultMaxIdle = 2 * time.Second
	DefaultFPS     = 30
	// MaxFPS is the highest frame rate GIF delays allow: browsers play
	// delays under 2/100 s as 10/100 s.
	MaxFPS = 50
	// EndHold is how long the last frame shows before the GIF loops.
	EndHold = 3 * time.Second
)

// Edit changes a recording's timing.
type Edit struct {
	// TrimStart cuts this much from the start; the screen at that moment
	// becomes the first frame.
	TrimStart time.Duration
	// TrimEnd cuts this much from the end.
	TrimEnd time.Duration
	// MaxIdle shortens pauses longer than this to this. Zero keeps them.
	MaxIdle time.Duration
	// FPS caps the frame rate: within each 1/FPS of a second only the
	// last screen is kept. Zero means DefaultFPS.
	FPS int
	// SkipBlankStart starts the animation when the screen first shows
	// something, instead of with the empty screen before it: a shell
	// takes a moment to start.
	SkipBlankStart bool
	// Crop makes the images only as big as the rows and columns the
	// recording uses (and the cursor visits), so a recording made in a
	// big window is not mostly empty.
	Crop bool
}

func (e Edit) validate() error {
	if e.TrimStart < 0 || e.TrimEnd < 0 || e.MaxIdle < 0 {
		return errors.New("trim and idle times must not be negative")
	}
	if e.FPS < 0 || e.FPS > MaxFPS {
		return errors.New("fps must be between 1 and 50")
	}
	return nil
}

// FrameFunc receives each distinct frame and the time it starts. The
// image is reused for the next frame, so it must not be kept.
type FrameFunc func(img *image.RGBA, start time.Duration) error

// Frames replays a recording, draws it with r and calls fn for each frame
// of the edited animation. Every image is the size of the recording's
// largest screen, or with Crop of the part it uses. It returns when the
// animation ends: the last frame's start plus EndHold.
func Frames(h cast.Header, events []cast.Event, r *render.Renderer, e Edit, fn FrameFunc) (time.Duration, error) {
	if err := e.validate(); err != nil {
		return 0, err
	}
	fps := e.FPS
	if fps == 0 {
		fps = DefaultFPS
	}
	slot := time.Second / time.Duration(fps)

	// The events that can change the screen, up to the trimmed end, and
	// the start of the frame slot each lands in after editing.
	var last time.Duration
	if len(events) > 0 {
		last = events[len(events)-1].Time
	}
	cutoff := last - e.TrimEnd
	var steps []cast.Event
	var slots []time.Duration
	var prevAt, out time.Duration // the previous step's time, before and after editing
	for _, ev := range events {
		if ev.Code != cast.Output && ev.Code != cast.Resize {
			continue
		}
		if ev.Time > cutoff {
			break
		}
		// Trimming: everything before TrimStart shows at time 0.
		at := max(ev.Time-e.TrimStart, 0)
		gap := at - prevAt
		if e.MaxIdle > 0 {
			gap = min(gap, e.MaxIdle)
		}
		out += gap
		prevAt = at
		steps = append(steps, ev)
		slots = append(slots, out/slot*slot)
	}

	cols, rows := render.MaxSize(h, events)
	if e.Crop {
		cols, rows = usedSize(h, steps)
	}
	bounds := image.Rectangle{Max: r.Size(cols, rows)}
	img, shown := image.NewRGBA(bounds), image.NewRGBA(bounds)
	haveShown := false
	var lastStart time.Duration
	t := vt.New(h.Width, h.Height)
	t.Dirty()

	// With SkipBlankStart, frames that look like the empty screen at the
	// start are dropped, and the first one that does not starts at 0.
	var blank *image.RGBA
	var offset time.Duration
	if e.SkipBlankStart {
		blank = image.NewRGBA(bounds)
		r.Draw(blank, t)
	}

	// frame draws the screen as the frame starting at start, unless it is
	// the same as the one before, which then just lasts longer.
	frame := func(start time.Duration) error {
		r.Draw(img, t)
		if blank != nil {
			if bytes.Equal(img.Pix, blank.Pix) {
				return nil
			}
			blank, offset = nil, start
		}
		if haveShown && bytes.Equal(img.Pix, shown.Pix) {
			return nil
		}
		img, shown = shown, img
		haveShown = true
		lastStart = start - offset
		return fn(shown, lastStart)
	}

	// Only the last screen in each slot is drawn: a step is drawn when
	// the screen changed since the last drawing and the next step is in a
	// later slot. The screen before any output starts at 0.
	dirty := true
	if len(slots) == 0 || slots[0] != 0 {
		if err := frame(0); err != nil {
			return 0, err
		}
		dirty = false
	}
	for k, ev := range steps {
		if ev.Code == cast.Output {
			t.Write([]byte(ev.Data))
		} else if cols, rows, err := cast.ParseSize(ev.Data); err == nil {
			t.Resize(cols, rows)
		}
		dirty = t.Dirty() || dirty
		if k+1 < len(steps) && slots[k+1] == slots[k] {
			continue
		}
		if dirty {
			if err := frame(slots[k]); err != nil {
				return 0, err
			}
			dirty = false
		}
	}
	return lastStart + EndHold, nil
}

// usedSize replays steps and returns the columns and rows that ever hold
// something visible or the cursor, counted from the top left.
func usedSize(h cast.Header, steps []cast.Event) (cols, rows int) {
	t := vt.New(h.Width, h.Height)
	cols, rows = 1, 1
	note := func() {
		w, ht := t.Size()
		for y := range ht {
			// From cols-1, in case a wide character starts there.
			for x := w - 1; x >= cols-1; x-- {
				if c := t.Cell(x, y); !blankCell(c) {
					cols = x + max(int(c.Width), 1) // a wide character's second half too
					break
				}
			}
			if y >= rows {
				for x := range w {
					if !blankCell(t.Cell(x, y)) {
						rows = y + 1
						break
					}
				}
			}
		}
		if c := t.Cursor(); c.Visible {
			cols, rows = max(cols, c.X+1), max(rows, c.Y+1)
		}
	}
	note()
	for _, ev := range steps {
		if ev.Code == cast.Output {
			t.Write([]byte(ev.Data))
		} else if c, r, err := cast.ParseSize(ev.Data); err == nil {
			t.Resize(c, r)
		}
		note()
	}
	return cols, rows
}

// blankCell reports whether a cell shows nothing: a space or nothing, on
// the default background, without lines drawn through or under it.
func blankCell(c vt.Cell) bool {
	if c.Text != "" && c.Text != " " {
		return false
	}
	return c.BG == (vt.Color{}) && c.Attrs&(vt.Inverse|vt.Underline|vt.Strike|vt.Overline) == 0
}
