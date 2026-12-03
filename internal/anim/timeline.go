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
// largest screen. It returns when the animation ends: the last frame's
// start plus EndHold.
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

	bounds := image.Rectangle{Max: r.Size(render.MaxSize(h, events))}
	img, shown := image.NewRGBA(bounds), image.NewRGBA(bounds)
	haveShown := false
	var lastStart time.Duration
	t := vt.New(h.Width, h.Height)
	t.Dirty()
	// frame draws the screen as the frame starting at start, unless it is
	// the same as the one before, which then just lasts longer.
	frame := func(start time.Duration) error {
		r.Draw(img, t)
		if haveShown && bytes.Equal(img.Pix, shown.Pix) {
			return nil
		}
		img, shown = shown, img
		haveShown = true
		lastStart = start
		return fn(shown, start)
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
