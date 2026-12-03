package vt

// charset is a character set designated with ESC ( or ESC ).
type charset uint8

const (
	charsetASCII   charset = iota
	charsetDECLine         // DEC Special Graphics: line drawing
)

func designate(r rune) charset {
	if r == '0' {
		return charsetDECLine
	}
	return charsetASCII
}

// decLine maps 0x5f-0x7e in the DEC Special Graphics set.
var decLine = [...]rune{
	' ', '◆', '▒', '␉', '␌', '␍', '␊', '°', '±', '␤', '␋', '┘', '┐', '┌', '└', '┼',
	'⎺', '⎻', '─', '⎼', '⎽', '├', '┤', '┴', '┬', '│', '≤', '≥', 'π', '≠', '£', '·',
}

func (c charset) mapRune(r rune) rune {
	if c == charsetDECLine && r >= 0x5f && r <= 0x7e {
		return decLine[r-0x5f]
	}
	return r
}
