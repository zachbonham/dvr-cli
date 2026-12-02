// Package rec runs a program in a pseudo-terminal and records its output
// as an asciicast.
package rec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/charmbracelet/x/xpty"
	"github.com/zachbonham/dvr-cli/internal/cast"
)

// Size is a terminal size in character cells.
type Size struct {
	Cols, Rows int
}

// DefaultSize is used when the real terminal size is unknown.
var DefaultSize = Size{Cols: 80, Rows: 24}

// drainTimeout is how long Record waits for the last output after the
// program exits. A background job that still holds the terminal open would
// otherwise keep the recording going forever.
const drainTimeout = 500 * time.Millisecond

// Options configure a recording.
type Options struct {
	// Command is the program and its arguments. Required.
	Command []string
	// Env is added to the current environment for the program.
	Env []string
	// Size is the initial terminal size. Zero means DefaultSize.
	Size Size
	// Stdin is forwarded to the program as typed input. May be nil.
	Stdin io.Reader
	// Stdout receives the program's output live. May be nil.
	Stdout io.Writer
	// Resize delivers terminal size changes. May be nil.
	Resize <-chan Size
	// Header is written to the recording. Width and Height are set from Size.
	Header cast.Header
}

// Record runs opts.Command in a new pseudo-terminal and writes an asciicast
// of its output to out. It returns when the program exits. The program's
// own exit status is not an error: a shell that exits non-zero still
// produced a good recording.
func Record(ctx context.Context, out io.Writer, opts Options) error {
	if len(opts.Command) == 0 {
		return errors.New("rec: no command")
	}
	size := opts.Size
	if size.Cols <= 0 || size.Rows <= 0 {
		size = DefaultSize
	}

	h := opts.Header
	h.Width, h.Height = size.Cols, size.Rows
	w, err := cast.NewWriter(out, h)
	if err != nil {
		return err
	}

	p, err := xpty.NewPty(size.Cols, size.Rows)
	if err != nil {
		return fmt.Errorf("rec: open pty: %w", err)
	}
	defer p.Close()

	cmd := exec.Command(opts.Command[0], opts.Command[1:]...)
	cmd.Env = append(os.Environ(), opts.Env...)
	prepareCmd(cmd)
	if err := p.Start(cmd); err != nil {
		return fmt.Errorf("rec: start %s: %w", opts.Command[0], err)
	}
	afterStart(p)

	start := time.Now()
	since := func() time.Duration { return time.Since(start) }

	readDone := make(chan error, 1)
	go func() { readDone <- copyOutput(p, opts.Stdout, w, since) }()

	if opts.Stdin != nil {
		// This goroutine can stay blocked reading stdin after the program
		// exits; it ends with the process.
		go io.Copy(p, opts.Stdin)
	}

	resizeCtx, stopResize := context.WithCancel(ctx)
	defer stopResize()
	if opts.Resize != nil {
		go func() {
			for {
				select {
				case s, ok := <-opts.Resize:
					if !ok {
						return
					}
					if s == size || s.Cols <= 0 || s.Rows <= 0 {
						continue
					}
					if err := p.Resize(s.Cols, s.Rows); err == nil {
						size = s
						w.Resize(since(), s.Cols, s.Rows)
					}
				case <-resizeCtx.Done():
					return
				}
			}
		}()
	}

	waitErr := xpty.WaitProcess(ctx, cmd)

	var readErr error
	select {
	case readErr = <-readDone:
	case <-time.After(drainTimeout):
		p.Close()
		readErr = <-readDone
	}
	stopResize()

	if err := w.Close(); err != nil {
		return fmt.Errorf("rec: write recording: %w", err)
	}
	var exitErr *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exitErr) {
		return fmt.Errorf("rec: %w", waitErr)
	}
	if readErr != nil {
		return fmt.Errorf("rec: read pty: %w", readErr)
	}
	return nil
}

// copyOutput copies the program's output to stdout and the recording
// until the terminal closes.
func copyOutput(p io.Reader, stdout io.Writer, w *cast.Writer, since func() time.Duration) error {
	buf := make([]byte, 32*1024)
	for {
		n, err := p.Read(buf)
		if n > 0 {
			t := since()
			if stdout != nil {
				stdout.Write(buf[:n])
			}
			if werr := w.Output(t, buf[:n]); werr != nil {
				return werr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) || isPtyClosed(err) {
				return nil
			}
			return err
		}
	}
}
