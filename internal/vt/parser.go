package vt

import "unicode/utf8"

// parser states, after Paul Williams' DEC parser
// (https://vt100.net/emu/dec_ansi_parser), simplified: input is UTF-8,
// so C1 controls only come as their 7-bit ESC forms.
type state uint8

const (
	ground state = iota
	escape
	escapeIntermediate
	csiEntry
	csiParam
	csiIgnore
	oscString
	stringIgnore // DCS, SOS, PM and APC: skipped
)

// maxParams bounds a CSI sequence's parameters; extra ones are dropped.
const maxParams = 32

// maxOSC bounds an OSC string; the rest is dropped.
const maxOSC = 4096

type parser struct {
	state state
	utf8  []byte // an incomplete UTF-8 sequence from the last write

	// CSI and escape sequences
	private      byte   // '?', '>', '<' or '=' after CSI, or 0
	intermediate []byte // bytes 0x20-0x2f
	params       []int  // -1 for a missing parameter
	sub          []bool // sub[i]: params[i] followed a ':' (a subparameter)
	cur          int    // the parameter being read, or -1
	colon        bool

	osc    []byte
	strEsc bool // ESC seen in a string; '\' ends it
}

func (p *parser) feed(t *Terminal, b []byte) {
	if len(p.utf8) > 0 {
		b = append(p.utf8, b...)
		p.utf8 = nil
	}
	for len(b) > 0 {
		c := b[0]
		if c < utf8.RuneSelf {
			p.step(t, rune(c))
			b = b[1:]
			continue
		}
		if !utf8.FullRune(b) {
			p.utf8 = append([]byte(nil), b...)
			return
		}
		r, n := utf8.DecodeRune(b)
		p.step(t, r)
		b = b[n:]
	}
}

func (p *parser) clear() {
	p.private = 0
	p.intermediate = p.intermediate[:0]
	p.params = p.params[:0]
	p.sub = p.sub[:0]
	p.cur = -1
	p.colon = false
}

func (p *parser) step(t *Terminal, r rune) {
	// Strings end with BEL or ST (ESC \); other controls inside them are
	// ignored.
	switch p.state {
	case oscString, stringIgnore:
		p.stepString(t, r)
		return
	}

	switch {
	case r == 0x18 || r == 0x1a: // CAN, SUB: abort the sequence
		p.state = ground
		return
	case r == 0x1b:
		p.clear()
		p.state = escape
		return
	case r < 0x20:
		t.control(r)
		return
	case r == 0x7f:
		return
	}

	switch p.state {
	case ground:
		t.print(r)
	case escape:
		p.stepEscape(t, r)
	case escapeIntermediate:
		if r >= 0x20 && r <= 0x2f {
			p.intermediate = append(p.intermediate, byte(r))
			return
		}
		p.state = ground
		t.escape(p.intermediate, r)
	case csiEntry, csiParam:
		p.stepCSI(t, r)
	case csiIgnore:
		if r >= 0x40 && r <= 0x7e {
			p.state = ground
		}
	}
}

func (p *parser) stepEscape(t *Terminal, r rune) {
	switch {
	case r == '[':
		p.state = csiEntry
	case r == ']':
		p.osc = p.osc[:0]
		p.state = oscString
	case r == 'P' || r == 'X' || r == '^' || r == '_':
		p.state = stringIgnore
	case r >= 0x20 && r <= 0x2f:
		p.intermediate = append(p.intermediate, byte(r))
		p.state = escapeIntermediate
	default:
		p.state = ground
		t.escape(nil, r)
	}
}

func (p *parser) stepCSI(t *Terminal, r rune) {
	switch {
	case r >= '0' && r <= '9':
		if p.cur < 0 {
			p.cur = 0
		}
		if p.cur < 1<<20 {
			p.cur = p.cur*10 + int(r-'0')
		}
		p.state = csiParam
	case r == ';' || r == ':':
		p.endParam()
		p.colon = r == ':'
		p.state = csiParam
	case r >= '<' && r <= '?':
		if p.state != csiEntry {
			p.state = csiIgnore
			return
		}
		p.private = byte(r)
		p.state = csiParam
	case r >= 0x20 && r <= 0x2f:
		p.intermediate = append(p.intermediate, byte(r))
	case r >= 0x40 && r <= 0x7e:
		if p.cur >= 0 || len(p.params) > 0 {
			p.endParam()
		}
		p.state = ground
		t.csi(p, byte(r))
	default:
		p.state = csiIgnore
	}
}

func (p *parser) endParam() {
	if len(p.params) < maxParams {
		p.params = append(p.params, p.cur)
		p.sub = append(p.sub, p.colon)
	}
	p.cur = -1
}

func (p *parser) stepString(t *Terminal, r rune) {
	if p.strEsc {
		p.strEsc = false
		p.endString(t)
		if r != '\\' {
			// ESC began a new sequence.
			p.clear()
			p.state = escape
			p.step(t, r)
		}
		return
	}
	switch {
	case r == 0x07:
		p.endString(t)
	case r == 0x1b:
		p.strEsc = true
	case r == 0x18 || r == 0x1a:
		p.state = ground
	case p.state == oscString && len(p.osc) < maxOSC:
		p.osc = utf8.AppendRune(p.osc, r)
	}
}

func (p *parser) endString(t *Terminal) {
	if p.state == oscString {
		t.osc(string(p.osc))
	}
	p.state = ground
}

// param returns parameter i, or def if it is missing or zero.
func (p *parser) param(i, def int) int {
	if i >= len(p.params) || p.params[i] <= 0 {
		return def
	}
	return p.params[i]
}
