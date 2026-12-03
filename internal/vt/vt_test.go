package vt

import (
	"strings"
	"testing"
)

// screen runs input through a terminal and returns it.
func screen(cols, rows int, input string) *Terminal {
	t := New(cols, rows)
	t.Write([]byte(input))
	return t
}

func TestText(t *testing.T) {
	tests := []struct {
		name       string
		cols, rows int
		input      string
		want       string
	}{
		{"plain", 10, 2, "hello", "hello\n"},
		{"crlf", 10, 3, "one\r\ntwo\r\nthree", "one\ntwo\nthree"},
		{"lf keeps column", 10, 2, "ab\ncd", "ab\n  cd"},
		{"wrap", 4, 3, "abcdef", "abcd\nef\n"},
		{"no wrap until next char", 4, 2, "abcd\r\nx", "abcd\nx"},
		{"scroll", 5, 2, "1\r\n2\r\n3", "2\n3"},
		{"backspace", 10, 1, "abc\b\bX", "aXc"},
		{"backspace after last column", 3, 1, "abc\bX", "aXc"},
		{"tab", 20, 1, "a\tb\tc", "a       b       c"},
		{"tab stops at edge", 10, 1, "a\t\t\tb", "a        b"},
		{"cursor position", 10, 3, "\x1b[2;5Hx", "\n    x\n"},
		{"cursor moves", 10, 3, "\x1b[3;3H\x1b[Aa\x1b[2Db\x1b[Cc\x1b[Bd", "\n bac\n    d"},
		{"cha and vpa", 10, 3, "\x1b[5Ga\x1b[3db", "    a\n\n     b"},
		{"cnl cpl", 10, 3, "ab\x1b[2Ec\x1b[Fd", "ab\nd\nc"},
		{"erase line right", 10, 1, "abcdef\x1b[3D\x1b[K", "abc"},
		{"erase line left", 10, 1, "abcdef\x1b[3D\x1b[1K", "    ef"},
		{"erase line all", 10, 1, "abcdef\x1b[2K", ""},
		{"erase display below", 5, 3, "aaaaa\r\nbbbbb\r\nccccc\x1b[2;3H\x1b[J", "aaaaa\nbb\n"},
		{"erase display above", 5, 3, "aaaaa\r\nbbbbb\r\nccccc\x1b[2;3H\x1b[1J", "\n   bb\nccccc"},
		{"erase display all", 5, 2, "aaaaa\r\nbbbbb\x1b[2J", "\n"},
		{"erase chars", 10, 1, "abcdef\x1b[1;2H\x1b[3X", "a   ef"},
		{"insert chars", 10, 1, "abcdef\x1b[1;2H\x1b[2@", "a  bcdef"},
		{"delete chars", 10, 1, "abcdef\x1b[1;2H\x1b[2P", "adef"},
		{"insert mode", 10, 1, "abc\x1b[1;2H\x1b[4hX\x1b[4lY", "aXYc"},
		{"insert lines", 3, 3, "a\r\nb\r\nc\x1b[2;1H\x1b[L", "a\n\nb"},
		{"delete lines", 3, 3, "a\r\nb\r\nc\x1b[1;1H\x1b[M", "b\nc\n"},
		{"scroll up", 3, 3, "a\r\nb\r\nc\x1b[S", "b\nc\n"},
		{"scroll down", 3, 3, "a\r\nb\r\nc\x1b[T", "\na\nb"},
		{"scroll region", 3, 4, "a\r\nb\r\nc\r\nd\x1b[2;3r\x1b[3;1H\nx", "a\nc\nx\nd"},
		{"reverse index at top", 3, 3, "a\r\nb\x1b[H\x1bMx", "x\na\nb"},
		{"reverse index in region", 3, 4, "a\r\nb\r\nc\r\nd\x1b[2;3r\x1b[2;1H\x1bMx", "a\nx\nb\nd"},
		{"save restore", 10, 2, "ab\x1b7\r\nxy\x1b8c", "abc\nxy"},
		{"csi save restore", 10, 2, "ab\x1b[s\r\nxy\x1b[uc", "abc\nxy"},
		{"repeat", 10, 1, "a\x1b[3b", "aaaa"},
		{"next line", 10, 2, "ab\x1bEc", "ab\nc"},
		{"index", 10, 2, "ab\x1bDc", "ab\n  c"},
		{"line drawing", 10, 1, "\x1b(0lqk\x1b(Bq", "┌─┐q"},
		{"shift out", 10, 1, "\x1b)0a\x0eq\x0fq", "a─q"},
		{"reset", 10, 2, "abc\r\ndef\x1bcx", "x\n"},
		{"wide", 10, 1, "a世b", "a世b"},
		{"wide wraps early", 3, 2, "ab世", "ab\n世"},
		{"overwrite wide half", 10, 1, "世\x1b[1;2Hx", " x"},
		{"combining", 10, 1, "e\u0301x", "e\u0301x"},
		{"combining at wrap", 2, 2, "ae\u0301", "ae\u0301\n"},
		{"osc ignored", 10, 1, "\x1b]0;title\x07a\x1b]2;t2\x1b\\b", "ab"},
		{"dcs ignored", 10, 1, "\x1bPq#0;2;0;0;0\x1b\\a", "a"},
		{"cancel", 10, 1, "\x1b[3\x18a", "a"},
		{"unknown sequences", 10, 1, "\x1b[>4;1m\x1b[?2004ha\x1b[5n", "a"},
		{"controls inside csi", 10, 2, "a\x1b[\r1Cb", "ab\n"},
		{"origin mode", 5, 4, "\x1b[2;3r\x1b[?6h\x1b[1;1Hx\x1b[9;1Hy", "\nx\ny\n"},
		{"no autowrap", 3, 2, "\x1b[?7labcdef", "abf\n"},
		{"decaln", 2, 2, "\x1b#8", "EE\nEE"},
		{"invalid utf8", 10, 1, "a\xffb", "a\ufffdb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := screen(tt.cols, tt.rows, tt.input).String()
			if got != tt.want {
				t.Errorf("screen =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestSplitWrites(t *testing.T) {
	// Every split point of a sequence and a multi-byte character gives the
	// same screen as one write.
	input := "\x1b[1;31m世\x1b]0;t\x1b\\é\x1b[2;3Hx"
	want := screen(10, 3, input)
	for i := range len(input) {
		term := New(10, 3)
		term.Write([]byte(input[:i]))
		term.Write([]byte(input[i:]))
		if term.String() != want.String() || term.Cell(0, 0) != want.Cell(0, 0) {
			t.Fatalf("split at %d:\n%q\nwant\n%q", i, term.String(), want.String())
		}
	}
}

func TestStyle(t *testing.T) {
	tests := []struct {
		input string
		want  Style
	}{
		{"\x1b[1;3;4;7;9m", Style{Attrs: Bold | Italic | Underline | Inverse | Strike}},
		{"\x1b[2;5;8;53m", Style{Attrs: Faint | Blink | Hidden | Overline}},
		{"\x1b[1m\x1b[0m", Style{}},
		{"\x1b[1;2m\x1b[22m", Style{}},
		{"\x1b[4m\x1b[4:0m", Style{}},
		{"\x1b[4:3m", Style{Attrs: Underline}},
		{"\x1b[31;42m", Style{FG: Indexed(1), BG: Indexed(2)}},
		{"\x1b[91;102m", Style{FG: Indexed(9), BG: Indexed(10)}},
		{"\x1b[31m\x1b[39m", Style{}},
		{"\x1b[38;5;200;48;5;17m", Style{FG: Indexed(200), BG: Indexed(17)}},
		{"\x1b[38;2;1;2;3;1m", Style{FG: RGB(1, 2, 3), Attrs: Bold}},
		{"\x1b[38:2::1:2:3;4m", Style{FG: RGB(1, 2, 3), Attrs: Underline}},
		{"\x1b[38:2:1:2:3m", Style{FG: RGB(1, 2, 3)}},
		{"\x1b[48:5:99m", Style{BG: Indexed(99)}},
		{"\x1b[58;2;9;9;9;1m", Style{Attrs: Bold}},
		{"\x1b[38;2;300;0;0m", Style{FG: RGB(255, 0, 0)}},
		{"\x1b[38;5m", Style{}},
		{"\x1b[m", Style{}},
	}
	for _, tt := range tests {
		term := screen(10, 1, tt.input+"x")
		if got := term.Cell(0, 0).Style; got != tt.want {
			t.Errorf("%q: style = %+v, want %+v", tt.input, got, tt.want)
		}
	}
}

func TestEraseUsesBackground(t *testing.T) {
	term := screen(4, 2, "\x1b[44m\x1b[2J")
	if c := term.Cell(3, 1); c.BG != Indexed(4) || c.FG != (Color{}) {
		t.Errorf("erased cell = %+v, want blue background", c)
	}
}

func TestWideCells(t *testing.T) {
	term := screen(10, 1, "世")
	if c := term.Cell(0, 0); c.Text != "世" || c.Width != 2 {
		t.Errorf("lead cell = %+v", c)
	}
	if c := term.Cell(1, 0); c.Width != 0 {
		t.Errorf("continuation cell = %+v", c)
	}
	if c := term.Cursor(); c.X != 2 {
		t.Errorf("cursor x = %d, want 2", c.X)
	}
}

func TestAltScreen(t *testing.T) {
	term := screen(10, 2, "main\x1b[?1049h\x1b[Halt")
	if got := term.String(); got != "alt\n" {
		t.Errorf("alt screen = %q", got)
	}
	term.Write([]byte("\x1b[?1049l"))
	if got := term.String(); got != "main\n" {
		t.Errorf("after leaving = %q", got)
	}
	if c := term.Cursor(); c.X != 4 || c.Y != 0 {
		t.Errorf("cursor = %+v, want restored to 4,0", c)
	}
	// Entering again starts with a clear screen.
	term.Write([]byte("\x1b[?1049h"))
	if got := term.String(); got != "\n" {
		t.Errorf("alt screen not cleared: %q", got)
	}
}

func TestCursor(t *testing.T) {
	term := screen(10, 2, "\x1b[?25l\x1b[5 q")
	if c := term.Cursor(); c.Visible || c.Shape != CursorBar {
		t.Errorf("cursor = %+v, want hidden bar", c)
	}
	term.Write([]byte("\x1b[?25h\x1b[4 q"))
	if c := term.Cursor(); !c.Visible || c.Shape != CursorUnderline {
		t.Errorf("cursor = %+v, want visible underline", c)
	}
}

func TestTitle(t *testing.T) {
	if got := screen(10, 1, "\x1b]2;my title\x07").Title(); got != "my title" {
		t.Errorf("title = %q", got)
	}
}

func TestResize(t *testing.T) {
	term := screen(5, 3, "abcde\r\nfghij\r\nklm")
	term.Resize(3, 3)
	if got := term.String(); got != "abc\nfgh\nklm" {
		t.Errorf("narrower = %q", got)
	}
	term.Resize(4, 2)
	// The cursor was on the last row, so the top row scrolls off.
	if got := term.String(); got != "fgh\nklm" {
		t.Errorf("shorter = %q", got)
	}
	if c := term.Cursor(); c.Y != 1 || c.X != 2 {
		t.Errorf("cursor = %+v, want 2,1", c)
	}
	term.Resize(6, 4)
	if got := term.String(); got != "fgh\nklm\n\n" {
		t.Errorf("larger = %q", got)
	}
	term.Write([]byte("\x1b[4;1Hlast"))
	if got := term.String(); !strings.HasSuffix(got, "\nlast") {
		t.Errorf("can't write to new rows: %q", got)
	}
}

func TestResizeCutsWideChar(t *testing.T) {
	term := screen(4, 1, "ab世")
	term.Resize(3, 1)
	if got := term.String(); got != "ab" {
		t.Errorf("screen = %q, want the cut character erased", got)
	}
}

func TestDirty(t *testing.T) {
	term := New(10, 1)
	term.Dirty()
	term.Write([]byte("\x07\x1b]0;t\x07"))
	if term.Dirty() {
		t.Error("BEL and OSC marked the screen dirty")
	}
	term.Write([]byte("a"))
	if !term.Dirty() {
		t.Error("printing did not mark the screen dirty")
	}
	if term.Dirty() {
		t.Error("Dirty did not clear the flag")
	}
}

func TestNoPanics(t *testing.T) {
	// Out-of-range and odd parameters on a tiny screen.
	inputs := []string{
		"\x1b[999;999H\x1b[999@\x1b[999P\x1b[999L\x1b[999M\x1b[999X\x1b[999S\x1b[999T",
		"\x1b[0;0r\x1b[5;2r\x1b[1;99r\n\n\n\x1bM\x1bM\x1bM",
		"世世世世\x1b[1;1H\x1b[P\x1b[@\x1b[X",
		"\x1b[99b\x1b[99Z\x1b[99I\x1b[3g\t\t",
		"\x1b[?6h\x1b[99A\x1b[99B\x1b[?6l\x1b[?1049l\x1b[?1047h\x1b[?1047l",
		"\x1b[" + strings.Repeat("1;", 100) + "m\x1b[38:2m\x1b[38;2;1m",
		"\u0301\u0301\x1b[1;1H\u0301",
	}
	for _, size := range [][2]int{{1, 1}, {2, 1}, {3, 2}} {
		for _, in := range inputs {
			term := screen(size[0], size[1], in)
			term.Resize(1, 1)
			term.Resize(5, 5)
			term.Write([]byte(in))
		}
	}
}
