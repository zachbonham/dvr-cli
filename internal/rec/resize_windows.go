//go:build windows

package rec

import (
	"context"
	"os"
	"time"
)

// resizePoll is how often WatchResize checks the console size. Windows has
// no resize signal for console programs, so it polls.
const resizePoll = 250 * time.Millisecond

// WatchResize reports size changes of the console f is connected to until
// ctx is done.
func WatchResize(ctx context.Context, f *os.File) <-chan Size {
	sizes := make(chan Size, 1)
	last, _ := TerminalSize(f)

	go func() {
		tick := time.NewTicker(resizePoll)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				s, ok := TerminalSize(f)
				if !ok || s == last {
					continue
				}
				last = s
				// Keep only the newest size if the reader is behind.
				select {
				case <-sizes:
				default:
				}
				sizes <- s
			case <-ctx.Done():
				return
			}
		}
	}()
	return sizes
}
