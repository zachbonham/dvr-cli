// Package fonts finds installed fonts by name, and the font the user's
// terminal is set to.
package fonts

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font/sfnt"
)

// Styles, as indexes into Family.Styles.
const (
	Regular = iota
	Bold
	Italic
	BoldItalic
)

// Source is one font: a file, and its index if the file is a collection.
type Source struct {
	Path  string
	Index int
}

// Load reads the font's file.
func (s Source) Load() ([]byte, error) { return os.ReadFile(s.Path) }

// Family is an installed font family. A style it lacks is nil.
type Family struct {
	Name   string
	Styles [4]*Source
}

// Find looks for an installed font by name: its family name, full name
// ("Consolas Bold") or PostScript name ("Menlo-Regular"), in any case and
// with or without spaces. It first checks fonts whose file or registered
// names look like the name, then, if none matches, every installed font,
// which is slower.
func Find(name string) (Family, bool) {
	if fam, ok := findQuick(name); ok {
		return fam, true
	}
	var all []string
	for _, f := range fontFiles() {
		all = append(all, f.path)
	}
	for _, want := range wants(name) {
		if fam, ok := match(all, want); ok {
			return fam, true
		}
	}
	return Family{}, false
}

// findQuick is Find without the slow search of every font.
func findQuick(name string) (Family, bool) {
	for _, want := range wants(name) {
		var likely []string
		for _, f := range fontFiles() {
			label := normalize(f.label)
			if strings.HasPrefix(label, want) || strings.HasPrefix(want, trimStyle(label)) && len(trimStyle(label)) >= 4 {
				likely = append(likely, f.path)
			}
		}
		if fam, ok := match(likely, want); ok {
			return fam, true
		}
	}
	return Family{}, false
}

// wants are the normalized names to look for: the name, then without a
// style at its end ("Menlo-Regular" is a PostScript name; the font may
// call itself just "Menlo").
func wants(name string) []string {
	n := normalize(name)
	if n == "" {
		return nil
	}
	if t := trimStyle(n); t != n {
		return []string{n, t}
	}
	return []string{n}
}

// fontFile is an installed font file, with a label to match names
// against cheaply: its registered name on Windows, else its file name.
type fontFile struct {
	path  string
	label string
}

// fontFiles lists the installed font files, once per run. A file may be
// listed more than once, under each of its names.
var fontFiles = sync.OnceValue(listFontFiles)

// testDirs, if set, replaces the system's fonts in tests.
var testDirs []string

func listFontFiles() []fontFile {
	var out []fontFile
	add := func(path, label string) { out = append(out, fontFile{path, label}) }
	dirs := testDirs
	if dirs == nil {
		for _, f := range registeredFonts() {
			add(f.path, f.label)
		}
		dirs = fontDirs()
	}
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !isFontFile(path) {
				return nil
			}
			add(path, strings.TrimSuffix(d.Name(), filepath.Ext(path)))
			return nil
		})
	}
	return out
}

func isFontFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	}
	return false
}

// match reads the names of the fonts in files and collects the styles of
// the first family that has a font named want.
func match(files []string, want string) (Family, bool) {
	var fam Family
	var buf sfnt.Buffer
	seen := map[string]bool{}
	for _, path := range files {
		if key := strings.ToLower(path); seen[key] {
			continue
		} else {
			seen[key] = true
		}
		eachFont(path, func(f *sfnt.Font, index int) {
			n := names(f, &buf)
			if fam.Name == "" {
				if !n.matches(want) {
					return
				}
				fam.Name = n.family
			}
			if !strings.EqualFold(n.family, fam.Name) {
				return
			}
			if s, ok := n.style(); ok && fam.Styles[s] == nil {
				fam.Styles[s] = &Source{Path: path, Index: index}
			}
		})
	}
	if fam.Name == "" {
		return Family{}, false
	}
	if fam.Styles[Regular] == nil {
		// A family found by a style's name ("Consolas Bold") without its
		// regular style: use what there is.
		for _, s := range fam.Styles {
			if s != nil {
				fam.Styles[Regular] = s
				break
			}
		}
	}
	return fam, true
}

