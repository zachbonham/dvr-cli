package render

import (
	"image"
	"image/draw"

	"golang.org/x/image/vector"
)

// Box drawing, block elements and Powerline symbols are drawn as shapes
// instead of font glyphs, so they fill the cell and join up with their
// neighbors whatever the font and line height.

// boxArms gives, for U+2500 to U+257F, the line weight of each arm (up,
// right, down, left): 0 none, 1 light, 2 heavy, 3 double. Dashed lines
// are drawn solid and rounded corners square. "" is a character left to
// the font (the diagonals).
var boxArms = [128]string{
	"0101", "0202", "1010", "2020", "0101", "0202", "1010", "2020", // ─━│┃┄┅┆┇
	"0101", "0202", "1010", "2020", "0110", "0210", "0120", "0220", // ┈┉┊┋┌┍┎┏
	"0011", "0012", "0021", "0022", "1100", "1200", "2100", "2200", // ┐┑┒┓└┕┖┗
	"1001", "1002", "2001", "2002", "1110", "1210", "2110", "1120", // ┘┙┚┛├┝┞┟
	"2120", "2210", "1220", "2220", "1011", "1012", "2011", "1021", // ┠┡┢┣┤┥┦┧
	"2021", "2012", "1022", "2022", "0111", "0112", "0211", "0212", // ┨┩┪┫┬┭┮┯
	"0121", "0122", "0221", "0222", "1101", "1102", "1201", "1202", // ┰┱┲┳┴┵┶┷
	"2101", "2102", "2201", "2202", "1111", "1112", "1211", "1212", // ┸┹┺┻┼┽┾┿
	"2111", "1121", "2121", "2112", "2211", "1122", "1221", "2212", // ╀╁╂╃╄╅╆╇
	"1222", "2122", "2221", "2222", "0101", "0202", "1010", "2020", // ╈╉╊╋╌╍╎╏
	"0303", "3030", "0310", "0130", "0330", "0013", "0031", "0033", // ═║╒╓╔╕╖╗
	"1300", "3100", "3300", "1003", "3001", "3003", "1310", "3130", // ╘╙╚╛╜╝╞╟
	"3330", "1013", "3031", "3033", "0313", "0131", "0333", "1303", // ╠╡╢╣╤╥╦╧
	"3101", "3303", "1313", "3131", "3333", "0110", "0011", "1001", // ╨╩╪╫╬╭╮╯
	"1100", "", "", "", "0001", "1000", "0100", "0010", // ╰╱╲╳╴╵╶╷
	"0002", "2000", "0200", "0020", "0201", "1020", "0102", "2010", // ╸╹╺╻╼╽╾╿
}

// drawSpecial draws r if it is one of the shapes above, in a cell w pixels
// wide. It returns nil for anything else.
func (r *Renderer) drawSpecial(c rune, w int) *image.Alpha {
	switch {
	case c >= 0x2500 && c <= 0x257f && boxArms[c-0x2500] != "":
		m := r.newCell(w)
		r.drawBox(m, w, boxArms[c-0x2500])
		return m
	case c >= 0x2580 && c <= 0x259f:
		m := r.newCell(w)
		r.drawBlock(m, w, c)
		return m
	case c >= 0xe0b0 && c <= 0xe0b3:
		m := r.newCell(w)
		r.drawPowerline(m, w, c)
		return m
	}
	return nil
}

func (r *Renderer) newCell(w int) *image.Alpha {
	return image.NewAlpha(image.Rect(0, 0, w, r.cellH))
}

// drawBox draws a box drawing character from its arms.
//
// Where arms meet, each stroke runs across the strokes it meets, so
// corners and joins are solid. A double line is two strokes: each runs
// to the near edge of a perpendicular arm on its own side (an inside
// corner) or, with none there, to the far edge of the perpendicular
// strokes (an outside corner).
func (r *Renderer) drawBox(m *image.Alpha, w int, arms string) {
	h := r.cellH
	light, gap := r.line, r.line // gap: between the strokes of a double line
	cx, cy := w/2, h/2
	up, right, down, left := arms[0], arms[1], arms[2], arms[3]

	// extent is where an arm's strokes lie across it, from the center.
	extent := func(weight byte) (lo, hi int) {
		switch weight {
		case '1', '2':
			t := light * int(weight-'0')
			return -t / 2, -t/2 + t
		case '3':
			return -gap - light, gap + light
		}
		return 0, 0
	}
	span := func(a, b byte) (lo, hi int, any bool) {
		alo, ahi := extent(a)
		blo, bhi := extent(b)
		return min(alo, blo), max(ahi, bhi), a != '0' || b != '0'
	}
	vLo, vHi, vAny := span(up, down)
	hLo, hHi, hAny := span(left, right)

	rect := func(x0, y0, x1, y1 int) {
		draw.Draw(m, image.Rect(x0, y0, x1, y1), image.Opaque, image.Point{}, draw.Src)
	}
	// reach is how far past the center a stroke goes toward the arm: to
	// the near edge of the perpendicular strokes if blocked, else to
	// their far edge. near and far are signed offsets from the center.
	reach := func(any, blocked bool, near, far int) int {
		switch {
		case !any:
			return 0
		case blocked:
			return near
		default:
			return far
		}
	}
	// strokes calls f with each stroke of an arm: its position across
	// the arm, and whether it is the first (left or top) of a double.
	strokes := func(weight byte, f func(lo, hi int, first, double bool)) {
		if weight == '3' {
			f(-gap-light, -gap, true, true)
			f(gap, gap+light, false, true)
			return
		}
		lo, hi := extent(weight)
		f(lo, hi, false, false)
	}
	if right != '0' {
		strokes(right, func(lo, hi int, top, double bool) {
			x0 := cx + reach(vAny, double && ((top && up != '0') || (!top && down != '0')), vHi, vLo)
			rect(x0, cy+lo, w, cy+hi)
		})
	}
	if left != '0' {
		strokes(left, func(lo, hi int, top, double bool) {
			x1 := cx + reach(vAny, double && ((top && up != '0') || (!top && down != '0')), vLo, vHi)
			rect(0, cy+lo, x1, cy+hi)
		})
	}
	if down != '0' {
		strokes(down, func(lo, hi int, lft, double bool) {
			y0 := cy + reach(hAny, double && ((lft && left != '0') || (!lft && right != '0')), hHi, hLo)
			rect(cx+lo, y0, cx+hi, h)
		})
	}
	if up != '0' {
		strokes(up, func(lo, hi int, lft, double bool) {
			y1 := cy + reach(hAny, double && ((lft && left != '0') || (!lft && right != '0')), hLo, hHi)
			rect(cx+lo, 0, cx+hi, y1)
		})
	}
}

