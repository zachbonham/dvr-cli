package vt

// sgr sets colors and attributes. Extended colors may be given with
// semicolons (38;5;n, 38;2;r;g;b) or colons (38:5:n, 38:2::r:g:b).
func (t *Terminal) sgr(p *parser) {
	params := p.params
	if len(params) == 0 {
		params = []int{0}
	}
	s := &t.cur.style
	for i := 0; i < len(params); i++ {
		n := max(params[i], 0)
		// A subparameter group belongs to the parameter before it.
		group := i + 1
		for group < len(params) && p.sub[group] {
			group++
		}
		switch {
		case n == 0:
			*s = Style{}
		case n == 1:
			s.Attrs |= Bold
		case n == 2:
			s.Attrs |= Faint
		case n == 3:
			s.Attrs |= Italic
		case n == 4:
			// 4:0 turns underline off; 4:1 to 4:5 are its styles.
			if group > i+1 && params[i+1] == 0 {
				s.Attrs &^= Underline
			} else {
				s.Attrs |= Underline
			}
		case n == 5 || n == 6:
			s.Attrs |= Blink
		case n == 7:
			s.Attrs |= Inverse
		case n == 8:
			s.Attrs |= Hidden
		case n == 9:
			s.Attrs |= Strike
		case n == 21:
			s.Attrs |= Underline // double underline, drawn single
		case n == 22:
			s.Attrs &^= Bold | Faint
		case n == 23:
			s.Attrs &^= Italic
		case n == 24:
			s.Attrs &^= Underline
		case n == 25:
			s.Attrs &^= Blink
		case n == 27:
			s.Attrs &^= Inverse
		case n == 28:
			s.Attrs &^= Hidden
		case n == 29:
			s.Attrs &^= Strike
		case n >= 30 && n <= 37:
			s.FG = Indexed(uint8(n - 30))
		case n == 38, n == 48, n == 58:
			c, next, ok := extendedColor(params, p.sub, i, group)
			if ok {
				switch n {
				case 38:
					s.FG = c
				case 48:
					s.BG = c
				}
				// 58 is the underline color, which is not drawn.
			}
			i = next - 1
			continue
		case n == 39:
			s.FG = Color{}
		case n >= 40 && n <= 47:
			s.BG = Indexed(uint8(n - 40))
		case n == 49:
			s.BG = Color{}
		case n == 53:
			s.Attrs |= Overline
		case n == 55:
			s.Attrs &^= Overline
		case n >= 90 && n <= 97:
			s.FG = Indexed(uint8(n - 90 + 8))
		case n >= 100 && n <= 107:
			s.BG = Indexed(uint8(n - 100 + 8))
		}
		i = group - 1
	}
}

// extendedColor reads the color that starts at params[i] (38, 48 or 58).
// group is where i's colon-separated subparameters end. It returns the
// index of the next parameter to read.
func extendedColor(params []int, sub []bool, i, group int) (Color, int, bool) {
	if group > i+1 {
		// Colon form: 38:5:n, 38:2:r:g:b or 38:2:colorspace:r:g:b.
		args := params[i+1 : group]
		switch {
		case len(args) >= 2 && args[0] == 5:
			return Indexed(clampByte(args[1])), group, true
		case len(args) >= 5 && args[0] == 2:
			return RGB(clampByte(args[2]), clampByte(args[3]), clampByte(args[4])), group, true
		case len(args) == 4 && args[0] == 2:
			return RGB(clampByte(args[1]), clampByte(args[2]), clampByte(args[3])), group, true
		}
		return Color{}, group, false
	}
	// Semicolon form.
	if i+1 >= len(params) {
		return Color{}, i + 1, false
	}
	switch params[i+1] {
	case 5:
		if i+2 < len(params) {
			return Indexed(clampByte(params[i+2])), i + 3, true
		}
		return Color{}, len(params), false
	case 2:
		if i+4 < len(params) {
			return RGB(clampByte(params[i+2]), clampByte(params[i+3]), clampByte(params[i+4])), i + 5, true
		}
		return Color{}, len(params), false
	}
	return Color{}, i + 2, false
}

func clampByte(n int) uint8 { return uint8(min(max(n, 0), 255)) }
