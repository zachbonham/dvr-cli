//go:build unix

package rec

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

// record runs opts and decodes the result.
func record(t *testing.T, opts Options) (cast.Header, []cast.Event, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var out, live bytes.Buffer
	opts.Stdout = &live
	if err := Record(ctx, &out, opts); err != nil {
		t.Fatalf("Record: %v", err)
	}
	h, events, err := cast.Decode(&out)
	if err != nil {
		t.Fatalf("Decode: %v\n%s", err, out.String())
	}

	var all strings.Builder
	for _, e := range events {
		if e.Code == cast.Output {
			all.WriteString(e.Data)
		}
	}
	if all.String() != live.String() {
		t.Errorf("recorded output differs from live output:\nrecorded %q\nlive     %q", all.String(), live.String())
	}
	return h, events, all.String()
}

func TestRecordCommand(t *testing.T) {
	h, events, output := record(t, Options{
		Command: []string{"/bin/sh", "-c", "printf 'hello\\n'; exit 3"},
		Size:    Size{Cols: 100, Rows: 30},
		Header:  cast.Header{Title: "test"},
	})

	if h.Width != 100 || h.Height != 30 || h.Title != "test" {
		t.Errorf("header = %+v", h)
	}
	if len(events) == 0 {
		t.Fatal("no events recorded")
	}
	// The PTY turns \n into \r\n.
	if !strings.Contains(output, "hello\r\n") {
		t.Errorf("output = %q, want it to contain %q", output, "hello\r\n")
	}
}

func TestRecordInteractiveShell(t *testing.T) {
	// Input goes through the PTY, so the shell sees it as typed keys.
	_, _, output := record(t, Options{
		Command: []string{"/bin/sh"},
		Env:     []string{"PS1=$ "},
		Stdin:   strings.NewReader("echo $((6 * 7))\nexit\n"),
	})
	if !strings.Contains(output, "42") {
		t.Errorf("output = %q, want it to contain 42", output)
	}
}

func TestRecordProgramSeesTerminal(t *testing.T) {
	_, _, output := record(t, Options{
		Command: []string{"/bin/sh", "-c", "test -t 0 && test -t 1 && stty size"},
		Size:    Size{Cols: 91, Rows: 17},
	})
	if !strings.Contains(output, "17 91") {
		t.Errorf("output = %q, want stty to report 17 91", output)
	}
}

func TestRecordResize(t *testing.T) {
	resize := make(chan Size, 1)
	resize <- Size{Cols: 120, Rows: 40}

	_, events, output := record(t, Options{
		Command: []string{"/bin/sh", "-c", "sleep 1; stty size"},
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
	if !strings.Contains(output, "40 120") {
		t.Errorf("output = %q, want stty to report the new size 40 120", output)
	}
}

func TestRecordTimestampsIncrease(t *testing.T) {
	_, events, _ := record(t, Options{
		Command: []string{"/bin/sh", "-c", "echo a; sleep 0.3; echo b"},
	})
	if len(events) < 2 {
		t.Fatalf("got %d events, want at least 2", len(events))
	}
	first, last := events[0].Time, events[len(events)-1].Time
	if last-first < 250*time.Millisecond {
		t.Errorf("events span %v, want about 300ms", last-first)
	}
}

func TestRecordBackgroundJobDoesNotHang(t *testing.T) {
	start := time.Now()
	record(t, Options{
		// The background sleep keeps the terminal open after sh exits.
		Command: []string{"/bin/sh", "-c", "sleep 30 & echo done"},
	})
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Record took %v, want it to stop shortly after the shell exits", d)
	}
}

func TestRecordMissingProgram(t *testing.T) {
	var out bytes.Buffer
	err := Record(context.Background(), &out, Options{Command: []string{"/no/such/program"}})
	if err == nil {
		t.Fatal("Record succeeded, want error")
	}
}
