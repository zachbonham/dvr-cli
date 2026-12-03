package render

import (
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonoitalic"

	"github.com/zachbonham/dvr-cli/internal/vt"
)

func TestFamilyStyles(t *testing.T) {
	fs, err := newFaceSet(Family{{Data: gomono.TTF}, {Data: gomonobold.TTF}, {Data: gomonoitalic.TTF}}, 14)
	if err != nil {
		t.Fatal(err)
	}
	// Bold and italic are the real fonts; bold italic is the italic,
	// thickened.
	want := [4]uint8{0, 0, 0, bold}
	if fs.fake != want {
		t.Errorf("fake = %v, want %v", fs.fake, want)
	}
	if fs.faces[bold|italic] != fs.faces[italic] {
		t.Error("bold italic is not made from italic")
	}

	fs, err = newFaceSet(Family{{Data: gomono.TTF}}, 14)
	if err != nil {
		t.Fatal(err)
	}
	if want := [4]uint8{0, bold, italic, bold | italic}; fs.fake != want {
		t.Errorf("regular only: fake = %v, want %v", fs.fake, want)
	}
	if _, err := newFaceSet(Family{nil, {Data: gomonobold.TTF}}, 14); err == nil {
		t.Error("a family without a regular style was accepted")
	}
}

// TestRealStyles checks a full family draws as Go Mono does, with no
// made-up bold or italic.
func TestRealStyles(t *testing.T) {
	term := vt.New(24, 2)
	term.Write([]byte("regular \x1b[1mbold\x1b[m \x1b[3mitalic\x1b[m\r\n\x1b[?25l"))
	builtIn, _ := New(Options{Theme: testTheme})
	family, err := New(Options{Theme: testTheme, Font: goMono})
	if err != nil {
		t.Fatal(err)
	}
	a, b := builtIn.Image(term), family.Image(term)
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			t.Fatal("a family of Go Mono's four styles draws differently from Go Mono")
		}
	}
}

func TestFallbacksLoadOnlyWhenNeeded(t *testing.T) {
	loads := 0
	r, err := New(Options{Theme: testTheme, Fallbacks: []func() (Family, bool){
		func() (Family, bool) { loads++; return Family{{Data: gomono.TTF}}, true },
	}})
	if err != nil {
		t.Fatal(err)
	}
	term := vt.New(10, 1)
	term.Write([]byte("plain"))
	r.Image(term)
	if loads != 0 {
		t.Fatalf("a fallback was loaded for text Go Mono has")
	}
	term.Write([]byte("\U000f0001")) // icons Go Mono lacks
	r.Image(term)
	r.Image(term)
	if loads != 1 {
		t.Errorf("the fallback was loaded %d times, want once", loads)
	}
}
