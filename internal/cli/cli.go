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

const usage = `dvr records terminal sessions and renders them to GIF.

Usage:
  dvr rec [flags] <file.cast>              record a shell session
  dvr render [flags] <in.cast> <out.gif>   render a recording to GIF
  dvr version                              print the version

Run "dvr <command> -h" for a command's flags.
`

type command struct {
	name  string
	args  string // positional arguments, for usage text
	nargs int
	run   func(fs *flag.FlagSet, stdout, stderr io.Writer) error
}

var commands = []command{
	{name: "rec", args: "<file.cast>", nargs: 1, run: runRec},
	{name: "render", args: "<in.cast> <out.gif>", nargs: 2, run: runRender},
}

// Run executes dvr with the given arguments (without the program name)
// and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer, version string) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitUsage
	}

	switch args[0] {
	case "-h", "-help", "--help", "help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	case "version", "-version", "--version":
		fmt.Fprintf(stdout, "dvr %s\n", version)
		return ExitOK
	}

	for _, c := range commands {
		if c.name == args[0] {
			return runCommand(c, args[1:], stdout, stderr)
		}
	}

	fmt.Fprintf(stderr, "dvr: unknown command %q\n\n%s", args[0], usage)
	return ExitUsage
}

func runCommand(c command, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("dvr "+c.name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: dvr %s [flags] %s\n", c.name, c.args)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	if fs.NArg() != c.nargs {
		fmt.Fprintf(stderr, "dvr %s: expected %d argument(s), got %d\n", c.name, c.nargs, fs.NArg())
		fs.Usage()
		return ExitUsage
	}

	if err := c.run(fs, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "dvr %s: %v\n", c.name, err)
		return ExitError
	}
	return ExitOK
}

func runRec(fs *flag.FlagSet, stdout, stderr io.Writer) error {
	return ErrNotImplemented
}

func runRender(fs *flag.FlagSet, stdout, stderr io.Writer) error {
	return ErrNotImplemented
}
