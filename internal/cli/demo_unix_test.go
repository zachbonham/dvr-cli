//go:build unix

package cli

import (
	"context"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/rec"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

// TestDemoLeavesOutExit runs dvr demo in a terminal, types a command and
// then exit, and checks the GIF ends before exit was typed.
func TestDemoLeavesOutExit(t *testing.T) {
	t.Chdir(t.TempDir())
	pr, pw := io.Pipe()
	defer pw.Close()
	ft := &fakeTerminal{reply: "\x1b]4;0;rgb:00/00/00\x07\x1b[?62c", input: pw}
	go func() {
		// Give the shell time to start before each line.
		time.Sleep(1500 * time.Millisecond)
		pw.Write([]byte("echo one\r"))
		time.Sleep(1000 * time.Millisecond)
		pw.Write([]byte("exit\r"))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := rec.Record(ctx, io.Discard, rec.Options{
		Command: []string{os.Args[0], "demo"},
		Env:     []string{runAsDvrVar + "=1", recordingVar + "=", "SHELL=/bin/sh", "PS1=$ "},
		Stdin:   pr,
		Stdout:  ft,
	})
	if err != nil {
		t.Fatal(err)
	}
	ft.mu.Lock()
	out := ft.out.String()
	ft.mu.Unlock()

	m := regexp.MustCompile(`dvr render -trim-end ([0-9.]+) \[flags\] demo.cast demo.gif`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no -trim-end in the output:\n%s", out)
	}
	trim, _ := strconv.ParseFloat(m[1], 64)

	// Replay the recording up to the cut: "one" was printed, "exit" not yet
	// typed.
	h, events, err := readCast("demo.cast")
	if err != nil {
		t.Fatal(err)
	}
	cut := events[len(events)-1].Time - time.Duration(trim*float64(time.Second))
	term := vt.New(h.Width, h.Height)
	for _, e := range events {
		if e.Time > cut {
			break
		}
		term.Write([]byte(e.Data))
	}
	screen := term.String()
	if !strings.Contains(screen, "echo one\none") || strings.Contains(screen, "exit") {
		t.Errorf("screen at the cut:\n%s", screen)
	}
	if _, err := os.Stat("demo.gif"); err != nil {
		t.Error(err)
	}
}
