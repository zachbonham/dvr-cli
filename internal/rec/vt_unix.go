//go:build unix

package rec

import "os"

// enableVTOutput has nothing to do on Unix, where terminals always
// interpret escape sequences.
func enableVTOutput(*os.File) (restore func(), err error) {
	return func() {}, nil
}