// eachFont calls fn with each font in a file, reading only the parts of
// the file it needs.
func eachFont(path string, fn func(f *sfnt.Font, index int)) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	if c, err := sfnt.ParseCollectionReaderAt(file); err == nil {
		for i := range c.NumFonts() {
			if f, err := c.Font(i); err == nil {
				fn(f, i)
			}
		}
		return
	}
	if f, err := sfnt.ParseReaderAt(file); err == nil {
		fn(f, 0)
	}
}

// fontNames are the names a font gives itself.
type fontNames struct {
	family     string // the typographic family if given: "CaskaydiaMono Nerd Font Mono"
	subfamily  string // "Bold Italic"
	full       string
	postscript string
	legacy     string // the family name for old software: "CaskaydiaMono NFM"
}

func names(f *sfnt.Font, buf *sfnt.Buffer) fontNames {
	get := func(id sfnt.NameID) string {
		s, _ := f.Name(buf, id)
		return s
	}
	n := fontNames{
		family:     get(sfnt.NameIDTypographicFamily),
		subfamily:  get(sfnt.NameIDTypographicSubfamily),
		full:       get(sfnt.NameIDFull),
		postscript: get(sfnt.NameIDPostScript),
		legacy:     get(sfnt.NameIDFamily),
	}
	if n.family == "" {
		n.family = n.legacy
	}
	if n.subfamily == "" {
		n.subfamily = get(sfnt.NameIDSubfamily)
	}
	return n
}

func (n fontNames) matches(want string) bool {
	for _, s := range []string{n.family, n.legacy, n.full, n.postscript} {
		if s != "" && normalize(s) == want {
			return true
		}
	}
	return false
}

// style says which of the four styles a font is. Other weights, like
// Light or SemiBold, are none of them.
func (n fontNames) style() (int, bool) {
	switch normalize(n.subfamily) {
	case "regular", "roman", "normal", "book", "":
		return Regular, true
	case "bold":
		return Bold, true
	case "italic", "oblique":
		return Italic, true
	case "bolditalic", "boldoblique":
		return BoldItalic, true
	}
	return 0, false
}

// normalize lowercases a name and drops everything but letters and
// digits, so "CaskaydiaMono Nerd Font Mono", "caskaydiamono-nerd-font-mono"
// and "CaskaydiaMonoNerdFontMono" are the same.
func normalize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// trimStyle drops a style from the end of a normalized file name, so
// "consolasbold" can match "consolas".
func trimStyle(s string) string {
	for _, suffix := range []string{"bolditalic", "boldoblique", "regular", "italic", "oblique", "bold"} {
		if t, ok := strings.CutSuffix(s, suffix); ok && t != "" {
			return t
		}
	}
	return s
}

// NerdFont returns an installed Nerd Font, preferring the Mono variants,
// whose icons are one cell wide. Prompts like oh-my-posh and Starship draw
// their icons with these.
func NerdFont() (Family, bool) {
	var mono, other string
	for _, f := range fontFiles() {
		n := normalize(f.label)
		if !strings.Contains(n, "nerdfont") && !strings.Contains(n, "nfm") {
			continue
		}
		if strings.Contains(n, "mono") || strings.Contains(n, "nfm") {
			if mono == "" {
				mono = f.path
			}
		} else if other == "" {
			other = f.path
		}
	}
	for _, path := range []string{mono, other} {
		if path == "" {
			continue
		}
		var family string
		var buf sfnt.Buffer
		eachFont(path, func(f *sfnt.Font, _ int) {
			if family == "" {
				family = names(f, &buf).family
			}
		})
		if fam, ok := findQuick(family); ok {
			return fam, true
		}
	}
	return Family{}, false
}

// Fallbacks are families to take characters from that the main font and
// Go Mono lack, in order: a Nerd Font for prompt icons, then the system's
// symbol and CJK fonts. Each is looked up when first needed.
func Fallbacks() []func() (Family, bool) {
	out := []func() (Family, bool){NerdFont}
	for _, name := range systemFallbacks {
		out = append(out, func() (Family, bool) { return findQuick(name) })
	}
	return out
}
