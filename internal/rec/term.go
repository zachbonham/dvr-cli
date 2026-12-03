package rec

import (
	"os"

	"golang.org/x/term"
)

// IsTerminal reports whether f is connected to a terminal.
func IsTerminal(f *os.File) bool {
	return f != nil && term.IsTerminal(int(f.Fd()))
}

// TerminalSize returns the size of the terminal f is connected to.
func TerminalSize(f *os.File) (Size, bool) {
	if f == nil || !term.IsTerminal(int(f.Fd())) {
		return Size{}, false
	}
	cols, rows, err := term.GetSize(int(f.Fd()))
	if err != nil || cols <= 0 || rows <= 0 {
		return Size{}, false
	}
	return Size{Cols: cols, Rows: rows}, true
}

// MakeRaw puts the terminal f is connected to into raw mode, so every key
// press goes straight to the recorded program. On Windows this also turns
// on VT input, so keys such as arrows arrive as escape sequences. It
// returns a function that restores the previous mode. If f is nil or not a
// terminal it does nothing.
func MakeRaw(f *os.File) (restore func(), err error) {
	if f == nil || !term.IsTerminal(int(f.Fd())) {
		return func() {}, nil
	}
	state, err := term.MakeRaw(int(f.Fd()))
	if err != nil {
		return nil, err
	}
	return func() { term.Restore(int(f.Fd()), state) }, nil
}

// EnableVTOutput makes the terminal f is connected to draw escape sequences
// instead of printing them. Only the classic Windows console needs this;
// elsewhere it does nothing. It returns a function that restores the
// previous mode.
func EnableVTOutput(f *os.File) (restore func(), err error) {
	return enableVTOutput(f)
}
