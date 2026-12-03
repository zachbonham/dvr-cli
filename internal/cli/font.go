package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/fonts"
	"github.com/zachbonham/dvr-cli/internal/render"
)

// builtIn is the name of the embedded font, which -font also takes.
const builtIn = "Go Mono"

// recordedFont is the font of the terminal dvr is recording in, as the
// recording's header keeps it: font families, the first to try first,
// joined by commas.
func recordedFont() string {
	d, ok := fonts.Terminal()
	if !ok {
		return ""
	}
	return strings.Join(d.Families, ", ")
}

// chooseFont picks the font to draw a recording with: the one -font
// names, as a file or an installed family; else the font of the terminal
// it was recorded in; else the font of the terminal dvr runs in now; else
// Go Mono. It says which it chose, and why, for the user.
func chooseFont(flag string, h cast.Header) (render.Family, string, error) {
	if flag != "" {
		if strings.EqualFold(strings.ReplaceAll(flag, " ", ""), "gomono") {
			return render.Family{}, builtIn, nil
		}
		if _, err := os.Stat(flag); err == nil {
			data, err := os.ReadFile(flag)
			if err != nil {
				return render.Family{}, "", err
			}
			return render.Family{{Data: data}}, flag, nil
		}
		fam, ok := fonts.Find(flag)
		if !ok {
			return render.Family{}, "", fmt.Errorf("-font: no font file or installed font named %q", flag)
		}
		f, err := load(fam)
		return f, fam.Name, err
	}

	var missing []string
	try := func(families []string, from string) (render.Family, string, bool) {
		for _, name := range families {
			name = strings.TrimSpace(name)
			if name == "" || strings.EqualFold(name, "monospace") {
				continue
			}
			fam, ok := fonts.Find(name)
			if !ok {
				missing = append(missing, name)
				continue
			}
			if f, err := load(fam); err == nil {
				return f, fmt.Sprintf("%s, %s", fam.Name, from), true
			}
		}
		return render.Family{}, "", false
	}
	if h.Font != "" {
		if f, note, ok := try(strings.Split(h.Font, ","), "the recording's font"); ok {
			return f, note, nil
		}
	}
	if d, ok := fonts.Terminal(); ok {
		if f, note, ok := try(d.Families, "as in "+d.Terminal); ok {
			return f, note, nil
		}
	}
	if len(missing) > 0 {
		return render.Family{}, fmt.Sprintf("%s, as %s is not installed", builtIn, strings.Join(missing, ", ")), nil
	}
	return render.Family{}, builtIn, nil
}

// load reads the files of an installed family.
func load(fam fonts.Family) (render.Family, error) {
	var out render.Family
	read := map[string][]byte{} // collections hold several styles
	for i, s := range fam.Styles {
		if s == nil {
			continue
		}
		data, ok := read[s.Path]
		if !ok {
			var err error
			if data, err = s.Load(); err != nil {
				if i == fonts.Regular {
					return out, err
				}
				continue
			}
			read[s.Path] = data
		}
		out[i] = &render.Font{Data: data, Index: s.Index}
	}
	return out, nil
}

// fallbacks are the installed families to take characters from that the
// chosen font lacks: prompt icons, symbols, CJK.
func fallbacks() []func() (render.Family, bool) {
	var out []func() (render.Family, bool)
	for _, find := range fonts.Fallbacks() {
		out = append(out, func() (render.Family, bool) {
			fam, ok := find()
			if !ok {
				return render.Family{}, false
			}
			f, err := load(fam)
			return f, err == nil
		})
	}
	return out
}
