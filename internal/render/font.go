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

// Font styles, as indexes into a face set.
const (
	regular = 0
	bold    = 1
	italic  = 2
)

// faceSet is a font in its four styles. synthetic[i] says face i is the
// regular face, to be made bold or slanted when drawn.
type faceSet struct {
	faces     [4]font.Face
	synthetic [4]bool
}

// goMono is the embedded font: Go Mono, under the Go license.
var goMono = [4][]byte{gomono.TTF, gomonobold.TTF, gomonoitalic.TTF, gomonobolditalic.TTF}

func newGoMono(size float64) (faceSet, error) {
	var fs faceSet
	for i, data := range goMono {
		f, err := opentype.Parse(data)
		if err != nil {
			return fs, err
		}
		if fs.faces[i], err = newFace(f, size); err != nil {
			return fs, err
		}
	}
	return fs, nil
}

// newCustom loads a TrueType or OpenType font, or the first font of a
// collection. Its bold and italic styles are synthesized.
func newCustom(data []byte, size float64) (faceSet, error) {
	var fs faceSet
	f, err := opentype.Parse(data)
	if err != nil {
		c, cerr := opentype.ParseCollection(data)
		if cerr != nil {
			return fs, fmt.Errorf("font: %w", err)
		}
		if f, err = c.Font(0); err != nil {
			return fs, fmt.Errorf("font: %w", err)
		}
	}
	face, err := newFace(f, size)
	if err != nil {
		return fs, err
	}
	for i := range fs.faces {
		fs.faces[i] = face
		fs.synthetic[i] = i != regular
	}
	return fs, nil
}

func newFace(f *sfnt.Font, size float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// has reports whether face has a glyph for r.
func has(face font.Face, r rune) bool {
	_, ok := face.GlyphAdvance(r)
	return ok
}
