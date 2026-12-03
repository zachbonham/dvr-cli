// Package render draws a terminal screen as an image.
package render

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/zachbonham/dvr-cli/internal/theme"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

// Defaults for Options.
const (
	DefaultFontSize   = 14
	DefaultLineHeight = 1.2
	DefaultPadding    = 10
)

// Options configure a Renderer.
type Options struct {
	Theme theme.Theme
	// Font is the font to draw with. If its regular style is nil, the
	// embedded Go Mono is used. Characters it lacks come from Go Mono,
	// then from Fallbacks.
	Font Family
	// Fallbacks are families to take characters from that Font and Go
	// Mono lack, tried in order. Each is called only when first needed,
	// and is skipped if it reports false.
	Fallbacks []func() (Family, bool)
	// FontSize is the font size in pixels, before scaling.
	FontSize float64
	// LineHeight is the cell height as a multiple of FontSize.
	LineHeight float64
	// Padding is the margin around the screen in pixels, before scaling.
	// Negative means none.
	Padding int
	// Scale multiplies all sizes, for high-density screens.
	Scale int
}

// Renderer draws terminal screens. It is not safe for concurrent use.
type Renderer struct {
	theme     theme.Theme
	fonts     faceSet
	goMono    faceSet // for characters fonts lacks
	fallbacks []fallback
	size      float64

	cellW, cellH int
	baseline     int // from the cell's top
	ascent       int
	descent      int
	line         int // thickness of underlines and light box lines
	pad          int

	glyphs map[glyphKey]*image.Alpha
}

// New returns a Renderer. Zero options take their defaults.
func New(opts Options) (*Renderer, error) {
	if opts.FontSize == 0 {
		opts.FontSize = DefaultFontSize
	}
	if opts.LineHeight == 0 {
		opts.LineHeight = DefaultLineHeight
	}
	if opts.Scale == 0 {
		opts.Scale = 1
	}
	switch {
	case opts.Padding == 0:
		opts.Padding = DefaultPadding
	case opts.Padding < 0:
		opts.Padding = 0
	}
	if opts.FontSize < 0 || opts.LineHeight < 0 || opts.Scale < 0 {
		return nil, errors.New("render: font size, line height and scale must not be negative")
	}
	size := opts.FontSize * float64(opts.Scale)

	r := &Renderer{
		theme:  opts.Theme,
		pad:    opts.Padding * opts.Scale,
		glyphs: make(map[glyphKey]*image.Alpha),
		size:   size,
	}
	var err error
	if r.goMono, err = newFaceSet(goMono, size); err != nil {
		return nil, err
	}
	r.fonts = r.goMono
	if opts.Font[regular] != nil {
		if r.fonts, err = newFaceSet(opts.Font, size); err != nil {
			return nil, err
		}
	}
	for _, load := range opts.Fallbacks {
		r.fallbacks = append(r.fallbacks, fallback{load: load})
	}

	face := r.fonts.faces[regular]
	adv, ok := face.GlyphAdvance('M')
	if !ok {
		adv, _ = r.goMono.faces[regular].GlyphAdvance('M')
	}
	m := face.Metrics()
	r.cellW = max(adv.Round(), 1)
	r.cellH = max(int(math.Round(size*opts.LineHeight)), 1)
	r.ascent, r.descent = m.Ascent.Ceil(), m.Descent.Ceil()
	// Center the font's ascent and descent in the cell.
	r.baseline = (r.cellH-r.ascent-r.descent)/2 + r.ascent
	r.line = max(int(math.Round(size/14)), 1)
	return r, nil
}

// CellSize returns the size of one character cell in pixels.
func (r *Renderer) CellSize() (w, h int) { return r.cellW, r.cellH }

// Size returns the size of the image for a cols x rows screen.
func (r *Renderer) Size(cols, rows int) image.Point {
	return image.Pt(cols*r.cellW+2*r.pad, rows*r.cellH+2*r.pad)
}

// Draw draws t onto dst at its top left. Space dst has beyond the screen
// is filled with the background color.
func (r *Renderer) Draw(dst *image.RGBA, t *vt.Terminal) {
	bg := r.theme.BG
	draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)

	cols, rows := t.Size()
	cur := t.Cursor()
	// Backgrounds first, so glyphs that overhang their cell (italics,
	// accents) are not cut off by the next cell's background.
	for y := range rows {
		for x := range cols {
			c := t.Cell(x, y)
			if c.Width == 0 {
				continue
			}
			_, cbg := r.colors(c.Style)
			if cbg != bg {
				fill(dst, r.cellRect(dst, x, y, int(c.Width)), cbg)
			}
		}
	}
	for y := range rows {
		for x := range cols {
			c := t.Cell(x, y)
			if c.Width == 0 {
				continue
			}
			fg, cbg := r.colors(c.Style)
			if c.Attrs&vt.Faint != 0 {
				fg = blend(fg, cbg, 0.5)
			}
			if cur.Visible && cur.Shape == vt.CursorBlock && cur.X == x && cur.Y == y {
				// The block cursor shows the character in reverse.
				fill(dst, r.cellRect(dst, x, y, int(c.Width)), r.theme.FG)
				fg = cbg
				if fg == r.theme.FG {
					fg = bg
				}
			}
			if c.Attrs&vt.Hidden == 0 {
				r.drawText(dst, x, y, c, fg)
			}
		}
	}
	if cur.Visible && cur.Shape != vt.CursorBlock && cur.X < cols && cur.Y < rows {
		rect := r.cellRect(dst, cur.X, cur.Y, 1)
		thick := 2 * r.line
		if cur.Shape == vt.CursorBar {
			rect.Max.X = rect.Min.X + thick
		} else {
			rect.Min.Y = rect.Max.Y - thick
		}
		fill(dst, rect, r.theme.FG)
	}
	// A block cursor on a blank cell or past the end of a line.
	if cur.Visible && cur.Shape == vt.CursorBlock && cur.X < cols && cur.Y < rows && t.Cell(cur.X, cur.Y).Width == 0 {
		fill(dst, r.cellRect(dst, cur.X, cur.Y, 1), r.theme.FG)
	}
}

