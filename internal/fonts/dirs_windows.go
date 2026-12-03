//go:build windows

package fonts

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// systemFallbacks are Windows fonts with symbols and CJK characters.
var systemFallbacks = []string{"Segoe UI Symbol", "Microsoft YaHei", "Yu Gothic", "Malgun Gothic", "Cascadia Mono"}

func fontDirs() []string {
	return []string{
		filepath.Join(windowsDir(), "Fonts"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\Windows\Fonts`),
	}
}

func windowsDir() string {
	if d := os.Getenv("WINDIR"); d != "" {
		return d
	}
	return `C:\Windows`
}

// registeredFonts lists the fonts Windows knows by name, for machines and
// for the user: "Consolas Bold (TrueType)" -> consolab.ttf.
func registeredFonts() []fontFile {
	var out []fontFile
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := k.ReadValueNames(0)
		for _, name := range names {
			file, _, err := k.GetStringValue(name)
			if err != nil || !isFontFile(file) {
				continue
			}
			if !filepath.IsAbs(file) {
				file = filepath.Join(windowsDir(), "Fonts", file)
			}
			label := strings.TrimSpace(strings.NewReplacer("(TrueType)", "", "(OpenType)", "").Replace(name))
			// A collection lists its fonts as "A & B".
			for _, part := range strings.Split(label, " & ") {
				out = append(out, fontFile{path: file, label: part})
			}
		}
		k.Close()
	}
	return out
}
