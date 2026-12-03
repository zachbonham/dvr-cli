package render

import (
	"image"
	"image/draw"
	"unicode/utf8"

	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"
)

type glyphKey struct {
	text  string
	style uint8
	width uint8 // cells
}

// glyph returns the alpha mask for a cell's text, positioned relative to
// the cell's top left. Masks are cached.
func (r *Renderer) glyph(k glyphKey) *image.Alpha {
	if m, ok := r.glyphs[k]; ok {
		return m
	}
	m := inked(r.drawGlyph(k))
	r.glyphs[k] = m
	return m
}

// inked trims a mask to the pixels that are not transparent, so drawing
// it skips the empty margin.
func inked(m *image.Alpha) *image.Alpha {
	b := m.Bounds()
	in := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := m.Pix[m.PixOffset(b.Min.X, y):m.PixOffset(b.Max.X, y)]
		for x, a := range row {
			if a != 0 {
				in.Min.X, in.Max.X = min(in.Min.X, b.Min.X+x), max(in.Max.X, b.Min.X+x+1)
				in.Min.Y, in.Max.Y = min(in.Min.Y, y), max(in.Max.Y, y+1)
			}
		}
	}
	if in.Empty() {
		return image.NewAlpha(image.Rectangle{})
	}
	return m.SubImage(in).(*image.Alpha)
}

func (r *Renderer) drawGlyph(k glyphKey) *image.Alpha {
	w := int(k.width) * r.cellW
	text := k.text
	if utf8.RuneCountInString(text) > 1 {
		// Fonts often lack combining marks but have the precomposed
		// character: e and U+0301 make é.
		if c := norm.NFC.String(text); utf8.RuneCountInString(c) == 1 {
			composed, _ := utf8.DecodeRuneInString(c)
			if f, _ := r.face(composed, int(k.style)); f != nil {
				text = c
			}
		}
	}
	base, _ := utf8.DecodeRuneInString(text)
	if m := r.drawSpecial(base, w); m != nil && len(text) == utf8.RuneLen(base) {
		return m
	}

	// Room around the cell for parts of the glyph that stick out.
	canvas := image.NewAlpha(image.Rect(-r.cellW, -r.cellH/2, w+r.cellW, r.cellH+r.cellH/2))
	face, synthetic := r.face(base, int(k.style))
	if face == nil {
		r.drawMissing(canvas, w)
		return canvas
	}
	x := 0
	if adv, ok := face.GlyphAdvance(base); ok && adv.Round() < w {
		x = (w - adv.Round()) / 2 // center wide characters
	}
	for _, c := range text {
		f, _ := r.face(c, int(k.style))
		if f == nil {
			continue
		}
		dr, mask, mp, _, ok := f.Glyph(r.dot(x), c)
		if !ok {
			continue
		}
		// Combining marks are drawn over the base character.
		draw.DrawMask(canvas, dr, image.Opaque, image.Point{}, mask, mp, draw.Over)
	}
	if synthetic {
		if k.style&bold != 0 {
			embolden(canvas, r.line)
		}
		if k.style&italic != 0 {
			canvas = slant(canvas, r.baseline)
		}
	}
	return canvas
}

// drawMissing draws an empty box for a character no font has.
func (r *Renderer) drawMissing(m *image.Alpha, w int) {
	inset := r.line
	box := image.Rect(inset, r.baseline-r.ascent+inset, w-inset, r.baseline)
	for _, side := range []image.Rectangle{
		{box.Min, image.Pt(box.Max.X, box.Min.Y+r.line)},
		{image.Pt(box.Min.X, box.Max.Y-r.line), box.Max},
		{box.Min, image.Pt(box.Min.X+r.line, box.Max.Y)},
		{image.Pt(box.Max.X-r.line, box.Min.Y), box.Max},
	} {
		draw.Draw(m, side, image.Opaque, image.Point{}, draw.Src)
	}
}

// embolden thickens a mask by drawing it again n pixels to the right.
func embolden(m *image.Alpha, n int) {
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Max.X - 1; x >= b.Min.X; x-- {
			i := m.PixOffset(x, y)
			for d := 1; d <= n && x-d >= b.Min.X; d++ {
				m.Pix[i] = max(m.Pix[i], m.Pix[i-d])
			}
		}
	}
}

// slant shears a mask to the right above the baseline and left below it,
// like an italic, by 1 pixel in 5.
func slant(m *image.Alpha, baseline int) *image.Alpha {
	b := m.Bounds()
	out := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		// In 26.6 fixed point, to blend the two pixels a fraction lands
		// between.
		shift := fixed.Int26_6((baseline - y) * 64 / 5)
		whole, frac := shift.Floor(), uint32(shift&63)
		for x := b.Min.X; x < b.Max.X; x++ {
			a := uint32(m.AlphaAt(x, y).A)
			if a == 0 {
				continue
			}
			for _, part := range [2]struct {
				dx int
				w  uint32
			}{{whole, 64 - frac}, {whole + 1, frac}} {
				p := image.Pt(x+part.dx, y)
				if !p.In(b) || part.w == 0 {
					continue
				}
				i := out.PixOffset(p.X, p.Y)
				out.Pix[i] = uint8(min(uint32(out.Pix[i])+a*part.w/64, 255))
			}
		}
	}
	return out
}
