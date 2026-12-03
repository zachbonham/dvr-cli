package fonts

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
)

// useFonts makes the given files, named as given, the installed fonts.
func useFonts(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	testDirs = []string{dir}
	fontFiles = sync.OnceValue(listFontFiles)
	t.Cleanup(func() {
		testDirs = nil
		fontFiles = sync.OnceValue(listFontFiles)
	})
	return dir
}

func TestFind(t *testing.T) {
	dir := useFonts(t, map[string][]byte{
		"GoMono-Regular.ttf":    gomono.TTF,
		"GoMono-Bold.ttf":       gomonobold.TTF,
		"GoMono-Italic.ttf":     gomonoitalic.TTF,
		"GoMono-BoldItalic.ttf": gomonobolditalic.TTF,
		"Go-Regular.ttf":        goregular.TTF,
		"renamed.ttf":           goregular.TTF, // found only by reading names
	})
	for _, name := range []string{"Go Mono", "go mono", "GoMono", "go-mono", "Go Mono Bold", "GoMono-Regular"} {
		fam, ok := Find(name)
		if !ok {
			t.Errorf("Find(%q) found nothing", name)
			continue
		}
		if fam.Name != "Go Mono" {
			t.Errorf("Find(%q) = %q", name, fam.Name)
		}
		want := map[int]string{Regular: "GoMono-Regular.ttf", Bold: "GoMono-Bold.ttf", Italic: "GoMono-Italic.ttf", BoldItalic: "GoMono-BoldItalic.ttf"}
		for style, file := range want {
			if s := fam.Styles[style]; s == nil || s.Path != filepath.Join(dir, file) {
				t.Errorf("Find(%q) style %d = %+v, want %s", name, style, s, file)
			}
		}
	}
	if fam, ok := Find("Go"); !ok || fam.Styles[Bold] != nil || fam.Styles[Regular] == nil {
		t.Errorf("Find(Go) = %+v, %v; want regular only", fam, ok)
	}
	if _, ok := Find("No Such Font"); ok {
		t.Error("found a font that isn't installed")
	}
}

func TestFindByNamesInside(t *testing.T) {
	useFonts(t, map[string][]byte{"x1.ttf": gomono.TTF})
	if _, ok := findQuick("Go Mono"); ok {
		t.Error("the quick search read a file whose name doesn't match")
	}
	if fam, ok := Find("Go Mono"); !ok || fam.Styles[Regular] == nil {
		t.Errorf("Find = %+v, %v", fam, ok)
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"CaskaydiaMono Nerd Font Mono": "caskaydiamononerdfontmono",
		"SF-Mono_Regular":              "sfmonoregular",
		"":                             "",
	} {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"consolasbold": "consolas", "menloregular": "menlo", "bold": "bold", "fira": "fira"} {
		if got := trimStyle(in); got != want {
			t.Errorf("trimStyle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStyle(t *testing.T) {
	for sub, want := range map[string]int{"Regular": Regular, "Roman": Regular, "Bold": Bold, "Italic": Italic, "Bold Italic": BoldItalic, "Oblique": Italic} {
		if got, ok := (fontNames{subfamily: sub}).style(); !ok || got != want {
			t.Errorf("style(%q) = %d, %v", sub, got, ok)
		}
	}
	for _, sub := range []string{"SemiBold", "Light Italic", "ExtraLight"} {
		if _, ok := (fontNames{subfamily: sub}).style(); ok {
			t.Errorf("style(%q) is one of the four", sub)
		}
	}
}

func TestNerdFont(t *testing.T) {
	useFonts(t, map[string][]byte{"GoMono-Regular.ttf": gomono.TTF})
	if _, ok := NerdFont(); ok {
		t.Error("found a Nerd Font where there is none")
	}
}

// TestSystemFont looks for a font every Windows and macOS machine has.
func TestSystemFont(t *testing.T) {
	name := map[string]string{"windows": "Consolas", "darwin": "Menlo"}[runtime.GOOS]
	if name == "" {
		t.Skip("no font is on every machine")
	}
	start := time.Now()
	fam, ok := Find(name)
	if !ok || fam.Styles[Regular] == nil || fam.Styles[Bold] == nil {
		t.Fatalf("Find(%q) = %+v, %v", name, fam, ok)
	}
	t.Logf("found %s in %v", name, time.Since(start))
}
