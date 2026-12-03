package cli

import (
	"os"
	"testing"
)

// runAsDvrVar makes the test binary act as dvr itself, so tests can run
// the real command in a terminal they control.
const runAsDvrVar = "DVR_TEST_RUN_AS_DVR"

func TestMain(m *testing.M) {
	if os.Getenv(runAsDvrVar) == "1" {
		s := Streams{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
		os.Exit(Run(os.Args[1:], s, "test"))
	}
	os.Exit(m.Run())
}
