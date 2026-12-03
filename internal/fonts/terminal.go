package fonts

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Detected is what Terminal found: the terminal, and the font families
// its settings name, the one to try first first.
type Detected struct {
	Terminal string
	Families []string
}

// Terminal reads the settings of the terminal dvr is running in for the
// font it uses. It knows Windows Terminal, the Windows console, Ghostty,
// iTerm2, kitty, Alacritty and VS Code; on Linux it falls back to the
// system's monospace font.
func Terminal() (Detected, bool) {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	read := func(paths ...string) string {
		for _, p := range paths {
			if b, err := os.ReadFile(p); err == nil {
				return string(b)
			}
		}
		return ""
	}
	found := func(terminal string, families ...string) (Detected, bool) {
		families = slices.DeleteFunc(families, func(s string) bool { return strings.TrimSpace(s) == "" })
		return Detected{terminal, families}, len(families) > 0
	}

	switch {
	case os.Getenv("WT_SESSION") != "":
		if s := read(windowsTerminalSettings()...); s != "" {
			return found("Windows Terminal", windowsTerminalFont(s, os.Getenv("WT_PROFILE_ID")))
		}
	case os.Getenv("TERM_PROGRAM") == "vscode":
		return found("VS Code", vscodeFonts(read(vscodeSettings(home)...))...)
	case os.Getenv("TERM_PROGRAM") == "ghostty" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "":
		return found("Ghostty", ghosttyFont(read(
			filepath.Join(config, "ghostty", "config"),
			filepath.Join(home, "Library", "Application Support", "com.mitchellh.ghostty", "config"),
		)))
	case os.Getenv("TERM_PROGRAM") == "iTerm.app":
		out, _ := exec.Command("defaults", "read", "com.googlecode.iterm2", "New Bookmarks").Output()
		return found("iTerm2", itermFont(string(out)))
	case os.Getenv("KITTY_WINDOW_ID") != "":
		return found("kitty", kittyFont(read(filepath.Join(config, "kitty", "kitty.conf"))))
	case os.Getenv("ALACRITTY_WINDOW_ID") != "" || os.Getenv("ALACRITTY_SOCKET") != "":
		return found("Alacritty", alacrittyFont(read(
			filepath.Join(config, "alacritty", "alacritty.toml"),
			filepath.Join(os.Getenv("APPDATA"), "alacritty", "alacritty.toml"),
		)))
	}
	if face := consoleFont(); face != "" {
		return found("the Windows console", face)
	}
	if runtime.GOOS == "linux" {
		if out, err := exec.Command("fc-match", "-f", "%{family}", "monospace").Output(); err == nil {
			// fc-match may list several names for one family.
			return found("the system", strings.Split(string(out), ",")...)
		}
	}
	return Detected{}, false
}

// windowsTerminalSettings are where Windows Terminal keeps its settings:
// the Store and Preview builds, the unpackaged one, and the same seen from
// WSL. The most recently changed comes first.
func windowsTerminalSettings() []string {
	var patterns []string
	if runtime.GOOS == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		patterns = []string{
			filepath.Join(local, "Packages", "Microsoft.WindowsTerminal*", "LocalState", "settings.json"),
			filepath.Join(local, "Microsoft", "Windows Terminal", "settings.json"),
		}
	} else {
		patterns = []string{
			"/mnt/c/Users/*/AppData/Local/Packages/Microsoft.WindowsTerminal*/LocalState/settings.json",
			"/mnt/c/Users/*/AppData/Local/Microsoft/Windows Terminal/settings.json",
		}
	}
	var paths []string
	for _, p := range patterns {
		m, _ := filepath.Glob(p)
		paths = append(paths, m...)
	}
	modified := func(p string) int64 {
		if fi, err := os.Stat(p); err == nil {
			return fi.ModTime().UnixNano()
		}
		return 0
	}
	slices.SortFunc(paths, func(a, b string) int {
		ma, mb := modified(a), modified(b)
		switch {
		case ma > mb:
			return -1
		case ma < mb:
			return 1
		}
		return 0
	})
	return paths
}

