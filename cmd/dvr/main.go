// Command dvr records terminal sessions and renders them to GIF.
package main

import (
	"os"

	"github.com/zachbonham/dvr-cli/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, version))
}
