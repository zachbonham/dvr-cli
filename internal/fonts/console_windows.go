//go:build windows

package fonts

import "golang.org/x/sys/windows/registry"

// consoleFont is the classic Windows console's font, from the user's
// console settings.
func consoleFont() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Console`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	face, _, err := k.GetStringValue("FaceName")
	if err != nil || face == "__DefaultTTFont__" {
		return ""
	}
	return face
}
