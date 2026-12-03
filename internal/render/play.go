package render

import (
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

// Play replays a recording through a terminal. It calls frame with the
// screen at the start and after each moment the screen may have changed.
// Events at the same time are applied together. It stops at frame's first
// error.
func Play(h cast.Header, events []cast.Event, frame func(at time.Duration, t *vt.Terminal) error) error {
	t := vt.New(h.Width, h.Height)
	t.Dirty()
	if err := frame(0, t); err != nil {
		return err
	}
	for i, e := range events {
		switch e.Code {
		case cast.Output:
			t.Write([]byte(e.Data))
		case cast.Resize:
			if cols, rows, err := cast.ParseSize(e.Data); err == nil {
				t.Resize(cols, rows)
			}
		}
		if i+1 < len(events) && events[i+1].Time == e.Time {
			continue
		}
		if t.Dirty() {
			if err := frame(e.Time, t); err != nil {
				return err
			}
		}
	}
	return nil
}

// MaxSize is the largest screen a recording has, in columns and rows. The
// images of a recording that was resized are all this size, so they can
// make one animation.
func MaxSize(h cast.Header, events []cast.Event) (cols, rows int) {
	cols, rows = max(h.Width, 1), max(h.Height, 1)
	for _, e := range events {
		if e.Code != cast.Resize {
			continue
		}
		if c, r, err := cast.ParseSize(e.Data); err == nil {
			cols, rows = max(cols, c), max(rows, r)
		}
	}
	return cols, rows
}
