package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// defaultDemoName is the file name demo uses without an argument.
const defaultDemoName = "demo"

// setupDemo is the one-step command: record, then write the GIF. It keeps
// the recording too, so the GIF can be rendered again with other flags.
func setupDemo(set *flag.FlagSet) runFunc {
	recFlags := addRecordFlags(set, true)
	renderFlags := addRenderFlags(set)

	return func(s Streams, args []string) error {
		if err := recFlags.check(); err != nil {
			return err
		}
		if err := renderFlags.check(); err != nil {
			return err
		}
		name := defaultDemoName
		if len(args) > 0 {
			name = strings.TrimSuffix(args[0], ".gif")
		}
		f, base, err := createCast(name)
		if err != nil {
			return err
		}
		defer f.Close()
		castPath, gifPath := base+".cast", base+".gif"

		var keys keyLog
		started := func(colors string) string {
			if *recFlags.command != "" {
				return fmt.Sprintf("Recording%s.", colors)
			}
			return fmt.Sprintf("Recording%s. Type exit when you're done; the GIF leaves that line out.", colors)
		}
		if err := record(s, f, recFlags, keys.add, started); err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}

		h, events, err := readCast(castPath)
		if err != nil {
			return err
		}
		edit := renderFlags.edit()
		// In a shell, the last thing typed is the line that ends it.
		if *recFlags.command == "" && len(events) > 0 {
			if cut, ok := keys.exitLineStart(); ok {
				edit.TrimEnd = max(events[len(events)-1].Time-cut, 0)
			}
		}
		r, font, err := renderFlags.renderer(h)
		if err != nil {
			return err
		}
		fmt.Fprintf(s.Stderr, "Making %s in %s...\n", gifPath, font)
		stats, size, err := writeGIF(gifPath, h, events, r, edit)
		if err != nil {
			return fmt.Errorf("%w (the recording is in %s)", err, castPath)
		}
		fmt.Fprintf(s.Stderr, "Saved %s: %s\n", gifPath, describe(stats, size))
		again := "dvr render"
		if edit.TrimEnd > 0 {
			// Rounded up, so the cut stays before the exit line.
			again += fmt.Sprintf(" -trim-end %.2f", math.Ceil(edit.TrimEnd.Seconds()*100)/100)
		}
		fmt.Fprintf(s.Stderr, "The recording is in %s. To change the GIF: %s [flags] %s %s\n", castPath, again, castPath, gifPath)
		return nil
	}
}

// createCast creates name.cast for a new demo, or name-2.cast and so on if
// name.cast or name.gif exists, so an earlier demo is never overwritten. It
// returns the file and the name used, without extension.
func createCast(name string) (*os.File, string, error) {
	for i := 1; ; i++ {
		base := name
		if i > 1 {
			base = fmt.Sprintf("%s-%d", name, i)
		}
		if _, err := os.Stat(base + ".gif"); err == nil {
			continue
		}
		f, err := os.OpenFile(base+".cast", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return f, base, nil
	}
}

// keyLog keeps when each piece of input was typed, and the input itself,
// in memory only, to find the line that ended the shell.
type keyLog struct {
	mu    sync.Mutex
	times []time.Duration
	data  [][]byte
}

func (k *keyLog) add(at time.Duration, data []byte) {
	if terminalReport.Match(data) {
		return // the terminal answering a query, not typing
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.times = append(k.times, at)
	k.data = append(k.data, bytes.Clone(data))
}

// terminalReport matches input that is only the terminal reporting
// something: the cursor position, focus changes, device attributes, or
// OSC replies such as colors. Shells ask for these as they run.
var terminalReport = regexp.MustCompile(`^(\x1b\[[0-9;?]*[RIOcn]|\x1b\][^\x07\x1b]*(\x07|\x1b\\))+$`)

// exitLineStart returns when the user started typing the last line: the
// one ended by Enter or Ctrl-D that closed the shell. It is the first key
// after the Enter before that one.
func (k *keyLog) exitLineStart() (time.Duration, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	end := -1
	for i := len(k.data) - 1; i >= 0; i-- {
		if bytes.ContainsAny(k.data[i], "\r\n\x04") {
			end = i
			break
		}
	}
	if end < 0 {
		return 0, false
	}
	start := 0
	for i := end - 1; i >= 0; i-- {
		if bytes.ContainsAny(k.data[i], "\r\n") {
			start = i + 1
			break
		}
	}
	return k.times[start], true
}
