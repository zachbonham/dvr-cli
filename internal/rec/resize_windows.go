//go:build windows

package rec

import (
	"context"
	"os"
)

// WatchResize is not implemented on Windows yet (M2 polls for size
// changes). It returns nil, which Record treats as "no resizes".
func WatchResize(context.Context, *os.File) <-chan Size { return nil }
