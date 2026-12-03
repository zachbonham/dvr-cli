package theme

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

// fakeTerminal replays canned input in chunks, as a terminal's replies
// might arrive split across reads.
func fakeTerminal(chunks ...string) ReadFunc {
	return func(deadline time.Time) ([]byte, bool) {
		if len(chunks) == 0 {
			return nil, false
		}
		c := chunks[0]
		chunks = chunks[1:]
		return []byte(c), true
	}
}

// fullReply answers every query, using ST or BEL as the terminator.
func fullReply(st string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\x1b]10;rgb:e0e0/dede/f4f4%s", st)
	fmt.Fprintf(&b, "\x1b]11;rgb:1e1e/1e1e/2e2e%s", st)
	for i := range 16 {
		fmt.Fprintf(&b, "\x1b]4;%d;rgb:%02x%02x/0000/0000%s", i, i*16, i*16, st)
	}
	b.WriteString("\x1b[?62;22c")
	return b.String()
}

func TestQuerySendsQueries(t *testing.T) {
	var out bytes.Buffer
	Query(&out, fakeTerminal(), 10*time.Millisecond)
	q := out.String()
	for _, want := range []string{"\x1b]10;?\x07", "\x1b]11;?\x07", "\x1b]4;0;?\x07", "\x1b]4;15;?\x07"} {
		if !strings.Contains(q, want) {
			t.Errorf("queries %q lack %q", q, want)
		}
	}
	if !strings.HasSuffix(q, "\x1b[c") {
		t.Errorf("queries %q should end with the DA1 query", q)
	}
}

