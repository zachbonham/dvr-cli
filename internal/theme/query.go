package theme

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Timeout is how long Query waits for the terminal to answer.
const Timeout = time.Second

// Result is what Query learned.
type Result struct {
	// Theme has the reported colors, with Default for the rest.
	Theme Theme
	// FG, BG and Palette say which colors the terminal reported.
	FG, BG  bool
	Palette [16]bool
	// Answered is true if the terminal answered at all, even if it
	// reported no colors.
	Answered bool
}

// Complete reports whether the terminal reported every color.
func (r Result) Complete() bool {
	if !r.FG || !r.BG {
		return false
	}
	for _, ok := range r.Palette {
		if !ok {
			return false
		}
	}
	return true
}

// Reported reports whether the terminal reported any color.
func (r Result) Reported() bool {
	if r.FG || r.BG {
		return true
	}
	for _, ok := range r.Palette {
		if ok {
			return true
		}
	}
	return false
}

// ReadFunc returns the next input from the terminal that arrives before
// deadline. ok is false if nothing more will come in time.
type ReadFunc func(deadline time.Time) (b []byte, ok bool)

// lateReplies is how long Query keeps listening after the DA1 reply when
// colors are still missing. A terminal answers in order, so normally
// nothing more comes. On Windows, though, the console host in between
// answers DA1 itself at once and passes only the palette queries on to the
// real terminal, whose replies arrive after it.
const lateReplies = 200 * time.Millisecond

// Query asks the terminal for its colors with OSC 10 (foreground), OSC 11
// (background) and OSC 4 (palette), written to w, followed by a Primary
// Device Attributes (DA1) query, which every terminal answers. It reads the
// answers with read until it has every color and the DA1 reply, until
// lateReplies after the DA1 reply, or until timeout, whichever is first.
// So a terminal that ignores color queries costs little waiting.
//
// If the terminal reported palette colors but not its foreground or
// background (the Windows console host drops those queries), ANSI white
// and black from the palette stand in for them.
//
// Input that is not a reply, such as keys the user pressed meanwhile, is
// returned in rest so it can be passed on.
func Query(w io.Writer, read ReadFunc, timeout time.Duration) (res Result, rest []byte, err error) {
	var q strings.Builder
	q.WriteString("\x1b]10;?\x07\x1b]11;?\x07")
	for i := range 16 {
		fmt.Fprintf(&q, "\x1b]4;%d;?\x07", i)
	}
	q.WriteString("\x1b[c")
	if _, err := io.WriteString(w, q.String()); err != nil {
		return Result{Theme: Default}, nil, err
	}

	res.Theme = Default
	deadline := time.Now().Add(timeout)
	var buf []byte
	for !(res.Answered && res.Complete()) {
		b, ok := read(deadline)
		buf = append(buf, b...)
		var da1 bool
		buf, rest, da1 = parseReplies(buf, rest, &res)
		if da1 && !res.Answered {
			res.Answered = true
			if late := time.Now().Add(lateReplies); late.Before(deadline) {
				deadline = late
			}
		}
		if !ok {
			break
		}
	}
	if !res.FG && res.Palette[7] {
		res.Theme.FG = res.Theme.Palette[7]
	}
	if !res.BG && res.Palette[0] {
		res.Theme.BG = res.Theme.Palette[0]
	}
	return res, append(rest, buf...), nil
}

// parseReplies consumes complete replies from the start of buf, applying
// color replies to res and moving other input to rest. It returns the
// unconsumed tail (an incomplete sequence) and whether a DA1 reply was
// seen.
func parseReplies(buf, rest []byte, res *Result) (tail, newRest []byte, da1 bool) {
	for len(buf) > 0 {
		esc := bytes.IndexByte(buf, 0x1b)
		if esc < 0 {
			return nil, append(rest, buf...), da1
		}
		rest = append(rest, buf[:esc]...)
		buf = buf[esc:]
		if len(buf) < 2 {
			return buf, rest, da1 // lone ESC: wait for more
		}

		switch buf[1] {
		case ']':
			body, n := oscBody(buf)
			if n == 0 {
				return buf, rest, da1
			}
			if !applyColor(body, res) {
				rest = append(rest, buf[:n]...)
			}
			buf = buf[n:]

		case '[':
			end := 2
			for end < len(buf) && (buf[end] < 0x40 || buf[end] > 0x7e) {
				end++
			}
			if end == len(buf) {
				return buf, rest, da1
			}
			seq := buf[:end+1]
			buf = buf[end+1:]
			if seq[len(seq)-1] == 'c' && len(seq) > 3 && seq[2] == '?' {
				da1 = true
				continue
			}
			rest = append(rest, seq...) // a key such as an arrow

		default:
			rest = append(rest, buf[:2]...)
			buf = buf[2:]
		}
	}
	return nil, rest, da1
}

// oscBody returns the body of the OSC sequence at the start of b and the
// sequence's total length, or n == 0 if it is not complete yet. OSC ends
// with BEL or ST (ESC \).
func oscBody(b []byte) (body string, n int) {
	for i := 2; i < len(b); i++ {
		switch b[i] {
		case 0x07:
			return string(b[2:i]), i + 1
		case 0x1b:
			if i+1 < len(b) {
				if b[i+1] == '\\' {
					return string(b[2:i]), i + 2
				}
			} else {
				return "", 0
			}
		}
	}
	return "", 0
}

// applyColor applies one OSC color reply body, such as
// "11;rgb:1e1e/1e1e/2e2e" or "4;3;rgb:c1c1/9c9c/0000". It reports whether
// body was a color reply.
func applyColor(body string, res *Result) bool {
	code, val, ok := strings.Cut(body, ";")
	if !ok {
		return false
	}
	switch code {
	case "10", "11":
		c, err := parseXColor(val)
		if err != nil {
			return true // a reply, but one we cannot use
		}
		if code == "10" {
			res.Theme.FG, res.FG = c, true
		} else {
			res.Theme.BG, res.BG = c, true
		}
		return true
	case "4":
		idx, spec, ok := strings.Cut(val, ";")
		if !ok {
			return false
		}
		i, err := strconv.Atoi(idx)
		if err != nil || i < 0 || i >= len(res.Palette) {
			return true
		}
		if c, err := parseXColor(spec); err == nil {
			res.Theme.Palette[i], res.Palette[i] = c, true
		}
		return true
	}
	return false
}
