package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/rec"
	"github.com/zachbonham/dvr-cli/internal/theme"
)

// clearScreen moves the cursor home and clears the screen.
const clearScreen = "\x1b[H\x1b[2J"

// recordingVar is set to 1 inside a recording.
const recordingVar = "DVR_RECORDING"

// errNested is returned when dvr rec runs inside a recording. Nesting is
// almost always a mistake: the recorded shell looks just like a normal
// one, so it is easy to forget it is running. Worse, rec -force onto the
// same file truncates it under the outer recorder, which keeps writing at
// its old offset and leaves a run of zero bytes at the start.
var errNested = errors.New("already inside a dvr recording; type exit to finish it " +
	"(to record inside a recording anyway, clear " + recordingVar + " first)")

// recordFlags are the flags rec and demo share.
type recordFlags struct {
	command   *string
	title     *string
	countdown *int
	clear     *bool
	noTheme   *bool
}

func addRecordFlags(set *flag.FlagSet, clearByDefault bool) recordFlags {
	return recordFlags{
		command:   set.String("command", "", "run `cmd` with your shell instead of an interactive shell"),
		title:     set.String("title", "", "title stored in the recording"),
		countdown: set.Int("countdown", 0, "count down `seconds` before recording starts"),
		clear:     set.Bool("clear", clearByDefault, "clear the screen before recording starts"),
		noTheme:   set.Bool("no-theme", false, "don't ask the terminal for its colors; render with the default theme"),
	}
}

func (f recordFlags) check() error {
	if os.Getenv(recordingVar) != "" {
		return errNested
	}
	if *f.countdown < 0 {
		return fmt.Errorf("-countdown must not be negative")
	}
	return nil
}

func setupRec(set *flag.FlagSet) runFunc {
	flags := addRecordFlags(set, false)
	force := set.Bool("force", false, "overwrite the output file if it exists")

	return func(s Streams, args []string) error {
		if err := flags.check(); err != nil {
			return err
		}
		path := args[0]
		mode := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if *force {
			mode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		f, err := os.OpenFile(path, mode, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s already exists (use -force to overwrite)", path)
		}
		if err != nil {
			return err
		}
		defer f.Close()

		started := func(colors string) string {
			return fmt.Sprintf("Recording to %s%s. Exit the shell to stop.", path, colors)
		}
		if err := record(s, f, flags, nil, started); err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Fprintf(s.Stderr, "Saved %s\n", path)
		return nil
	}
}

// record records a session into f. keys, if set, is told about typed
// input. started makes the message shown once recording starts, given a
// note on the colors captured.
func record(s Streams, f io.Writer, flags recordFlags, keys func(time.Duration, []byte), started func(colors string) string) error {
	argv := rec.DefaultShell()
	if *flags.command != "" {
		argv = rec.ShellCommand(*flags.command)
	}

	stdin, _ := s.Stdin.(*os.File)
	stdout, _ := s.Stdout.(*os.File)
	size, isTerm := rec.TerminalSize(stdout)
	if !isTerm {
		size = rec.DefaultSize
	}

	restoreOut, err := rec.EnableVTOutput(stdout)
	if err != nil {
		return fmt.Errorf("console mode: %w", err)
	}
	defer restoreOut()

	if *flags.countdown > 0 {
		countDown(s.Stdout, *flags.countdown)
	}
	if *flags.clear {
		fmt.Fprint(s.Stdout, clearScreen)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	opts := rec.Options{
		Command: argv,
		Env:     []string{recordingVar + "=1"},
		Size:    size,
		Stdout:  s.Stdout,
		Keys:    keys,
		Header: cast.Header{
			Timestamp: time.Now().Unix(),
			Title:     *flags.title,
			Env:       recordedEnv(argv[0]),
			Font:      recordedFont(),
		},
	}
	if isTerm {
		opts.Resize = rec.WatchResize(ctx, stdout)
	}

	restore, err := rec.MakeRaw(stdin)
	if err != nil {
		return fmt.Errorf("raw mode: %w", err)
	}
	defer restore()

	// Raw mode first, so the terminal's replies are neither echoed nor
	// held back until Enter.
	var colors string
	if s.Stdin != nil {
		in := rec.NewInput(s.Stdin)
		opts.Stdin = in
		if isTerm && rec.IsTerminal(stdin) && !*flags.noTheme {
			res, rest, _ := theme.Query(s.Stdout, in.ReadBefore, theme.Timeout)
			in.Unread(rest)
			console, hasConsole := theme.Console(stdout)
			opts.Header.Theme, colors = themeHeader(res, console, hasConsole)
		}
	}
	fmt.Fprintf(s.Stderr, "%s\r\n", started(colors))

	return rec.Record(ctx, f, opts)
}

// themeHeader picks the recording's theme and a note for the "Recording
// to" message. The terminal's reply to the color queries comes first, with
// the default theme for any color it did not report. If it reported none,
// the Windows console's color table is used (hasConsole is false
// elsewhere). Failing both, the header has no theme and the renderer uses
// the default.
func themeHeader(res theme.Result, console theme.Theme, hasConsole bool) (*cast.Theme, string) {
	switch {
	case res.Complete():
		return res.Theme.Cast(), " with your terminal's colors"
	case res.Reported():
		return res.Theme.Cast(), " with some of your terminal's colors"
	case hasConsole:
		return console.Cast(), " with your console's colors"
	default:
		return nil, " (your terminal didn't report its colors, so the default theme will be used)"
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

// recordedEnv is the environment saved in the header: the same SHELL and
// TERM that asciinema records. SHELL is the shell actually recorded, since
// on Windows the variable is usually unset or names a different shell
// (Git Bash sets it, but dvr records PowerShell).
func recordedEnv(shell string) map[string]string {
	env := map[string]string{"SHELL": shell}
	if v := os.Getenv("TERM"); v != "" {
		env["TERM"] = v
	}
	return env
}