func TestQueryFullReply(t *testing.T) {
	for name, st := range map[string]string{"ST": "\x1b\\", "BEL": "\x07"} {
		t.Run(name, func(t *testing.T) {
			res, rest, err := Query(&bytes.Buffer{}, fakeTerminal(fullReply(st)), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Answered || !res.Complete() {
				t.Errorf("result = %+v, want a complete answer", res)
			}
			if res.Theme.FG != rgb(0xe0, 0xde, 0xf4) || res.Theme.BG != rgb(0x1e, 0x1e, 0x2e) {
				t.Errorf("fg/bg = %v/%v", res.Theme.FG, res.Theme.BG)
			}
			if res.Theme.Palette[3] != rgb(0x30, 0, 0) {
				t.Errorf("palette[3] = %v", res.Theme.Palette[3])
			}
			if len(rest) != 0 {
				t.Errorf("rest = %q, want nothing", rest)
			}
		})
	}
}

func TestQueryRepliesSplitAcrossReads(t *testing.T) {
	reply := fullReply("\x1b\\")
	var chunks []string
	for i := 0; i < len(reply); i += 7 {
		chunks = append(chunks, reply[i:min(i+7, len(reply))])
	}
	res, rest, _ := Query(&bytes.Buffer{}, fakeTerminal(chunks...), time.Second)
	if !res.Complete() || len(rest) != 0 {
		t.Errorf("complete = %v, rest = %q", res.Complete(), rest)
	}
}

func TestQueryKeepsUserInput(t *testing.T) {
	// The user typed "ls", pressed an arrow key, then typed "x" while the
	// replies came in.
	res, rest, _ := Query(&bytes.Buffer{}, fakeTerminal(
		"l", "\x1b]11;rgb:0000/0000/0000\x07s\x1b[A", "\x1b[?1;2cx",
	), time.Second)
	if !res.BG || res.FG || !res.Answered {
		t.Errorf("result = %+v, want only BG reported", res)
	}
	if string(rest) != "ls\x1b[Ax" {
		t.Errorf("rest = %q, want the user's input %q", rest, "ls\x1b[Ax")
	}
}

func TestQueryPartialAnswer(t *testing.T) {
	// A terminal that answers fg/bg but not palette queries.
	res, _, _ := Query(&bytes.Buffer{}, fakeTerminal(
		"\x1b]10;rgb:ffff/ffff/ffff\x1b\\\x1b]11;rgb:0000/0000/0000\x1b\\\x1b[?1c",
	), time.Second)
	if !res.Reported() || res.Complete() {
		t.Errorf("reported = %v, complete = %v; want partial", res.Reported(), res.Complete())
	}
	if res.Theme.Palette != Default.Palette {
		t.Error("unreported palette colors should come from Default")
	}
}

func TestQueryRepliesAfterDA1(t *testing.T) {
	// The Windows console host answers DA1 itself at once and drops the
	// fg/bg queries; the real terminal's palette replies come after.
	var palette strings.Builder
	for i := range 16 {
		fmt.Fprintf(&palette, "\x1b]4;%d;rgb:%02x%02x/%02x%02x/%02x%02x\x1b\\", i, i, i, i, i, i, i)
	}
	res, rest, _ := Query(&bytes.Buffer{}, fakeTerminal("\x1b[?61;4c", palette.String()), time.Second)
	if !res.Answered || res.FG || res.BG {
		t.Errorf("result = %+v", res)
	}
	for i, ok := range res.Palette {
		if !ok {
			t.Errorf("palette color %d not captured", i)
		}
	}
	// fg and bg stand in from ANSI white and black.
	if res.Theme.FG != rgb(7, 7, 7) || res.Theme.BG != rgb(0, 0, 0) {
		t.Errorf("fg/bg = %v/%v, want palette 7 and 0", res.Theme.FG, res.Theme.BG)
	}
	if len(rest) != 0 {
		t.Errorf("rest = %q", rest)
	}
}

func TestQueryWaitsForDA1(t *testing.T) {
	// Every color arrives before DA1. Query must still read the DA1 reply,
	// or it would reach the recorded shell as typed input.
	full := fullReply("\x07")
	da1 := strings.Index(full, "\x1b[?")
	res, rest, _ := Query(&bytes.Buffer{}, fakeTerminal(full[:da1], full[da1:]+"k"), time.Second)
	if !res.Complete() || !res.Answered {
		t.Errorf("result = %+v", res)
	}
	if string(rest) != "k" {
		t.Errorf("rest = %q, want only the user's key", rest)
	}
}

func TestQueryStopsShortlyAfterDA1(t *testing.T) {
	// A terminal that answers only DA1: Query gives up lateReplies after it
	// rather than waiting for the full timeout.
	sent := false
	start := time.Now()
	Query(&bytes.Buffer{}, func(deadline time.Time) ([]byte, bool) {
		if !sent {
			sent = true
			return []byte("\x1b[?1;2c"), true
		}
		time.Sleep(time.Until(deadline))
		return nil, false
	}, 10*time.Second)
	if d := time.Since(start); d > lateReplies+time.Second {
		t.Errorf("Query took %v, want about %v", d, lateReplies)
	}
}

func TestQueryNoAnswer(t *testing.T) {
	start := time.Now()
	res, rest, err := Query(&bytes.Buffer{}, func(deadline time.Time) ([]byte, bool) {
		time.Sleep(time.Until(deadline))
		return nil, false
	}, 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if res.Answered || res.Reported() || res.Theme != Default || len(rest) != 0 {
		t.Errorf("result = %+v, rest = %q; want Default and nothing else", res, rest)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("Query took %v, want it to give up at the timeout", d)
	}
}

func TestQueryIncompleteReplyAtTimeout(t *testing.T) {
	// A sequence cut off by the timeout is passed on rather than lost.
	res, rest, _ := Query(&bytes.Buffer{}, fakeTerminal("a\x1b]11;rgb:00"), time.Second)
	if res.BG || string(rest) != "a\x1b]11;rgb:00" {
		t.Errorf("bg = %v, rest = %q", res.BG, rest)
	}
}

func TestQueryIgnoresUnusableReplies(t *testing.T) {
	res, rest, _ := Query(&bytes.Buffer{}, fakeTerminal(
		"\x1b]10;rgba:ffff/0000/0000/ffff\x07\x1b]4;99;rgb:00/00/00\x07\x1b]52;c;aGk=\x07\x1b[?1c",
	), time.Second)
	if res.Reported() {
		t.Errorf("result = %+v, want nothing reported", res)
	}
	// OSC 52 is not a color reply, so it is passed on.
	if string(rest) != "\x1b]52;c;aGk=\x07" {
		t.Errorf("rest = %q", rest)
	}
}
