// Package vt is a terminal emulator: it reads the bytes a program writes
// to a terminal and keeps the screen they draw. It covers what shells and
// full-screen programs use (xterm's cursor movement, erasing, scrolling
// regions, colors and attributes, the alternate screen, line drawing) but
// has no scrollback and sends no replies, since it only replays recordings.
package vt

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// ColorKind says how a Color is given.
type ColorKind uint8

const (
	ColorDefault ColorKind = iota // the theme's foreground or background
	ColorIndexed                  // one of the 256 indexed colors
	ColorRGB                      // a 24-bit color
)

// Color is a cell's foreground or background color.
type Color struct {
	Kind    ColorKind
	Index   uint8 // for ColorIndexed
	R, G, B uint8 // for ColorRGB
}

// Indexed returns indexed color i.
func Indexed(i uint8) Color { return Color{Kind: ColorIndexed, Index: i} }

// RGB returns a 24-bit color.
func RGB(r, g, b uint8) Color { return Color{Kind: ColorRGB, R: r, G: g, B: b} }

// Attr is a set of text attributes.
type Attr uint16

const (
	Bold Attr = 1 << iota
	Faint
	Italic
	Underline
	Blink
	Inverse
	Hidden
	Strike
	Overline
)

// Style is how a cell's text is drawn.
type Style struct {
	FG, BG Color
	Attrs  Attr
}

// Cell is one character cell. A wide character fills two cells: the first
// holds the text with Width 2, the second is empty with Width 0.
type Cell struct {
	Text  string // a character and any combining marks; "" is blank
	Width uint8
	Style
}

// blank is an empty cell in the given style. Erased cells keep the
// background color in effect, as xterm does.
func blank(s Style) Cell {
	return Cell{Width: 1, Style: Style{BG: s.BG}}
}

// CursorShape is the cursor's shape, set with DECSCUSR.
type CursorShape uint8

const (
	CursorBlock CursorShape = iota
	CursorUnderline
	CursorBar
)

// Cursor is the cursor's state.
type Cursor struct {
	X, Y    int
	Visible bool
	Shape   CursorShape
}

// cursor is the state DECSC saves.
type cursor struct {
	x, y     int
	style    Style
	wrapNext bool // the last column was written; the next character wraps
	origin   bool // DECOM: rows count from the scrolling region's top
	charsets [2]charset
	gl       int // which of charsets is in use
}

// widths measures characters. Ambiguous-width characters are narrow, as
// in most terminals outside East Asian locales; this does not depend on
// the locale dvr runs in, so a recording renders the same everywhere.
var widths = &runewidth.Condition{EastAsianWidth: false}

// Terminal is an emulated terminal screen.
type Terminal struct {
	cols, rows int
	main, alt  [][]Cell
	lines      [][]Cell // main or alt
	altActive  bool

	cur        cursor
	saved      [2]cursor // DECSC, for the main and alternate screens
	top, bot   int       // scrolling region, inclusive
	autowrap   bool
	insert     bool // IRM
	showCursor bool
	shape      CursorShape
	tabs       []bool
	last       rune // last printed character, for REP
	title      string

	p     parser
	dirty bool
}

// New returns a terminal of the given size, which must be at least 1x1.
func New(cols, rows int) *Terminal {
	t := &Terminal{}
	t.cols, t.rows = max(cols, 1), max(rows, 1)
	t.reset()
	return t
}

func (t *Terminal) reset() {
	t.main = newLines(t.cols, t.rows, Style{})
	t.alt = newLines(t.cols, t.rows, Style{})
	t.lines = t.main
	t.altActive = false
	t.cur = cursor{}
	t.saved = [2]cursor{}
	t.top, t.bot = 0, t.rows-1
	t.autowrap = true
	t.insert = false
	t.showCursor = true
	t.shape = CursorBlock
	t.resetTabs()
	t.last = 0
	t.title = ""
	t.dirty = true
}

func newLines(cols, rows int, s Style) [][]Cell {
	lines := make([][]Cell, rows)
	for i := range lines {
		lines[i] = newLine(cols, s)
	}
	return lines
}

func newLine(cols int, s Style) []Cell {
	line := make([]Cell, cols)
	for i := range line {
		line[i] = blank(s)
	}
	return line
}

func (t *Terminal) resetTabs() {
	t.tabs = make([]bool, t.cols)
	for i := 8; i < t.cols; i += 8 {
		t.tabs[i] = true
	}
}

// Size returns the terminal's size.
func (t *Terminal) Size() (cols, rows int) { return t.cols, t.rows }

// Cell returns the cell at column x, row y, counting from 0.
func (t *Terminal) Cell(x, y int) Cell { return t.lines[y][x] }

// Cursor returns the cursor's position and look.
func (t *Terminal) Cursor() Cursor {
	return Cursor{X: t.cur.x, Y: t.cur.y, Visible: t.showCursor, Shape: t.shape}
}

// Title returns the window title the program last set.
func (t *Terminal) Title() string { return t.title }

// Dirty reports whether anything that can change the screen has happened
// since the last call, and clears the flag.
func (t *Terminal) Dirty() bool {
	d := t.dirty
	t.dirty = false
	return d
}

