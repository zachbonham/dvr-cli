//go:build !windows

package fonts

// consoleFont is Windows only.
func consoleFont() string { return "" }
