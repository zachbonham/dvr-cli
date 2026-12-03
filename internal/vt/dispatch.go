package vt

import "strings"

// control runs a C0 control character.
func (t *Terminal) control(r rune) {
	switch r {
	case '\b':
		t.cur.wrapNext = false
		if t.cur.x > 0 {
			t.cur.x--
		}
	case '\t':
		t.tab(1)
	case '\n', '\v', '\f':
		t.lineFeed()
		t.cur.wrapNext = false
	case '\r':
		t.cur.x = 0
		t.cur.wrapNext = false
	case 0x0e: // SO
		t.cur.gl = 1
	case 0x0f: // SI
		t.cur.gl = 0
	default:
		return // BEL and the rest change nothing on screen
	}
	t.dirty = true
}

// escape runs ESC followed by intermediates and a final character.
func (t *Terminal) escape(inter []byte, r rune) {
	t.dirty = true
	if len(inter) == 1 {
		switch inter[0] {
		case '(', ')':
			t.cur.charsets[inter[0]-'('] = designate(r)
		case '#':
			if r == '8' { // DECALN: fill the screen with E
				for _, line := range t.lines {
					for x := range line {
						line[x] = Cell{Text: "E", Width: 1}
					}
				}
			}
		}
		return
	}
	if len(inter) > 0 {
		return
	}
	switch r {
	case '7':
		t.saveCursor()
	case '8':
		t.restoreCursor()
	case 'D': // IND
		t.lineFeed()
	case 'E': // NEL
		t.cur.x = 0
		t.lineFeed()
		t.cur.wrapNext = false
	case 'H': // HTS
		t.tabs[t.cur.x] = true
	case 'M': // RI
		t.reverseIndex()
		t.cur.wrapNext = false
	case 'c': // RIS
		t.reset()
	}
}

// osc runs an operating system command. Only the window title is kept.
func (t *Terminal) osc(s string) {
	num, text, _ := strings.Cut(s, ";")
	switch num {
	case "0", "2":
		t.title = text
	}
}

// csi runs a control sequence.
func (t *Terminal) csi(p *parser, final byte) {
	t.dirty = true
	switch p.private {
	case '?':
		switch final {
		case 'h':
			t.setModes(p, true)
		case 'l':
			t.setModes(p, false)
		case 'J':
			t.eraseDisplay(p.param(0, 0))
		case 'K':
			t.eraseLine(p.param(0, 0))
		}
		return
	case 0:
	default:
		return // '>', '<' and '=' sequences are queries and keyboard modes
	}

	if len(p.intermediate) > 0 {
		switch string(p.intermediate) {
		case " ":
			if final == 'q' { // DECSCUSR
				t.setCursorShape(p.param(0, 0))
			}
		case "!":
			if final == 'p' { // DECSTR
				t.softReset()
			}
		}
		return
	}

	n := p.param(0, 1)
	switch final {
	case '@': // ICH
		t.insertCells(n)
	case 'A': // CUU
		t.cursorUp(n)
	case 'B', 'e': // CUD, VPR
		t.cursorDown(n)
	case 'C', 'a': // CUF, HPR
		t.cur.x = min(t.cur.x+n, t.cols-1)
		t.cur.wrapNext = false
	case 'D': // CUB
		t.cur.x = max(t.cur.x-n, 0)
		t.cur.wrapNext = false
	case 'E': // CNL
		t.cursorDown(n)
		t.cur.x = 0
	case 'F': // CPL
		t.cursorUp(n)
		t.cur.x = 0
	case 'G', '`': // CHA, HPA
		t.cur.x = min(n-1, t.cols-1)
		t.cur.wrapNext = false
	case 'H', 'f': // CUP, HVP
		t.moveTo(p.param(1, 1)-1, n-1)
	case 'I': // CHT
		t.tab(n)
	case 'J': // ED
		t.eraseDisplay(p.param(0, 0))
	case 'K': // EL
		t.eraseLine(p.param(0, 0))
	case 'L': // IL
		t.insertLines(n)
	case 'M': // DL
		t.deleteLines(n)
	case 'P': // DCH
		t.deleteCells(n)
	case 'S': // SU
		t.scrollUp(n)
	case 'T': // SD
		if len(p.params) <= 1 {
			t.scrollDown(n)
		}
	case 'X': // ECH
		t.eraseCells(t.cur.y, t.cur.x, t.cur.x+n)
	case 'Z': // CBT
		t.backTab(n)
	case 'b': // REP
		if t.last != 0 {
			for range min(n, t.cols*t.rows) {
				t.print(t.last)
			}
		}
	case 'd': // VPA
		t.moveTo(t.cur.x, n-1)
	case 'g': // TBC
		switch p.param(0, 0) {
		case 0:
			t.tabs[t.cur.x] = false
		case 3:
			clear(t.tabs)
		}
	case 'h':
		t.setANSIModes(p, true)
	case 'l':
		t.setANSIModes(p, false)
	case 'm':
		t.sgr(p)
	case 'r': // DECSTBM
		top, bot := p.param(0, 1)-1, p.param(1, t.rows)-1
		bot = min(bot, t.rows-1)
		if top < bot {
			t.top, t.bot = top, bot
			t.moveTo(0, 0)
		}
	case 's': // SCOSC
		t.saveCursor()
	case 'u': // SCORC
		t.restoreCursor()
	}
}