// String returns the screen's text, one line per row, with trailing
// blanks removed.
func (t *Terminal) String() string {
	var b strings.Builder
	for y, line := range t.lines {
		var s strings.Builder
		for _, c := range line {
			switch {
			case c.Width == 0:
			case c.Text == "":
				s.WriteByte(' ')
			default:
				s.WriteString(c.Text)
			}
		}
		b.WriteString(strings.TrimRight(s.String(), " "))
		if y < len(t.lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// Resize changes the terminal's size. Lines are cut or padded, not
// re-wrapped. When rows are removed and the cursor would fall off the
// screen, lines scroll off the top instead, as in xterm, so the cursor
// stays on the line it was on.
func (t *Terminal) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	if cols == t.cols && rows == t.rows {
		return
	}
	resize := func(lines [][]Cell, shift int) [][]Cell {
		lines = lines[shift:]
		out := make([][]Cell, rows)
		for y := range out {
			line := newLine(cols, Style{})
			if y < len(lines) {
				copy(line, lines[y])
				// A wide character cut in half by the new edge is erased.
				if cols < t.cols && cols > 0 && line[cols-1].Width == 2 {
					line[cols-1] = blank(line[cols-1].Style)
				}
			}
			out[y] = line
		}
		return out
	}
	shift := max(t.cur.y-rows+1, 0)
	t.main = resize(t.main, shiftFor(t, false, shift))
	t.alt = resize(t.alt, shiftFor(t, true, shift))
	if t.altActive {
		t.lines = t.alt
	} else {
		t.lines = t.main
	}
	t.cur.y -= shift
	t.cols, t.rows = cols, rows
	t.top, t.bot = 0, rows-1
	t.cur.x = min(t.cur.x, cols-1)
	t.cur.y = min(max(t.cur.y, 0), rows-1)
	t.cur.wrapNext = false
	for i := range t.saved {
		t.saved[i].x = min(t.saved[i].x, cols-1)
		t.saved[i].y = min(t.saved[i].y, rows-1)
	}
	old := t.tabs
	t.resetTabs()
	copy(t.tabs, old)
	t.dirty = true
}

// shiftFor is how many lines scroll off the top of a screen on resize:
// only the active screen follows the cursor.
func shiftFor(t *Terminal, alt bool, shift int) int {
	if alt != t.altActive {
		return 0
	}
	return shift
}

// Write feeds output to the terminal. It never fails. Sequences and
// UTF-8 characters may be split across writes.
func (t *Terminal) Write(p []byte) (int, error) {
	t.p.feed(t, p)
	return len(p), nil
}

// print puts a character at the cursor and moves it on.
func (t *Terminal) print(r rune) {
	r = t.cur.charsets[t.cur.gl].mapRune(r)
	w := widths.RuneWidth(r)
	if w == 0 {
		t.combine(r)
		return
	}
	t.dirty = true
	t.last = r
	if t.cur.wrapNext && t.autowrap {
		t.cur.x = 0
		t.lineFeed()
	}
	t.cur.wrapNext = false
	if w == 2 && t.cur.x == t.cols-1 {
		if t.cols < 2 {
			return
		}
		if !t.autowrap {
			t.cur.x--
		} else {
			t.clearCell(t.cur.x, t.cur.y)
			t.cur.x = 0
			t.lineFeed()
		}
	}
	line := t.lines[t.cur.y]
	if t.insert {
		t.insertCells(w)
	}
	t.clearCell(t.cur.x, t.cur.y)
	if w == 2 {
		t.clearCell(t.cur.x+1, t.cur.y)
	}
	line[t.cur.x] = Cell{Text: string(r), Width: uint8(w), Style: t.cur.style}
	if w == 2 {
		line[t.cur.x+1] = Cell{Width: 0, Style: t.cur.style}
	}
	t.cur.x += w
	if t.cur.x >= t.cols {
		t.cur.x = t.cols - 1
		t.cur.wrapNext = t.autowrap
	}
}

// combine adds a zero-width character, such as a combining accent, to the
// character before the cursor.
func (t *Terminal) combine(r rune) {
	x, y := t.cur.x, t.cur.y
	if !t.cur.wrapNext {
		x--
	}
	if x < 0 {
		return
	}
	line := t.lines[y]
	if line[x].Width == 0 && x > 0 {
		x--
	}
	if line[x].Text == "" {
		return
	}
	line[x].Text += string(r)
	t.dirty = true
}

// clearCell blanks a cell, and the other half of a wide character it
// belongs to.
func (t *Terminal) clearCell(x, y int) {
	line := t.lines[y]
	switch {
	case line[x].Width == 2 && x+1 < t.cols:
		line[x+1] = blank(line[x+1].Style)
	case line[x].Width == 0 && x > 0:
		line[x-1] = blank(line[x-1].Style)
	}
	line[x] = blank(line[x].Style)
}

// eraseCells blanks cells [from, to) of row y in the current background.
func (t *Terminal) eraseCells(y, from, to int) {
	from, to = max(from, 0), min(to, t.cols)
	if from >= to {
		return
	}
	line := t.lines[y]
	// Erasing half of a wide character erases all of it.
	if line[from].Width == 0 && from > 0 {
		line[from-1] = blank(t.cur.style)
	}
	if to < t.cols && line[to].Width == 0 {
		line[to] = blank(t.cur.style)
	}
	for x := from; x < to; x++ {
		line[x] = blank(t.cur.style)
	}
}

func (t *Terminal) eraseLines(from, to int) {
	for y := max(from, 0); y < min(to, t.rows); y++ {
		t.eraseCells(y, 0, t.cols)
	}
}

// lineFeed moves the cursor down, scrolling at the bottom of the region.
func (t *Terminal) lineFeed() {
	switch {
	case t.cur.y == t.bot:
		t.scrollUp(1)
	case t.cur.y < t.rows-1:
		t.cur.y++
	}
}

// reverseIndex moves the cursor up, scrolling at the top of the region.
func (t *Terminal) reverseIndex() {
	switch {
	case t.cur.y == t.top:
		t.scrollDown(1)
	case t.cur.y > 0:
		t.cur.y--
	}
}

// scrollUp moves the scrolling region's lines up by n, adding blank lines
// at the bottom.
func (t *Terminal) scrollUp(n int) { t.scrollRegion(t.top, n) }

// scrollDown moves the scrolling region's lines down by n.
func (t *Terminal) scrollDown(n int) { t.scrollRegion(t.top, -n) }

// scrollRegion scrolls lines from..bot up by n, or down by -n.
func (t *Terminal) scrollRegion(from, n int) {
	if from < t.top || from > t.bot || n == 0 {
		return
	}
	size := t.bot - from + 1
	if n > size {
		n = size
	}
	if n < -size {
		n = -size
	}
	region := t.lines[from : t.bot+1]
	if n > 0 {
		copy(region, region[n:])
		for i := size - n; i < size; i++ {
			region[i] = newLine(t.cols, Style{BG: t.cur.style.BG})
		}
	} else {
		n = -n
		copy(region[n:], region[:size-n])
		for i := range n {
			region[i] = newLine(t.cols, Style{BG: t.cur.style.BG})
		}
	}
	t.dirty = true
}

// insertCells shifts the rest of the cursor's line right by n.
func (t *Terminal) insertCells(n int) {
	line := t.lines[t.cur.y]
	x := t.cur.x
	n = min(n, t.cols-x)
	if line[x].Width == 0 {
		t.clearCell(x, t.cur.y)
	}
	copy(line[x+n:], line[x:])
	for i := x; i < x+n; i++ {
		line[i] = blank(t.cur.style)
	}
	if last := t.cols - 1; line[last].Width == 2 {
		line[last] = blank(line[last].Style)
	}
}

// deleteCells removes n cells at the cursor, pulling the rest left.
func (t *Terminal) deleteCells(n int) {
	line := t.lines[t.cur.y]
	x := t.cur.x
	n = min(n, t.cols-x)
	t.clearCell(x, t.cur.y)
	if x+n < t.cols && line[x+n].Width == 0 {
		t.clearCell(x+n, t.cur.y)
	}
	copy(line[x:], line[x+n:])
	for i := t.cols - n; i < t.cols; i++ {
		line[i] = blank(t.cur.style)
	}
}

// moveTo puts the cursor at column x, row y, both clamped to the screen
// (and to the scrolling region in origin mode).
func (t *Terminal) moveTo(x, y int) {
	minY, maxY := 0, t.rows-1
	if t.cur.origin {
		y += t.top
		minY, maxY = t.top, t.bot
	}
	t.cur.x = min(max(x, 0), t.cols-1)
	t.cur.y = min(max(y, minY), maxY)
	t.cur.wrapNext = false
}

// setAltScreen switches between the main and alternate screens.
func (t *Terminal) setAltScreen(on, clear bool) {
	if on == t.altActive {
		return
	}
	t.altActive = on
	if on {
		t.lines = t.alt
		if clear {
			for y := range t.lines {
				t.lines[y] = newLine(t.cols, Style{})
			}
		}
	} else {
		t.lines = t.main
	}
	t.dirty = true
}

func (t *Terminal) screenIndex() int {
	if t.altActive {
		return 1
	}
	return 0
}

func (t *Terminal) saveCursor() { t.saved[t.screenIndex()] = t.cur }

func (t *Terminal) restoreCursor() {
	t.cur = t.saved[t.screenIndex()]
	t.cur.x = min(t.cur.x, t.cols-1)
	t.cur.y = min(t.cur.y, t.rows-1)
}

func (t *Terminal) tab(n int) {
	for ; n > 0 && t.cur.x < t.cols-1; n-- {
		t.cur.x++
		for t.cur.x < t.cols-1 && !t.tabs[t.cur.x] {
			t.cur.x++
		}
	}
	t.cur.wrapNext = false
}

func (t *Terminal) backTab(n int) {
	for ; n > 0 && t.cur.x > 0; n-- {
		t.cur.x--
		for t.cur.x > 0 && !t.tabs[t.cur.x] {
			t.cur.x--
		}
	}
	t.cur.wrapNext = false
}
