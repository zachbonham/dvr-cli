//go:build windows

package rec

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableVTOutput turns on VT processing for the console f is connected to.
// Windows Terminal already has it; the classic console host needs it.
func enableVTOutput(f *os.File) (restore func(), err error) {
	noop := func() {}
	if f == nil {
		return noop, nil
	}
	h := windows.Handle(f.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return noop, nil // not a console
	}
	want := mode | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN
	if want == mode {
		return noop, nil
	}
	if err := windows.SetConsoleMode(h, want); err != nil {
		return nil, err
	}
	return func() { windows.SetConsoleMode(h, mode) }, nil
}
