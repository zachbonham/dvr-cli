//go:build windows

package rec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/xpty"
	"golang.org/x/sys/windows"
)

// prepareCmd has nothing to do on Windows: the ConPTY is attached when the
// process is spawned.
func prepareCmd(*exec.Cmd) {}

// afterStart has nothing to do on Windows. The ConPTY keeps its own end of
// the pipes until it is closed, which Record does once output goes quiet.
func afterStart(xpty.Pty) {}

// isPtyClosed reports whether err means the ConPTY's output pipe is gone.
// Closing the pseudo console breaks the pipe; closing our handle while a
// read is in flight can surface as an invalid handle or aborted operation.
func isPtyClosed(err error) bool {
	return errors.Is(err, windows.ERROR_BROKEN_PIPE) ||
		errors.Is(err, windows.ERROR_HANDLE_EOF) ||
		errors.Is(err, windows.ERROR_INVALID_HANDLE) ||
		errors.Is(err, windows.ERROR_OPERATION_ABORTED)
}

// findShell picks the shell to record: PowerShell 7 (pwsh), then Windows
// PowerShell, then cmd.exe. lookPath is exec.LookPath, passed in for tests.
func findShell(lookPath func(string) (string, error), comspec string) string {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := lookPath(name); err == nil {
			return p
		}
	}
	if comspec != "" {
		return comspec
	}
	return "cmd.exe"
}

func isPowerShell(shell string) bool {
	base := strings.ToLower(filepath.Base(shell))
	return base == "pwsh.exe" || base == "powershell.exe" || base == "pwsh" || base == "powershell"
}

// DefaultShell returns the interactive shell to record.
func DefaultShell() []string {
	sh := findShell(exec.LookPath, os.Getenv("COMSPEC"))
	if isPowerShell(sh) {
		return []string{sh, "-NoLogo"}
	}
	return []string{sh}
}

// ShellCommand returns the arguments that run command with the shell.
func ShellCommand(command string) []string {
	sh := findShell(exec.LookPath, os.Getenv("COMSPEC"))
	if isPowerShell(sh) {
		return []string{sh, "-NoLogo", "-Command", command}
	}
	return []string{sh, "/c", command}
}
