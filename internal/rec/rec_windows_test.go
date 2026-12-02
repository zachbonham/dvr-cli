//go:build windows

package rec

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

func TestRecordCommand(t *testing.T) {
	h, events, output := record(t, Options{
		Command: []string{"cmd.exe", "/c", "echo hello from conpty"},
		Size:    Size{Cols: 100, Rows: 30},
		Header:  cast.Header{Title: "test"},
	})
	if h.Width != 100 || h.Height != 30 || h.Title != "test" {
		t.Errorf("header = %+v", h)
	}
	if len(events) == 0 {
		t.Fatal("no events recorded")
	}
	if !strings.Contains(output, "hello from conpty") {
		t.Errorf("output = %q, want it to contain the echoed text", output)
	}
}

func TestRecordExitCodeIsNotAnError(t *testing.T) {
	_, _, output := record(t, Options{
		Command: []string{"cmd.exe", "/c", "echo bye & exit /b 3"},
	})
	if !strings.Contains(output, "bye") {
		t.Errorf("output = %q, want it to contain bye", output)
	}
}

func TestRecordInteractiveShell(t *testing.T) {
	// Input goes through the ConPTY, so cmd sees it as typed keys. A
	// console's Enter key is a carriage return.
	_, _, output := record(t, Options{
		Command: []string{"cmd.exe", "/q"},
		Stdin:   strings.NewReader("set /a 6*7\rexit\r"),
	})
	if !strings.Contains(output, "42") {
		t.Errorf("output = %q, want it to contain 42", output)
	}
}

func TestRecordProgramSeesConsoleSize(t *testing.T) {
	_, _, output := record(t, Options{
		Command: []string{"cmd.exe", "/c", "mode con"},
		Size:    Size{Cols: 91, Rows: 17},
	})
	if !strings.Contains(output, "91") || !strings.Contains(output, "17") {
		t.Errorf("output = %q, want mode con to report 91 columns and 17 lines", output)
	}
}

func TestRecordResize(t *testing.T) {
	resize := make(chan Size, 1)
	resize <- Size{Cols: 120, Rows: 40}

	_, events, output := record(t, Options{
		// ping waits about a second, giving the resize time to land.
		Command: []string{"cmd.exe", "/c", "ping -n 2 127.0.0.1 >nul & mode con"},
		Size:    Size{Cols: 80, Rows: 24},
		Resize:  resize,
	})

	var resized bool
	for _, e := range events {
		if e.Code == cast.Resize && e.Data == "120x40" {
			resized = true
		}
	}
	if !resized {
		t.Errorf("no 120x40 resize event in %+v", events)
	}
	if !strings.Contains(output, "120") || !strings.Contains(output, "40") {
		t.Errorf("output = %q, want mode con to report the new size", output)
	}
}

func TestRecordStopsSoonAfterExit(t *testing.T) {
	start := time.Now()
	record(t, Options{Command: []string{"cmd.exe", "/c", "echo quick"}})
	if d := time.Since(start); d > drainTimeout+3*time.Second {
		t.Errorf("Record took %v, want it to stop shortly after the program exits", d)
	}
}

func TestFindShell(t *testing.T) {
	has := func(names ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, n := range names {
				if n == name {
					return `C:\bin\` + name, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	tests := []struct {
		name    string
		look    func(string) (string, error)
		comspec string
		want    string
	}{
		{"pwsh first", has("pwsh.exe", "powershell.exe"), `C:\Windows\system32\cmd.exe`, `C:\bin\pwsh.exe`},
		{"then powershell", has("powershell.exe"), `C:\Windows\system32\cmd.exe`, `C:\bin\powershell.exe`},
		{"then COMSPEC", has(), `C:\Windows\system32\cmd.exe`, `C:\Windows\system32\cmd.exe`},
		{"then cmd.exe", has(), "", "cmd.exe"},
	}
	for _, tt := range tests {
		if got := findShell(tt.look, tt.comspec); got != tt.want {
			t.Errorf("%s: findShell = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestShellArguments(t *testing.T) {
	if !isPowerShell(`C:\Program Files\PowerShell\7\pwsh.exe`) || !isPowerShell("powershell.exe") || isPowerShell("cmd.exe") {
		t.Error("isPowerShell misclassifies shells")
	}
	argv := ShellCommand("echo hi")
	if last := argv[len(argv)-1]; last != "echo hi" {
		t.Errorf("ShellCommand = %q, want the command last", argv)
	}
}