func (t *Terminal) cursorUp(n int) {
	limit := 0
	if t.cur.y >= t.top {
		limit = t.top
	}
	t.cur.y = max(t.cur.y-n, limit)
	t.cur.wrapNext = false
}

func (t *Terminal) cursorDown(n int) {
	limit := t.rows - 1
	if t.cur.y <= t.bot {
		limit = t.bot
	}
	t.cur.y = min(t.cur.y+n, limit)
	t.cur.wrapNext = false
}

func (t *Terminal) eraseDisplay(mode int) {
	switch mode {
	case 0:
		t.eraseCells(t.cur.y, t.cur.x, t.cols)
		t.eraseLines(t.cur.y+1, t.rows)
	case 1:
		t.eraseLines(0, t.cur.y)
		t.eraseCells(t.cur.y, 0, t.cur.x+1)
	case 2:
		t.eraseLines(0, t.rows)
	}
	// 3 clears scrollback, which this terminal does not keep.
}

func (t *Terminal) eraseLine(mode int) {
	switch mode {
	case 0:
		t.eraseCells(t.cur.y, t.cur.x, t.cols)
	case 1:
		t.eraseCells(t.cur.y, 0, t.cur.x+1)
	case 2:
		t.eraseCells(t.cur.y, 0, t.cols)
	}
}

// insertLines and deleteLines work only inside the scrolling region.
func (t *Terminal) insertLines(n int) {
	if t.cur.y < t.top || t.cur.y > t.bot {
		return
	}
	t.scrollRegion(t.cur.y, -n)
	t.cur.x = 0
	t.cur.wrapNext = false
}

func (t *Terminal) deleteLines(n int) {
	if t.cur.y < t.top || t.cur.y > t.bot {
		return
	}
	t.scrollRegion(t.cur.y, n)
	t.cur.x = 0
	t.cur.wrapNext = false
}

func (t *Terminal) setModes(p *parser, on bool) {
	for _, m := range p.params {
		switch m {
		case 6: // DECOM
			t.cur.origin = on
			t.moveTo(0, 0)
		case 7: // DECAWM
			t.autowrap = on
			if !on {
				t.cur.wrapNext = false
			}
		case 25: // DECTCEM
			t.showCursor = on
		case 47, 1047:
			if !on && m == 1047 && t.altActive {
				t.eraseLines(0, t.rows)
			}
			t.setAltScreen(on, false)
		case 1048:
			if on {
				t.saveCursor()
			} else {
				t.restoreCursor()
			}
		case 1049:
			if on {
				t.saveCursor()
				t.setAltScreen(true, true)
				t.cur.wrapNext = false
			} else {
				t.setAltScreen(false, false)
				t.restoreCursor()
			}
		}
	}
}

func (t *Terminal) setANSIModes(p *parser, on bool) {
	for _, m := range p.params {
		if m == 4 { // IRM
			t.insert = on
		}
	}
}

func (t *Terminal) setCursorShape(n int) {
	switch n {
	case 0, 1, 2:
		t.shape = CursorBlock
	case 3, 4:
		t.shape = CursorUnderline
	case 5, 6:
		t.shape = CursorBar
	}
}

// softReset is DECSTR: modes and the pen go back to their defaults, the
// screen is kept.
func (t *Terminal) softReset() {
	t.showCursor = true
	t.insert = false
	t.autowrap = true
	t.top, t.bot = 0, t.rows-1
	t.cur.origin = false
	t.cur.style = Style{}
	t.cur.charsets = [2]charset{}
	t.cur.gl = 0
	t.cur.wrapNext = false
	t.saved = [2]cursor{}
}
