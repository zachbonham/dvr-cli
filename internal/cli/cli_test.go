package cli

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// run calls Run with in-memory streams.
func run(args []string, stdin string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	s := Streams{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut}
	code = Run(args, s, "1.2.3")
	return code, out.String(), errOut.String()
}

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "no args", args: nil, wantCode: ExitUsage, wantStderr: "Usage:"},
		{name: "help", args: []string{"-h"}, wantCode: ExitOK, wantStdout: "Usage:"},
		{name: "version", args: []string{"version"}, wantCode: ExitOK, wantStdout: "dvr 1.2.3"},
		{name: "unknown command", args: []string{"bogus"}, wantCode: ExitUsage, wantStderr: `unknown command "bogus"`},
		{name: "rec help", args: []string{"rec", "-h"}, wantCode: ExitOK, wantStderr: "-countdown seconds"},
		{name: "rec missing file", args: []string{"rec"}, wantCode: ExitUsage, wantStderr: "expected 1 argument(s), got 0"},
		{name: "rec unknown flag", args: []string{"rec", "-nope", "x.cast"}, wantCode: ExitUsage, wantStderr: "flag provided but not defined"},
		{name: "render missing out", args: []string{"render", "x.cast"}, wantCode: ExitUsage, wantStderr: "expected 2 argument(s), got 1"},
		{name: "render stub", args: []string{"render", "x.cast", "x.gif"}, wantCode: ExitError, wantStderr: "not implemented yet"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(tt.args, "")
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstderr: %s", code, tt.wantCode, stderr)
			}
			if !strings.Contains(stdout, tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout, tt.wantStdout)
			}
			if !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.wantStderr)
			}
		})
	}
}

func TestRecOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	code, _, stderr := run([]string{"rec", t.TempDir() + `\x.cast`}, "")
	if code != ExitError || !strings.Contains(stderr, "not supported yet") {
		t.Errorf("code = %d, stderr = %q; want a not-supported error", code, stderr)
	}
}
