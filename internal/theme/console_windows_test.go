//go:build windows

package theme

import (
	"testing"
	"unsafe"
)

func TestConsoleStructSize(t *testing.T) {
	// CONSOLE_SCREEN_BUFFER_INFOEX is 96 bytes; a wrong layout would make
	// the call fail or read the color table from the wrong place.
	if n := unsafe.Sizeof(consoleScreenBufferInfoEx{}); n != 96 {
		t.Errorf("struct size = %d, want 96", n)
	}
}

func TestFromConsole(t *testing.T) {
	// Campbell in console order (black, blue, green, cyan, red, magenta,
	// yellow, gray, then the bright ones), as COLORREF 0x00bbggrr.
	table := [16]uint32{
		0x0c0c0c, 0xda3700, 0x0ea113, 0xdd963a, 0x1f0fc5, 0x981788, 0x009cc1, 0xcccccc,
		0x767676, 0xff783b, 0x0cc616, 0xd6d661, 0x5648e7, 0x9e00b4, 0xa5f1f9, 0xf2f2f2,
	}
	// Default attributes: gray (7) on black (0).
	got := fromConsole(table, 0x07)
	if got != Default {
		t.Errorf("fromConsole(Campbell) =\n%+v\nwant Default (Campbell in ANSI order)\n%+v", got, Default)
	}

	// Attributes pick fg and bg from the table: bright white (15) on blue (1).
	got = fromConsole(table, 0x1f)
	if got.FG != Default.Palette[15] || got.BG != Default.Palette[4] {
		t.Errorf("fg/bg = %v/%v", got.FG, got.BG)
	}
}

func TestSwapRB(t *testing.T) {
	want := []int{0, 4, 2, 6, 1, 5, 3, 7, 8, 12, 10, 14, 9, 13, 11, 15}
	for i, w := range want {
		if got := swapRB(i); got != w {
			t.Errorf("swapRB(%d) = %d, want %d", i, got, w)
		}
	}
}
