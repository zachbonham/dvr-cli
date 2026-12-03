package theme

import (
	"image/color"
	"strings"
	"testing"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

func TestParseXColor(t *testing.T) {
	tests := []struct {
		in   string
		want color.RGBA
	}{
		{"rgb:ffff/0000/8080", rgb(0xff, 0x00, 0x80)},
		{"rgb:1e1e/1e1e/2e2e", rgb(0x1e, 0x1e, 0x2e)},
		{"rgb:ff/00/80", rgb(0xff, 0x00, 0x80)},
		{"rgb:f/0/8", rgb(0xff, 0x00, 0x88)},
		{"rgb:fff/000/800", rgb(0xff, 0x00, 0x80)},
		{"#0c0c0c", rgb(0x0c, 0x0c, 0x0c)},
	}
	for _, tt := range tests {
		got, err := parseXColor(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("parseXColor(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}
	for _, bad := range []string{"", "rgb:", "rgb:ff/00", "rgb:fffff/0/0", "rgb:zz/00/00", "rgba:ff/00/00/ff", "#fff", "red"} {
		if _, err := parseXColor(bad); err == nil {
			t.Errorf("parseXColor(%q) succeeded, want error", bad)
		}
	}
}

func TestCastRoundTrip(t *testing.T) {
	ct := Default.Cast()
	if ct.FG != "#cccccc" || ct.BG != "#0c0c0c" {
		t.Errorf("Cast() fg/bg = %s/%s", ct.FG, ct.BG)
	}
	if n := len(strings.Split(ct.Palette, ":")); n != 16 {
		t.Errorf("palette has %d colors, want 16", n)
	}
	if got := FromCast(ct); got != Default {
		t.Errorf("FromCast(Default.Cast()) = %+v, want Default", got)
	}
}

func TestFromCastFillsGaps(t *testing.T) {
	got := FromCast(&cast.Theme{FG: "#112233", BG: "bogus", Palette: "#000000:#ff0000"})
	if got.FG != rgb(0x11, 0x22, 0x33) {
		t.Errorf("FG = %v", got.FG)
	}
	if got.BG != Default.BG {
		t.Errorf("an unparsable BG should fall back to Default, got %v", got.BG)
	}
	if got.Palette[1] != rgb(0xff, 0, 0) || got.Palette[2] != Default.Palette[2] {
		t.Errorf("an 8-color or short palette should keep Default for the rest, got %v", got.Palette)
	}
	if FromCast(nil) != Default {
		t.Error("FromCast(nil) should be Default")
	}
}
