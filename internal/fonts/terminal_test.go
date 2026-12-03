package fonts

import (
	"slices"
	"testing"
)

func TestWindowsTerminalFont(t *testing.T) {
	settings := `{
    // Comments, as Windows Terminal writes them.
    "defaultProfile": "{61c54bbd-c2c6-5271-96e7-009a87ff44bf}",
    "profiles": {
        "defaults": { "font": { "face": "CaskaydiaMono Nerd Font" } },
        "list": [
            { "guid": "{61c54bbd-c2c6-5271-96e7-009a87ff44bf}", "name": "PowerShell" },
            { "guid": "{574e775e-4f2a-5b96-ac1e-a2962a402336}", "font": { "face": "CaskaydiaMono Nerd Font Mono", }, },
            /* an old one */ { "guid": "{0caa0dad-35be-5f56-a8ff-afceeeaa6101}", "fontFace": "Consolas" },
        ]
    },
}`
	for profile, want := range map[string]string{
		"":                                       "CaskaydiaMono Nerd Font",
		"{574E775E-4F2A-5B96-AC1E-A2962A402336}": "CaskaydiaMono Nerd Font Mono",
		"{0caa0dad-35be-5f56-a8ff-afceeeaa6101}": "Consolas",
		"{no-such-profile}":                      "CaskaydiaMono Nerd Font",
	} {
		if got := windowsTerminalFont(settings, profile); got != want {
			t.Errorf("profile %q: got %q, want %q", profile, got, want)
		}
	}
	if got := windowsTerminalFont(`{"profiles": []}`, ""); got != "Cascadia Mono" {
		t.Errorf("no font set: got %q", got)
	}
}

func TestStripJSONC(t *testing.T) {
	got := string(stripJSONC(`{"a": "http://x // y", /* c */ "b": [1, 2,], // d
}`))
	want := "{\"a\": \"http://x // y\",  \"b\": [1, 2] \n}"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestVSCodeFonts(t *testing.T) {
	got := vscodeFonts(`{
  "editor.fontFamily": "Consolas",
  "terminal.integrated.fontFamily": "'MesloLGS NF', monospace",
}`)
	if !slices.Equal(got, []string{"MesloLGS NF", "monospace"}) {
		t.Errorf("got %q", got)
	}
	if got := vscodeFonts(`{"editor.fontFamily": "Fira Code"}`); !slices.Equal(got, []string{"Fira Code"}) {
		t.Errorf("editor fallback: got %q", got)
	}
}

func TestConfigFonts(t *testing.T) {
	if got := ghosttyFont("# font-family = Nope\ntheme = x\nfont-family = \"JetBrains Mono\"\nfont-family = Second\n"); got != "JetBrains Mono" {
		t.Errorf("ghostty: %q", got)
	}
	if got := kittyFont("font_size 12\nfont_family      Fira Code\n"); got != "Fira Code" {
		t.Errorf("kitty: %q", got)
	}
	if got := alacrittyFont("[window]\nopacity = 1\n[font.normal]\nfamily = \"Hack Nerd Font\"\nstyle = \"Regular\"\n"); got != "Hack Nerd Font" {
		t.Errorf("alacritty table: %q", got)
	}
	if got := alacrittyFont("[font]\nnormal = { family = \"Iosevka\", style = \"Regular\" }\n"); got != "Iosevka" {
		t.Errorf("alacritty inline: %q", got)
	}
	if got := itermFont(`{ "Name" = Default; "Normal Font" = "MesloLGS-NF-Regular 13"; }`); got != "MesloLGS-NF-Regular" {
		t.Errorf("iterm: %q", got)
	}
}
