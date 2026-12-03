package render

import (
	"fmt"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// Font styles, as indexes into a face set or a Family.
const (
	regular = 0
	bold    = 1
	italic  = 2
)

// Font is a TrueType or OpenType font file, or a collection and the
// index of the font in it.
type Font struct {
	Data  []byte
	Index int
}

// Family is a font in its regular, bold, italic and bold italic styles.
// Only the regular style is needed: the others, if nil, are made from it
// (or from bold or italic) by thickening and slanting.
type Family [4]*Font

// faceSet is a font in its four styles. fake[i] says which of bold and
// italic face i lacks and must be made when drawn.
type faceSet struct {
	faces [4]font.Face
	fake  [4]uint8
}

// goMono is the embedded font: Go Mono, under the Go license.
var goMono = Family{{Data: gomono.TTF}, {Data: gomonobold.TTF}, {Data: gomonoitalic.TTF}, {Data: gomonobolditalic.TTF}}

// newFaceSet loads a family at a size.
func newFaceSet(fam Family, size float64) (faceSet, error) {
	var fs faceSet
	if fam[regular] == nil {
		return fs, fmt.Errorf("font: no regular style")
	}
	for i, f := range fam {
		if f == nil {
			continue
		}
		face, err := newFace(f, size)
		if err != nil {
			if i != regular {
				continue // make it from another style instead
			}
			return fs, err
		}
		fs.faces[i] = face
	}
	// A missing style is made from the nearest one there is.
	for i := range fs.faces {
		if fs.faces[i] != nil {
			continue
		}
		for _, from := range []int{i &^ bold, i &^ italic, regular} {
			if fs.faces[from] != nil && fs.fake[from] == 0 {
				fs.faces[i], fs.fake[i] = fs.faces[from], uint8(i&^from)
				break
			}
		}
	}
	return fs, nil
}

func newFace(f *Font, size float64) (font.Face, error) {
	sf, err := parse(f)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(sf, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

func parse(f *Font) (*sfnt.Font, error) {
	if c, err := opentype.ParseCollection(f.Data); err == nil {
		sf, err := c.Font(f.Index)
		if err != nil {
			return nil, fmt.Errorf("font: %w", err)
		}
		return sf, nil
	}
	sf, err := opentype.Parse(f.Data)
	if err != nil {
		return nil, fmt.Errorf("font: %w", err)
	}
	return sf, nil
}

// has reports whether face has a glyph for r.
func has(face font.Face, r rune) bool {
	_, ok := face.GlyphAdvance(r)
	return ok
}
