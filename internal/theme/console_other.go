//go:build !windows

package theme

import "os"

// Console reads a Windows console's color table. Other systems have no
// such table, so it always reports false.
func Console(*os.File) (Theme, bool) { return Theme{}, false }
