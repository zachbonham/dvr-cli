//go:build unix

package rec

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"github.com/charmbracelet/x/xpty"
)

// prepareCmd makes the program a session leader with the PTY as its
// controlling terminal, so job control and Ctrl-C work inside the shell.
func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
}

// afterStart closes our copy of the PTY's slave end. Once the program and
// its children exit, reads from the master then fail with EIO instead of
// blocking forever.
func afterStart(p xpty.Pty) {
	if up, ok := p.(*xpty.UnixPty); ok {
		up.Slave().Close()
	}
}

// isPtyClosed reports whether err means the other end of the PTY is gone.
// Linux reports this as EIO.
func isPtyClosed(err error) bool {
	return errors.Is(err, syscall.EIO)
}

// DefaultShell returns the user's login shell, or /bin/sh.
func DefaultShell() []string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return []string{sh}
	}
	return []string{"/bin/sh"}
}

// ShellCommand returns the arguments that run command with the user's shell.
func ShellCommand(command string) []string {
	return append(DefaultShell(), "-c", command)
}
