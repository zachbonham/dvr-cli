// Package theme reads the host terminal's colors and converts them to and
// from the asciicast theme format.
package theme

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

// Theme is a terminal color scheme: default foreground and background,
// and the 16 ANSI colors.
type Theme struct {
	FG, BG  color.RGBA
	Palette [16]color.RGBA
}

// Default is used for anything the terminal does not report. It is
// Windows Terminal's Campbell scheme.
var Default = Theme{
	FG: rgb(0xcc, 0xcc, 0xcc),
	BG: rgb(0x0c, 0x0c, 0x0c),
	Palette: [16]color.RGBA{
		rgb(0x0c, 0x0c, 0x0c), rgb(0xc5, 0x0f, 0x1f), rgb(0x13, 0xa1, 0x0e), rgb(0xc1, 0x9c, 0x00),
		rgb(0x00, 0x37, 0xda), rgb(0x88, 0x17, 0x98), rgb(0x3a, 0x96, 0xdd), rgb(0xcc, 0xcc, 0xcc),
		rgb(0x76, 0x76, 0x76), rgb(0xe7, 0x48, 0x56), rgb(0x16, 0xc6, 0x0c), rgb(0xf9, 0xf1, 0xa5),
		rgb(0x3b, 0x78, 0xff), rgb(0xb4, 0x00, 0x9e), rgb(0x61, 0xd6, 0xd6), rgb(0xf2, 0xf2, 0xf2),
	},
}

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 0xff} }

// Cast converts t to the recording header's format.
func (t Theme) Cast() *cast.Theme {
	p := make([]string, len(t.Palette))
	for i, c := range t.Palette {
		p[i] = hex(c)
	}
	return &cast.Theme{FG: hex(t.FG), BG: hex(t.BG), Palette: strings.Join(p, ":")}
}

// FromCast converts a recording header's theme. Colors it lacks, or cannot
// parse, come from Default. A nil theme gives Default.
func FromCast(ct *cast.Theme) Theme {
	t := Default
	if ct == nil {
		return t
	}
	if c, err := parseHex(ct.FG); err == nil {
		t.FG = c
	}
	if c, err := parseHex(ct.BG); err == nil {
		t.BG = c
	}
	if ct.Palette != "" {
		for i, s := range strings.Split(ct.Palette, ":") {
			if i >= len(t.Palette) {
				break
			}
			if c, err := parseHex(s); err == nil {
				t.Palette[i] = c
			}
		}
	}
	return t
}

func hex(c color.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func parseHex(s string) (color.RGBA, error) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, fmt.Errorf("theme: invalid color %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("theme: invalid color %q", s)
	}
	return rgb(uint8(v>>16), uint8(v>>8), uint8(v)), nil
}

// parseXColor parses a color as terminals report it in OSC replies:
// "rgb:R/G/B" with 1 to 4 hex digits per component, as XParseColor
// accepts, or "#rrggbb".
func parseXColor(s string) (color.RGBA, error) {
	if strings.HasPrefix(s, "#") {
		return parseHex(s)
	}
	spec, ok := strings.CutPrefix(s, "rgb:")
	if !ok {
		return color.RGBA{}, fmt.Errorf("theme: unsupported color %q", s)
	}
	parts := strings.Split(spec, "/")
	if len(parts) != 3 {
		return color.RGBA{}, fmt.Errorf("theme: invalid color %q", s)
	}
	var c [3]uint8
	for i, p := range parts {
		if len(p) < 1 || len(p) > 4 {
			return color.RGBA{}, fmt.Errorf("theme: invalid color %q", s)
		}
		v, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return color.RGBA{}, fmt.Errorf("theme: invalid color %q", s)
		}
		// Scale n hex digits to 8 bits: v / (16^n - 1) * 255, rounded.
		max := uint64(1)<<(4*len(p)) - 1
		c[i] = uint8((v*255 + max/2) / max)
	}
	return rgb(c[0], c[1], c[2]), nil
}
