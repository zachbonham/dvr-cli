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

// Streams are the standard streams a command runs with. When Stdin and
// Stdout are *os.File connected to a terminal, rec uses that terminal.
type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

const usage = `dvr records terminal sessions and renders them to GIF.

Usage:
  dvr demo [flags] [name]                  record your shell, then make name.gif (default demo.gif)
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
	nargs int    // required positional arguments
	extra int    // optional positional arguments after those
	// setup defines the command's flags and returns the function that runs
	// it once they are parsed.
	setup func(fs *flag.FlagSet) runFunc
}

var commands = []command{
	{name: "demo", args: "[name]", extra: 1, setup: setupDemo},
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

	// Flags may come before or after the positional arguments: flag stops
	// at the first non-flag, so parse again after each one.
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return ExitOK
			}
			return ExitUsage
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
	if n := len(positional); n < c.nargs || n > c.nargs+c.extra {
		want := fmt.Sprint(c.nargs)
		if c.extra > 0 {
			want = fmt.Sprintf("%d to %d", c.nargs, c.nargs+c.extra)
		}
		fmt.Fprintf(s.Stderr, "dvr %s: expected %s argument(s), got %d\n", c.name, want, n)
		fs.Usage()
		return ExitUsage
	}

	if err := run(s, positional); err != nil {
		fmt.Fprintf(s.Stderr, "dvr %s: %v\n", c.name, err)
		return ExitError
	}
	return ExitOK
}
