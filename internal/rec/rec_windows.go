//go:build windows

package rec

import (
	"os/exec"

	"github.com/charmbracelet/x/xpty"
)

// Windows support (ConPTY) is milestone M2. These stubs keep the package
// building so the CLI can report that recording is not available yet.

func prepareCmd(*exec.Cmd) {}

func afterStart(xpty.Pty) {}

func isPtyClosed(error) bool { return false }

// DefaultShell returns cmd.exe until M2 adds proper shell detection.
func DefaultShell() []string { return []string{"cmd.exe"} }

// ShellCommand returns the arguments that run command with the shell.
func ShellCommand(command string) []string {
	return append(DefaultShell(), "/c", command)
}
