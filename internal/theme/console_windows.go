//go:build windows

package theme

import (
	"image/color"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetConsoleScreenBufferInfoEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleScreenBufferInfoEx")

// consoleScreenBufferInfoEx is CONSOLE_SCREEN_BUFFER_INFOEX.
type consoleScreenBufferInfoEx struct {
	Size                uint32
	BufferSize          windows.Coord
	CursorPosition      windows.Coord
	Attributes          uint16
	Window              windows.SmallRect
	MaximumWindowSize   windows.Coord
	PopupAttributes     uint16
	FullscreenSupported int32
	ColorTable          [16]uint32 // COLORREF: 0x00bbggrr
}

// Console reads the color table of the Windows console f is connected to.
// Windows terminals sit behind a console host that answers or drops the
// OSC color queries itself, so this is the fallback when Query gets no
// colors. In the classic console window it is exactly what the user sees;
// behind a ConPTY it is whatever table the host terminal gave the console.
func Console(f *os.File) (Theme, bool) {
	if f == nil {
		return Theme{}, false
	}
	var info consoleScreenBufferInfoEx
	info.Size = uint32(unsafe.Sizeof(info))
	r, _, _ := procGetConsoleScreenBufferInfoEx.Call(f.Fd(), uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return Theme{}, false
	}
	return fromConsole(info.ColorTable, info.Attributes), true
}

// fromConsole converts a console color table and default attributes.
// Console color indexes put blue in bit 0 and red in bit 2, the reverse of
// ANSI, so the two bits are swapped.
func fromConsole(table [16]uint32, attrs uint16) Theme {
	var t Theme
	for ansi := range t.Palette {
		t.Palette[ansi] = colorref(table[swapRB(ansi)])
	}
	t.FG = colorref(table[attrs&0xf])
	t.BG = colorref(table[(attrs>>4)&0xf])
	return t
}

func swapRB(i int) int {
	return i&^0b101 | (i&1)<<2 | (i>>2)&1
}

func colorref(c uint32) color.RGBA {
	return color.RGBA{R: uint8(c), G: uint8(c >> 8), B: uint8(c >> 16), A: 0xff}
}
