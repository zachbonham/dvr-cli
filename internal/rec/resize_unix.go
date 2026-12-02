//go:build unix

package rec

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// WatchResize reports size changes of the terminal f is connected to,
// using SIGWINCH, until ctx is done.
func WatchResize(ctx context.Context, f *os.File) <-chan Size {
	sizes := make(chan Size, 1)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGWINCH)

	go func() {
		defer signal.Stop(sig)
		for {
			select {
			case <-sig:
				if s, ok := TerminalSize(f); ok {
					// Keep only the newest size if the reader is behind.
					select {
					case <-sizes:
					default:
					}
					sizes <- s
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return sizes
}