// windowsTerminalFont reads the font of a profile from Windows Terminal's
// settings, or of the default profile if profileID is empty: the
// profile's own font, else the one set for all profiles, else Windows
// Terminal's default, Cascadia Mono.
func windowsTerminalFont(settings, profileID string) string {
	type fontSettings struct {
		Font struct {
			Face string `json:"face"`
		} `json:"font"`
		FontFace string `json:"fontFace"` // before Windows Terminal 1.10
	}
	type profile struct {
		fontSettings
		GUID string `json:"guid"`
	}
	var s struct {
		DefaultProfile string          `json:"defaultProfile"`
		Profiles       json.RawMessage `json:"profiles"`
	}
	if json.Unmarshal(stripJSONC(settings), &s) != nil {
		return ""
	}
	var profiles struct {
		Defaults fontSettings `json:"defaults"`
		List     []profile    `json:"list"`
	}
	if json.Unmarshal(s.Profiles, &profiles) != nil {
		// Old settings list the profiles directly.
		json.Unmarshal(s.Profiles, &profiles.List)
	}
	face := func(f fontSettings) string {
		if f.Font.Face != "" {
			return f.Font.Face
		}
		return f.FontFace
	}
	if profileID == "" {
		profileID = s.DefaultProfile
	}
	for _, p := range profiles.List {
		if strings.EqualFold(p.GUID, profileID) && face(p.fontSettings) != "" {
			return face(p.fontSettings)
		}
	}
	if f := face(profiles.Defaults); f != "" {
		return f
	}
	return "Cascadia Mono"
}

// stripJSONC turns JSON with comments and trailing commas, as Windows
// Terminal and VS Code write it, into JSON.
func stripJSONC(s string) []byte {
	var out []byte
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inString:
			out = append(out, c)
			if c == '\\' && i+1 < len(s) {
				i++
				out = append(out, s[i])
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			i--
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return out
			}
			i += end + 3
		default:
			out = append(out, c)
		}
	}
	// Trailing commas: a comma with only space before } or ].
	return trailingComma.ReplaceAll(out, []byte("$1"))
}

// trailingComma is safe to apply after comments are gone only because a
// string holding ", }" is unlikely in terminal settings.
var trailingComma = regexp.MustCompile(`,(\s*[}\]])`)

// vscodeSettings are VS Code's user settings on each system.
func vscodeSettings(home string) []string {
	switch runtime.GOOS {
	case "windows":
		return []string{filepath.Join(os.Getenv("APPDATA"), "Code", "User", "settings.json")}
	case "darwin":
		return []string{filepath.Join(home, "Library", "Application Support", "Code", "User", "settings.json")}
	}
	return []string{filepath.Join(home, ".config", "Code", "User", "settings.json")}
}

// vscodeFonts reads the terminal's font list from VS Code's settings,
// falling back to the editor's, as VS Code does.
func vscodeFonts(settings string) []string {
	var s map[string]any
	if json.Unmarshal(stripJSONC(settings), &s) != nil {
		return nil
	}
	for _, key := range []string{"terminal.integrated.fontFamily", "editor.fontFamily"} {
		if v, ok := s[key].(string); ok && v != "" {
			var out []string
			for _, f := range strings.Split(v, ",") {
				out = append(out, strings.Trim(strings.TrimSpace(f), `'"`))
			}
			return out
		}
	}
	return nil
}

// ghosttyFont reads font-family from a Ghostty config.
func ghosttyFont(config string) string {
	return configValue(config, "font-family", "=")
}

// kittyFont reads font_family from a kitty config.
func kittyFont(config string) string {
	return configValue(config, "font_family", " ")
}

// configValue returns the first "key sep value" line's value, unquoted.
func configValue(config, key, sep string) string {
	sc := bufio.NewScanner(strings.NewReader(config))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		rest, ok := strings.CutPrefix(line, key)
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if sep != " " {
			if rest, ok = strings.CutPrefix(rest, sep); !ok {
				continue
			}
		}
		if v := strings.Trim(strings.TrimSpace(rest), `"'`); v != "" {
			return v
		}
	}
	return ""
}

// alacrittyFont reads family from the [font.normal] table of an
// Alacritty config, or from an inline normal = { family = "..." }.
func alacrittyFont(config string) string {
	section := ""
	sc := bufio.NewScanner(strings.NewReader(config))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(line, "[] ")
			continue
		}
		if section == "font.normal" || section == "font" && strings.HasPrefix(line, "normal") {
			if m := alacrittyFamily.FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

var alacrittyFamily = regexp.MustCompile(`family\s*=\s*"([^"]+)"`)

// itermFont reads the first profile's font from iTerm2's preferences, as
// "defaults read" prints them: "Normal Font" = "MesloLGS-NF-Regular 13";
// It is a PostScript name followed by the size.
func itermFont(defaults string) string {
	m := itermNormalFont.FindStringSubmatch(defaults)
	if m == nil {
		return ""
	}
	name := m[1]
	if i := strings.LastIndexByte(name, ' '); i > 0 {
		name = name[:i]
	}
	return name
}

var itermNormalFont = regexp.MustCompile(`"Normal Font"\s*=\s*"([^"]+)"`)
