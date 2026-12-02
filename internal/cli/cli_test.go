package cli

import (
	"bytes"
	"strings"
	"testing"
)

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
		{name: "rec help", args: []string{"rec", "-h"}, wantCode: ExitOK, wantStderr: "Usage: dvr rec"},
		{name: "rec missing file", args: []string{"rec"}, wantCode: ExitUsage, wantStderr: "expected 1 argument(s), got 0"},
		{name: "rec unknown flag", args: []string{"rec", "-nope", "x.cast"}, wantCode: ExitUsage, wantStderr: "flag provided but not defined"},
		{name: "rec stub", args: []string{"rec", "x.cast"}, wantCode: ExitError, wantStderr: "not implemented yet"},
		{name: "render missing out", args: []string{"render", "x.cast"}, wantCode: ExitUsage, wantStderr: "expected 2 argument(s), got 1"},
		{name: "render stub", args: []string{"render", "x.cast", "x.gif"}, wantCode: ExitError, wantStderr: "not implemented yet"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tt.args, &stdout, &stderr, "1.2.3")

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstderr: %s", code, tt.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}
