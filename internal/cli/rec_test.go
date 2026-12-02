package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

func TestRecCommand(t *testing.T) {
	notRecording(t)
	path := filepath.Join(t.TempDir(), "demo.cast")
	code, stdout, stderr := run([]string{"rec", "-title", "Demo", "-clear", "-command", "echo 'hi from dvr'", path}, "")
	if code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	if !strings.HasPrefix(stdout, clearScreen) {
		t.Errorf("stdout = %q, want it to start with the clear-screen sequence", stdout)
	}
	if !strings.Contains(stdout, "hi from dvr") {
		t.Errorf("stdout = %q, want the live output", stdout)
	}
	if !strings.Contains(stderr, "Saved "+path) {
		t.Errorf("stderr = %q, want a saved message", stderr)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h, events, err := cast.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if h.Title != "Demo" || h.Width != 80 || h.Height != 24 || h.Timestamp == 0 {
		t.Errorf("header = %+v", h)
	}
	var out strings.Builder
	for _, e := range events {
		out.WriteString(e.Data)
	}
	if !strings.Contains(out.String(), "hi from dvr") {
		t.Errorf("recording = %q, want the command output", out.String())
	}
	if strings.Contains(out.String(), clearScreen) {
		t.Error("the clear-screen sequence should not be part of the recording")
	}
}

func TestRecRefusesToOverwrite(t *testing.T) {
	notRecording(t)
	path := filepath.Join(t.TempDir(), "demo.cast")
	os.WriteFile(path, []byte("keep me"), 0o644)

	code, _, stderr := run([]string{"rec", "-command", "echo ok", path}, "")
	if code != ExitError || !strings.Contains(stderr, "use -force") {
		t.Errorf("code = %d, stderr = %q; want an already-exists error", code, stderr)
	}
	if b, _ := os.ReadFile(path); string(b) != "keep me" {
		t.Errorf("file was changed to %q", b)
	}

	code, _, stderr = run([]string{"rec", "-force", "-command", "echo ok", path}, "")
	if code != ExitOK {
		t.Errorf("with -force: code = %d, stderr = %q", code, stderr)
	}
}

func TestRecRejectsNegativeCountdown(t *testing.T) {
	notRecording(t)
	path := filepath.Join(t.TempDir(), "demo.cast")
	code, _, stderr := run([]string{"rec", "-countdown", "-1", path}, "")
	if code != ExitError || !strings.Contains(stderr, "must not be negative") {
		t.Errorf("code = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("output file should not be created")
	}
}

// notRecording clears DVR_RECORDING, so these tests also pass when run
// from inside a dvr recording.
func notRecording(t *testing.T) {
	t.Helper()
	t.Setenv(recordingVar, "")
}

func TestRecRefusesToNest(t *testing.T) {
	t.Setenv(recordingVar, "1")
	path := filepath.Join(t.TempDir(), "demo.cast")
	os.WriteFile(path, []byte("outer recording"), 0o644)

	code, _, stderr := run([]string{"rec", "-force", "-command", "echo nested", path}, "")
	if code != ExitError || !strings.Contains(stderr, "already inside a dvr recording") {
		t.Errorf("code = %d, stderr = %q; want a nested-recording error", code, stderr)
	}
	if b, _ := os.ReadFile(path); string(b) != "outer recording" {
		t.Errorf("file was changed to %q; it must not be touched", b)
	}
}

func TestRecSetsRecordingVar(t *testing.T) {
	notRecording(t)
	path := filepath.Join(t.TempDir(), "demo.cast")
	cmd := "echo $" + recordingVar // sh
	if runtime.GOOS == "windows" {
		cmd = "echo $env:" + recordingVar // PowerShell
	}
	code, stdout, stderr := run([]string{"rec", "-command", cmd, path}, "")
	if code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "1\r\n") {
		t.Errorf("stdout = %q, want the recorded shell to print %s=1", stdout, recordingVar)
	}
}