func (r *Renderer) drawBlock(m *image.Alpha, w int, c rune) {
	h := r.cellH
	rect := func(x0, y0, x1, y1 int, a uint8) {
		draw.Draw(m, image.Rect(x0, y0, x1, y1), image.NewUniform(alpha(a)), image.Point{}, draw.Src)
	}
	eighthH := func(n int) int { return (h*n + 4) / 8 }
	eighthW := func(n int) int { return (w*n + 4) / 8 }
	switch {
	case c == 0x2580: // ▀ upper half
		rect(0, 0, w, h/2, 0xff)
	case c >= 0x2581 && c <= 0x2588: // ▁ to █: lower eighths
		rect(0, h-eighthH(int(c-0x2580)), w, h, 0xff)
	case c >= 0x2589 && c <= 0x258f: // ▉ to ▏: left eighths
		rect(0, 0, eighthW(int(0x2590-c)), h, 0xff)
	case c == 0x2590: // ▐ right half
		rect(w/2, 0, w, h, 0xff)
	case c >= 0x2591 && c <= 0x2593: // ░▒▓ shades
		rect(0, 0, w, h, uint8(0x40*(c-0x2590)))
	case c == 0x2594: // ▔ upper eighth
		rect(0, 0, w, eighthH(1), 0xff)
	case c == 0x2595: // ▕ right eighth
		rect(w-eighthW(1), 0, w, h, 0xff)
	default: // ▖ to ▟: quadrants
		q := quadrants[c-0x2596]
		if q&1 != 0 {
			rect(0, 0, w/2, h/2, 0xff)
		}
		if q&2 != 0 {
			rect(w/2, 0, w, h/2, 0xff)
		}
		if q&4 != 0 {
			rect(0, h/2, w/2, h, 0xff)
		}
		if q&8 != 0 {
			rect(w/2, h/2, w, h, 0xff)
		}
	}
}

// quadrants for U+2596 to U+259F: 1 upper left, 2 upper right, 4 lower
// left, 8 lower right.
var quadrants = [10]uint8{4, 8, 1, 1 | 4 | 8, 1 | 8, 1 | 2 | 4, 1 | 2 | 8, 2, 2 | 4, 2 | 4 | 8}

type alpha uint8

func (a alpha) RGBA() (r, g, b, al uint32) {
	v := uint32(a) * 0x101
	return v, v, v, v
}

// drawPowerline draws the Powerline separators: solid and outline
// triangles pointing right (U+E0B0, U+E0B1) and left (U+E0B2, U+E0B3).
func (r *Renderer) drawPowerline(m *image.Alpha, w int, c rune) {
	fw, fh := float32(w), float32(r.cellH)
	z := vector.NewRasterizer(w, r.cellH)
	right := c == 0xe0b0 || c == 0xe0b1
	x := func(v float32) float32 {
		if right {
			return v
		}
		return fw - v
	}
	if c == 0xe0b0 || c == 0xe0b2 {
		z.MoveTo(x(0), 0)
		z.LineTo(x(fw), fh/2)
		z.LineTo(x(0), fh)
	} else {
		t := float32(r.line)
		z.MoveTo(x(0), 0)
		z.LineTo(x(fw), fh/2)
		z.LineTo(x(0), fh)
		z.LineTo(x(0), fh-t*1.5)
		z.LineTo(x(fw-t*1.5), fh/2)
		z.LineTo(x(0), t*1.5)
	}
	z.ClosePath()
	z.Draw(m, m.Bounds(), image.Opaque, image.Point{})
}
