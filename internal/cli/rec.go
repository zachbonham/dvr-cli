package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/rec"
)

// errWindows is returned on Windows until the ConPTY recorder (M2) lands.
var errWindows = errors.New("recording on Windows is not supported yet; use WSL for now")

// clearScreen moves the cursor home and clears the screen.
const clearScreen = "\x1b[H\x1b[2J"

func setupRec(set *flag.FlagSet) runFunc {
	command := set.String("command", "", "run `cmd` with your shell instead of an interactive shell")
	title := set.String("title", "", "title stored in the recording")
	countdown := set.Int("countdown", 0, "count down `seconds` before recording starts")
	clear := set.Bool("clear", false, "clear the screen before recording starts")
	force := set.Bool("force", false, "overwrite the output file if it exists")

	return func(s Streams, args []string) error {
		if runtime.GOOS == "windows" {
			return errWindows
		}
		if *countdown < 0 {
			return fmt.Errorf("-countdown must not be negative")
		}

		path := args[0]
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if *force {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		f, err := os.OpenFile(path, flags, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s already exists (use -force to overwrite)", path)
		}
		if err != nil {
			return err
		}
		defer f.Close()

		argv := rec.DefaultShell()
		if *command != "" {
			argv = rec.ShellCommand(*command)
		}

		stdin, _ := s.Stdin.(*os.File)
		stdout, _ := s.Stdout.(*os.File)
		size, isTerm := rec.TerminalSize(stdout)
		if !isTerm {
			size = rec.DefaultSize
		}

		if *countdown > 0 {
			countDown(s.Stdout, *countdown)
		}
		if *clear {
			fmt.Fprint(s.Stdout, clearScreen)
		}
		fmt.Fprintf(s.Stderr, "Recording to %s. Exit the shell to stop.\r\n", path)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		opts := rec.Options{
			Command: argv,
			Env:     []string{"DVR_RECORDING=1"},
			Size:    size,
			Stdin:   s.Stdin,
			Stdout:  s.Stdout,
			Header: cast.Header{
				Timestamp: time.Now().Unix(),
				Title:     *title,
				Env:       recordedEnv(),
			},
		}
		if isTerm {
			opts.Resize = rec.WatchResize(ctx, stdout)
		}

		restore, err := rec.MakeRaw(stdin)
		if err != nil {
			return fmt.Errorf("raw mode: %w", err)
		}
		err = rec.Record(ctx, f, opts)
		restore()
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Fprintf(s.Stderr, "Saved %s\n", path)
		return nil
	}
}

// countDown prints a countdown on one line, then erases it.
func countDown(w io.Writer, seconds int) {
	for i := seconds; i > 0; i-- {
		fmt.Fprintf(w, "\rRecording starts in %d...", i)
		time.Sleep(time.Second)
	}
	fmt.Fprint(w, "\r\x1b[K")
}

// recordedEnv is the part of the environment saved in the header, the same
// variables asciinema records.
func recordedEnv() map[string]string {
	env := map[string]string{}
	for _, k := range []string{"SHELL", "TERM"} {
		if v := os.Getenv(k); v != "" {
			env[k] = v
		}
	}
	return env
}
