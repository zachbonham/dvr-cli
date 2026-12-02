//go:build unix

package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/rec"
)

// fakeTerminal plays a terminal emulator for dvr running in a PTY: it
// collects dvr's output and, when it sees the color queries, answers them
// on dvr's input the way a real terminal would.
type fakeTerminal struct {
	mu      sync.Mutex
	out     bytes.Buffer
	reply   string
	replied bool
	input   *io.PipeWriter
}

func (ft *fakeTerminal) Write(p []byte) (int, error) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.out.Write(p)
	// Reply after the last palette query. (Waiting for the DA1 query would
	// not work on Windows, where the console host answers it itself and
	// never passes it on.)
	if !ft.replied && strings.Contains(ft.out.String(), "\x1b]4;15;?") {
		ft.replied = true
		go ft.input.Write([]byte(ft.reply))
	}
	return len(p), nil
}

// runDvrInTerminal runs "dvr args..." in a PTY whose terminal answers
// color queries with reply.
func runDvrInTerminal(t *testing.T, reply string, args ...string) string {
	t.Helper()
	pr, pw := io.Pipe()
	defer pw.Close()
	ft := &fakeTerminal{reply: reply, input: pw}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := rec.Record(ctx, io.Discard, rec.Options{
		Command: append([]string{os.Args[0]}, args...),
		Env:     []string{runAsDvrVar + "=1", recordingVar + "="},
		Stdin:   pr,
		Stdout:  ft,
	})
	if err != nil {
		t.Fatalf("running dvr: %v", err)
	}
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return ft.out.String()
}

func decodeFile(t *testing.T, path string) (cast.Header, string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h, events, err := cast.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, e := range events {
		out.WriteString(e.Data)
	}
	return h, out.String()
}

func TestRecCapturesTerminalColors(t *testing.T) {
	var reply strings.Builder
	reply.WriteString("\x1b]10;rgb:e0e0/dede/f4f4\x1b\\\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\")
	for i := range 16 {
		fmt.Fprintf(&reply, "\x1b]4;%d;rgb:%02x%02x/0000/0000\x1b\\", i, i*16, i*16)
	}
	reply.WriteString("\x1b[?62;22c")

	path := filepath.Join(t.TempDir(), "demo.cast")
	screen := runDvrInTerminal(t, reply.String(), "rec", "-command", "echo recorded", path)

	if !strings.Contains(screen, "with your terminal's colors") {
		t.Errorf("screen = %q, want a note that colors were captured", screen)
	}
	h, recorded := decodeFile(t, path)
	if h.Theme == nil {
		t.Fatal("recording has no theme")
	}
	if h.Theme.FG != "#e0def4" || h.Theme.BG != "#1e1e2e" {
		t.Errorf("theme fg/bg = %s/%s", h.Theme.FG, h.Theme.BG)
	}
	if !strings.HasPrefix(h.Theme.Palette, "#000000:#100000:#200000:") {
		t.Errorf("theme palette = %s", h.Theme.Palette)
	}
	if !strings.Contains(recorded, "recorded") {
		t.Errorf("recording = %q, want the command output", recorded)
	}
}

func TestRecWithoutColorReplies(t *testing.T) {
	// The terminal answers only the DA1 query, like one that does not
	// support color queries.
	path := filepath.Join(t.TempDir(), "demo.cast")
	screen := runDvrInTerminal(t, "\x1b[?1;2c", "rec", "-command", "echo plain", path)

	if !strings.Contains(screen, "default theme will be used") {
		t.Errorf("screen = %q, want a note about the default theme", screen)
	}
	if h, _ := decodeFile(t, path); h.Theme != nil {
		t.Errorf("theme = %+v, want none", h.Theme)
	}
}

func TestRecNoThemeSkipsQuery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.cast")
	screen := runDvrInTerminal(t, "", "rec", "-no-theme", "-command", "echo plain", path)
	if strings.Contains(screen, "\x1b]10;?") {
		t.Error("-no-theme should not query the terminal")
	}
	if h, _ := decodeFile(t, path); h.Theme != nil {
		t.Errorf("theme = %+v, want none", h.Theme)
	}
}