// Image returns a new image of t.
func (r *Renderer) Image(t *vt.Terminal) *image.RGBA {
	img := image.NewRGBA(image.Rectangle{Max: r.Size(t.Size())})
	r.Draw(img, t)
	return img
}

// cellRect is the rectangle of w cells starting at column x, row y.
func (r *Renderer) cellRect(dst *image.RGBA, x, y, w int) image.Rectangle {
	min := dst.Bounds().Min.Add(image.Pt(r.pad+x*r.cellW, r.pad+y*r.cellH))
	return image.Rectangle{Min: min, Max: min.Add(image.Pt(w*r.cellW, r.cellH))}
}

func (r *Renderer) drawText(dst *image.RGBA, x, y int, c vt.Cell, fg color.RGBA) {
	rect := r.cellRect(dst, x, y, int(c.Width))
	if c.Text != "" {
		style := regular
		if c.Attrs&vt.Bold != 0 {
			style |= bold
		}
		if c.Attrs&vt.Italic != 0 {
			style |= italic
		}
		mask := r.glyph(glyphKey{text: c.Text, style: uint8(style), width: c.Width})
		draw.DrawMask(dst, mask.Rect.Add(rect.Min), image.NewUniform(fg), image.Point{}, mask, mask.Rect.Min, draw.Over)
	}
	line := func(top int) {
		fill(dst, image.Rect(rect.Min.X, rect.Min.Y+top, rect.Max.X, rect.Min.Y+top+r.line), fg)
	}
	if c.Attrs&vt.Underline != 0 {
		line(min(r.baseline+max(r.descent/2, r.line), r.cellH-r.line))
	}
	if c.Attrs&vt.Strike != 0 {
		line(r.baseline - r.ascent*3/10)
	}
	if c.Attrs&vt.Overline != 0 {
		line(0)
	}
}

// colors returns a style's foreground and background.
func (r *Renderer) colors(s vt.Style) (fg, bg color.RGBA) {
	fg = r.color(s.FG, r.theme.FG)
	bg = r.color(s.BG, r.theme.BG)
	if s.Attrs&vt.Inverse != 0 {
		fg, bg = bg, fg
	}
	return fg, bg
}

func (r *Renderer) color(c vt.Color, def color.RGBA) color.RGBA {
	switch c.Kind {
	case vt.ColorRGB:
		return color.RGBA{c.R, c.G, c.B, 0xff}
	case vt.ColorIndexed:
		return r.indexed(c.Index)
	}
	return def
}

// cube is the 6 levels of each channel in the 216-color cube.
var cube = [6]uint8{0, 95, 135, 175, 215, 255}

// indexed returns one of the 256 colors: the theme's 16, then xterm's
// color cube and gray ramp.
func (r *Renderer) indexed(i uint8) color.RGBA {
	switch {
	case i < 16:
		return r.theme.Palette[i]
	case i < 232:
		i -= 16
		return color.RGBA{cube[i/36], cube[i/6%6], cube[i%6], 0xff}
	default:
		v := 8 + 10*(i-232)
		return color.RGBA{v, v, v, 0xff}
	}
}

func blend(a, b color.RGBA, t float64) color.RGBA {
	mix := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*t + float64(y)*(1-t))) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 0xff}
}

func fill(dst *image.RGBA, rect image.Rectangle, c color.RGBA) {
	draw.Draw(dst, rect, image.NewUniform(c), image.Point{}, draw.Src)
}

// dot is the pen position for drawing text in a cell whose top left is
// the origin.
func (r *Renderer) dot(x int) fixed.Point26_6 {
	return fixed.P(x, r.baseline)
}

// fallback is a family to take characters from, loaded when first needed.
type fallback struct {
	load  func() (Family, bool)
	faces *faceSet // nil until loaded, or if it failed to load
	tried bool
}

// face picks the face to draw rune c in: the font's, else Go Mono's, else
// the first fallback's that has it. It also says which of bold and italic
// must be made by hand. It returns nil when no font has c.
func (r *Renderer) face(c rune, style int) (font.Face, uint8) {
	if f := r.fonts.faces[style]; has(f, c) {
		return f, r.fonts.fake[style]
	}
	if f := r.goMono.faces[style]; has(f, c) {
		return f, 0
	}
	for i := range r.fallbacks {
		fb := &r.fallbacks[i]
		if !fb.tried {
			fb.tried = true
			if fam, ok := fb.load(); ok {
				if fs, err := newFaceSet(fam, r.size); err == nil {
					fb.faces = &fs
				}
			}
		}
		if fb.faces != nil && has(fb.faces.faces[style], c) {
			return fb.faces.faces[style], fb.faces.fake[style]
		}
	}
	return nil, 0
}
