// Package cast reads and writes asciicast v2 recordings.
//
// The format is newline-delimited JSON: a header object on the first line,
// then one event per line as [time, code, data]. See
// https://docs.asciinema.org/manual/asciicast/v2/.
package cast

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Version is the asciicast format version this package writes.
const Version = 2

// Event codes.
const (
	Output = "o" // data written to the terminal
	Input  = "i" // data typed by the user
	Resize = "r" // terminal resized, data is "COLSxROWS"
	Marker = "m" // a marker, data is its label
)

// Header is the first line of a recording.
type Header struct {
	Version   int               `json:"version"`
	Width     int               `json:"width"`
	Height    int               `json:"height"`
	Timestamp int64             `json:"timestamp,omitempty"`
	Title     string            `json:"title,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Theme     *Theme            `json:"theme,omitempty"`
	// Font is the font of the terminal the recording was made in, as font
	// families joined by commas. It is dvr's own: asciicast has no font.
	Font string `json:"dvr_font,omitempty"`
}

// Theme is the terminal's colors, as asciicast v2 stores them: "#rrggbb"
// strings, with the palette's 8 or 16 colors joined by colons.
type Theme struct {
	FG      string `json:"fg"`
	BG      string `json:"bg"`
	Palette string `json:"palette"`
}

// Event is one line after the header.
type Event struct {
	Time time.Duration // since the start of the recording
	Code string
	Data string
}

// Writer writes a recording. It is safe for concurrent use.
//
// Output data may arrive split in the middle of a UTF-8 sequence. Writer
// holds back an incomplete trailing sequence until the rest arrives, so a
// multi-byte character is never turned into replacement characters.
type Writer struct {
	mu      sync.Mutex
	w       *bufio.Writer
	pending []byte
	last    time.Duration
}

// NewWriter writes the header to w and returns a Writer for the events.
// If h.Version is zero it is set to Version.
func NewWriter(w io.Writer, h Header) (*Writer, error) {
	if h.Version == 0 {
		h.Version = Version
	}
	if h.Version != Version {
		return nil, fmt.Errorf("cast: unsupported version %d", h.Version)
	}
	if h.Width <= 0 || h.Height <= 0 {
		return nil, fmt.Errorf("cast: invalid size %dx%d", h.Width, h.Height)
	}

	bw := bufio.NewWriter(w)
	line, err := marshal(h)
	if err != nil {
		return nil, err
	}
	bw.Write(line)
	bw.WriteByte('\n')
	return &Writer{w: bw}, nil
}

// Output records data written to the terminal at time t.
func (w *Writer) Output(t time.Duration, data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	buf := append(w.pending, data...)
	cut := completeUTF8(buf)
	w.pending = append([]byte(nil), buf[cut:]...)
	if cut == 0 {
		return nil
	}
	return w.event(t, Output, string(buf[:cut]))
}

// Resize records a change of terminal size at time t.
func (w *Writer) Resize(t time.Duration, cols, rows int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.event(t, Resize, fmt.Sprintf("%dx%d", cols, rows))
}

// Close writes any held-back output and flushes. It does not close the
// underlying writer.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pending) > 0 {
		if err := w.event(w.last, Output, string(w.pending)); err != nil {
			return err
		}
		w.pending = nil
	}
	return w.w.Flush()
}

// event writes one event line. Times never go backwards, even if the
// caller's clock readings are reordered by concurrent writers.
func (w *Writer) event(t time.Duration, code, data string) error {
	if t < w.last {
		t = w.last
	}
	w.last = t

	s, err := marshal(data)
	if err != nil {
		return err
	}
	w.w.WriteByte('[')
	w.w.WriteString(formatTime(t))
	w.w.WriteString(`, "`)
	w.w.WriteString(code)
	w.w.WriteString(`", `)
	w.w.Write(s)
	_, err = w.w.WriteString("]\n")
	return err
}

// Decode reads a whole recording.
func Decode(r io.Reader) (Header, []Event, error) {
	var h Header
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return h, nil, err
		}
		return h, nil, errors.New("cast: empty recording")
	}
	if err := json.Unmarshal(sc.Bytes(), &h); err != nil {
		return h, nil, fmt.Errorf("cast: header: %w", err)
	}
	if h.Version != Version {
		return h, nil, fmt.Errorf("cast: unsupported version %d", h.Version)
	}

	var events []Event
	for n := 2; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var raw []json.RawMessage
		if err := json.Unmarshal(line, &raw); err != nil || len(raw) != 3 {
			return h, events, fmt.Errorf("cast: line %d: malformed event", n)
		}
		var secs float64
		var e Event
		if err := json.Unmarshal(raw[0], &secs); err != nil {
			return h, events, fmt.Errorf("cast: line %d: bad time: %w", n, err)
		}
		if err := json.Unmarshal(raw[1], &e.Code); err != nil {
			return h, events, fmt.Errorf("cast: line %d: bad code: %w", n, err)
		}
		if err := json.Unmarshal(raw[2], &e.Data); err != nil {
			return h, events, fmt.Errorf("cast: line %d: bad data: %w", n, err)
		}
		e.Time = time.Duration(secs * float64(time.Second))
		events = append(events, e)
	}
	return h, events, sc.Err()
}

// ParseSize parses the data of a resize event, "COLSxROWS".
func ParseSize(data string) (cols, rows int, err error) {
	c, r, ok := strings.Cut(data, "x")
	if ok {
		cols, err = strconv.Atoi(c)
		if err == nil {
			rows, err = strconv.Atoi(r)
		}
	}
	if !ok || err != nil || cols <= 0 || rows <= 0 {
		return 0, 0, fmt.Errorf("cast: invalid size %q", data)
	}
	return cols, rows, nil
}

// marshal encodes v as JSON without escaping <, > and &.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

func formatTime(t time.Duration) string {
	return strconv.FormatFloat(t.Seconds(), 'f', 6, 64)
}

// completeUTF8 returns the length of the longest prefix of b that does not
// end in an incomplete UTF-8 sequence. Invalid bytes count as complete.
func completeUTF8(b []byte) int {
	// A sequence is at most 4 bytes, so only the last 3 can be an
	// unfinished one.
	for i := len(b) - 1; i >= 0 && i >= len(b)-3; i-- {
		c := b[i]
		if c < utf8.RuneSelf {
			return len(b) // ASCII: nothing pending
		}
		if utf8.RuneStart(c) {
			if utf8.FullRune(b[i:]) {
				return len(b)
			}
			return i
		}
	}
	return len(b)
}
