// Package cli parses the dvr command line and dispatches to subcommands.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Exit codes returned by Run.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// ErrNotImplemented is returned by subcommands that are not built yet.
var ErrNotImplemented = errors.New("not implemented yet")

// Streams are the standard streams a command runs with. When Stdin and
// Stdout are *os.File connected to a terminal, rec uses that terminal.
type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

const usage = `dvr records terminal sessions and renders them to GIF.

Usage:
  dvr rec [flags] <file.cast>              record a shell session
  dvr render [flags] <in.cast> <out.gif>   render a recording to GIF
  dvr version                              print the version

Run "dvr <command> -h" for a command's flags.
`

// runFunc runs a command with its positional arguments.
type runFunc func(s Streams, args []string) error

type command struct {
	name  string
	args  string // positional arguments, for usage text
	nargs int
	// setup defines the command's flags and returns the function that runs
	// it once they are parsed.
	setup func(fs *flag.FlagSet) runFunc
}

var commands = []command{
	{name: "rec", args: "<file.cast>", nargs: 1, setup: setupRec},
	{name: "render", args: "<in.cast> <out.gif>", nargs: 2, setup: setupRender},
}

// Run executes dvr with the given arguments (without the program name)
// and returns the process exit code.
func Run(args []string, s Streams, version string) int {
	if len(args) == 0 {
		fmt.Fprint(s.Stderr, usage)
		return ExitUsage
	}

	switch args[0] {
	case "-h", "-help", "--help", "help":
		fmt.Fprint(s.Stdout, usage)
		return ExitOK
	case "version", "-version", "--version":
		fmt.Fprintf(s.Stdout, "dvr %s\n", version)
		return ExitOK
	}

	for _, c := range commands {
		if c.name == args[0] {
			return runCommand(c, args[1:], s)
		}
	}

	fmt.Fprintf(s.Stderr, "dvr: unknown command %q\n\n%s", args[0], usage)
	return ExitUsage
}

func runCommand(c command, args []string, s Streams) int {
	fs := flag.NewFlagSet("dvr "+c.name, flag.ContinueOnError)
	fs.SetOutput(s.Stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: dvr %s [flags] %s\n", c.name, c.args)
		fs.PrintDefaults()
	}
	run := c.setup(fs)

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	if fs.NArg() != c.nargs {
		fmt.Fprintf(s.Stderr, "dvr %s: expected %d argument(s), got %d\n", c.name, c.nargs, fs.NArg())
		fs.Usage()
		return ExitUsage
	}

	if err := run(s, fs.Args()); err != nil {
		fmt.Fprintf(s.Stderr, "dvr %s: %v\n", c.name, err)
		return ExitError
	}
	return ExitOK
}

func setupRender(fs *flag.FlagSet) runFunc {
	return func(Streams, []string) error { return ErrNotImplemented }
}
