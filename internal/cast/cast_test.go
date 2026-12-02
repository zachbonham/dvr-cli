package cast

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestWriterFormat(t *testing.T) {
	var b bytes.Buffer
	w, err := NewWriter(&b, Header{
		Width: 80, Height: 24, Timestamp: 1700000000,
		Env: map[string]string{"SHELL": "/bin/zsh", "TERM": "xterm-256color"},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Output(250*time.Millisecond, []byte("a <b> & \"c\"\r\n\x1b[31m"))
	w.Resize(1500*time.Millisecond, 100, 30)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	want := `{"version":2,"width":80,"height":24,"timestamp":1700000000,"env":{"SHELL":"/bin/zsh","TERM":"xterm-256color"}}
[0.250000, "o", "a <b> & \"c\"\r\n\u001b[31m"]
[1.500000, "r", "100x30"]
`
	if got := b.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriterRejectsBadHeader(t *testing.T) {
	for _, h := range []Header{{Width: 0, Height: 24}, {Width: 80, Height: 24, Version: 3}} {
		if _, err := NewWriter(&bytes.Buffer{}, h); err == nil {
			t.Errorf("NewWriter(%+v) succeeded, want error", h)
		}
	}
}

func TestWriterSplitUTF8(t *testing.T) {
	// "é" is C3 A9, "€" is E2 82 AC, "😀" is F0 9F 98 80.
	whole := []byte("é€😀!")
	for split := 0; split <= len(whole); split++ {
		var b bytes.Buffer
		w, _ := NewWriter(&b, Header{Width: 80, Height: 24})
		w.Output(time.Second, whole[:split])
		w.Output(2*time.Second, whole[split:])
		w.Close()

		_, events, err := Decode(&b)
		if err != nil {
			t.Fatalf("split %d: %v", split, err)
		}
		var got strings.Builder
		for _, e := range events {
			if strings.ContainsRune(e.Data, '�') {
				t.Errorf("split %d: event %q contains a replacement character", split, e.Data)
			}
			got.WriteString(e.Data)
		}
		if got.String() != string(whole) {
			t.Errorf("split %d: got %q, want %q", split, got.String(), whole)
		}
	}
}

func TestWriterFlushesIncompleteTailOnClose(t *testing.T) {
	var b bytes.Buffer
	w, _ := NewWriter(&b, Header{Width: 80, Height: 24})
	w.Output(time.Second, []byte("ok\xe2\x82"))
	w.Close()

	_, events, err := Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Data != "ok" || events[1].Code != Output {
		t.Fatalf("events = %+v, want \"ok\" then the dangling bytes", events)
	}
}

func TestWriterTimeNeverGoesBackwards(t *testing.T) {
	var b bytes.Buffer
	w, _ := NewWriter(&b, Header{Width: 80, Height: 24})
	w.Output(2*time.Second, []byte("a"))
	w.Output(1*time.Second, []byte("b"))
	w.Close()

	_, events, _ := Decode(&b)
	if events[1].Time != 2*time.Second {
		t.Errorf("second event time = %v, want 2s", events[1].Time)
	}
}

func TestDecodeRoundTrip(t *testing.T) {
	var b bytes.Buffer
	w, _ := NewWriter(&b, Header{Width: 120, Height: 40, Title: "demo"})
	w.Output(100*time.Millisecond, []byte("$ ls\r\n"))
	w.Resize(time.Second, 90, 20)
	w.Close()

	h, events, err := Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	if h.Version != 2 || h.Width != 120 || h.Height != 40 || h.Title != "demo" {
		t.Errorf("header = %+v", h)
	}
	want := []Event{
		{Time: 100 * time.Millisecond, Code: Output, Data: "$ ls\r\n"},
		{Time: time.Second, Code: Resize, Data: "90x20"},
	}
	if len(events) != len(want) {
		t.Fatalf("got %d events, want %d", len(events), len(want))
	}
	for i := range want {
		if events[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, events[i], want[i])
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := map[string]string{
		"empty":       "",
		"bad header":  "not json\n",
		"version 1":   `{"version":1,"width":80,"height":24}` + "\n",
		"short event": `{"version":2,"width":80,"height":24}` + "\n[1.0, \"o\"]\n",
	}
	for name, in := range tests {
		if _, _, err := Decode(strings.NewReader(in)); err == nil {
			t.Errorf("%s: Decode succeeded, want error", name)
		}
	}
}

func TestParseSize(t *testing.T) {
	if c, r, err := ParseSize("132x43"); err != nil || c != 132 || r != 43 {
		t.Errorf("ParseSize(132x43) = %d, %d, %v", c, r, err)
	}
	for _, bad := range []string{"", "80", "80x", "x24", "0x24", "axb"} {
		if _, _, err := ParseSize(bad); err == nil {
			t.Errorf("ParseSize(%q) succeeded, want error", bad)
		}
	}
}
