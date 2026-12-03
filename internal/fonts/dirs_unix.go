//go:build !windows

package fonts

import (
	"os"
	"path/filepath"
	"runtime"
)

// systemFallbacks are fonts with symbols and CJK characters. Under WSL,
// the Windows ones are there too.
var systemFallbacks = func() []string {
	if runtime.GOOS == "darwin" {
		return []string{"Menlo", "Apple Symbols", "Hiragino Sans", "PingFang SC", "Apple SD Gothic Neo"}
	}
	return []string{
		"DejaVu Sans Mono", "Noto Sans Mono", "Noto Sans Symbols 2", "Noto Sans CJK SC", "Symbols Nerd Font Mono",
		"Segoe UI Symbol", "Microsoft YaHei",
	}
}()

func fontDirs() []string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library/Fonts")}
	}
	dirs := []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local/share/fonts"), filepath.Join(home, ".fonts")}
	return append(dirs, wslFontDirs()...)
}

// wslFontDirs are the Windows font folders, when running under WSL: the
// terminal is a Windows program, so its fonts are installed in Windows.
func wslFontDirs() []string {
	if os.Getenv("WSL_DISTRO_NAME") == "" {
		return nil
	}
	dirs := []string{"/mnt/c/Windows/Fonts"}
	users, _ := filepath.Glob("/mnt/c/Users/*/AppData/Local/Microsoft/Windows/Fonts")
	return append(dirs, users...)
}

// registeredFonts is Windows only.
func registeredFonts() []fontFile { return nil }
