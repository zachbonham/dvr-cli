package cli

import (
	"image/gif"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExitLineStart(t *testing.T) {
	type key struct {
		at   time.Duration
		data string
	}
	s := time.Second
	tests := []struct {
		name string
		keys []key
		want time.Duration
		ok   bool
	}{
		{"typed exit", []key{{1 * s, "l"}, {2 * s, "s"}, {3 * s, "\r"}, {5 * s, "e"}, {6 * s, "xit"}, {7 * s, "\r"}}, 5 * s, true},
		{"pasted exit", []key{{1 * s, "ls\r"}, {5 * s, "exit\r"}}, 5 * s, true},
		{"ctrl-d", []key{{1 * s, "ls\r"}, {5 * s, "\x04"}}, 5 * s, true},
		{"only exit", []key{{1 * s, "e"}, {2 * s, "xit\r"}}, 1 * s, true},
		{"newline", []key{{1 * s, "ls\n"}, {5 * s, "exit\n"}}, 5 * s, true},
		{
			"terminal reports ignored",
			[]key{{1 * s, "ls\r"}, {2 * s, "\x1b[12;1R"}, {3 * s, "\x1b[I"}, {4 * s, "\x1b]11;rgb:0/0/0\x07"}, {5 * s, "exit\r"}},
			5 * s, true,
		},
		{"arrow keys count", []key{{1 * s, "ls\r"}, {4 * s, "\x1b[A"}, {5 * s, "\r"}}, 4 * s, true},
		{"no keys", nil, 0, false},
		{"no enter", []key{{1 * s, "abc"}}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var k keyLog
			for _, key := range tt.keys {
				k.add(key.at, []byte(key.data))
			}
			got, ok := k.exitLineStart()
			if got != tt.want || ok != tt.ok {
				t.Errorf("exitLineStart = %v, %v; want %v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestCreateCast(t *testing.T) {
	t.Chdir(t.TempDir())
	names := []string{}
	for range 3 {
		f, base, err := createCast("demo")
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		names = append(names, base)
	}
	if got := strings.Join(names, " "); got != "demo demo-2 demo-3" {
		t.Errorf("names = %s", got)
	}
	// A GIF without its recording also takes the name.
	os.WriteFile("talk.gif", nil, 0o644)
	f, base, err := createCast("talk")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if base != "talk-2" {
		t.Errorf("base = %s, want talk-2", base)
	}
}

func TestDemoCommand(t *testing.T) {
	notRecording(t)
	t.Chdir(t.TempDir())
	code, _, stderr := run([]string{"demo", "-command", "echo 'hi from dvr demo'", "-countdown", "0"}, "")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"Saved demo.gif: ", "The recording is in demo.cast. To change the GIF: dvr render [flags] demo.cast demo.gif"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr %q lacks %q", stderr, want)
		}
	}
	f, err := os.Open("demo.gif")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := gif.DecodeAll(f); err != nil {
		t.Errorf("demo.gif: %v", err)
	}
	cast, err := os.ReadFile("demo.cast")
	if err != nil || !strings.Contains(string(cast), "hi from dvr demo") {
		t.Errorf("demo.cast: %v, %q", err, cast)
	}

	// A second demo gets its own name, and a name may be given, with or
	// without .gif, before or after the flags.
	for _, args := range [][]string{
		{"demo", "-command", "echo again"},
		{"demo", "talk.gif", "-command", "echo talk"},
	} {
		if code, _, stderr := run(args, ""); code != ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
	}
	for _, name := range []string{"demo-2.gif", "demo-2.cast", "talk.gif", "talk.cast"} {
		if _, err := os.Stat(name); err != nil {
			t.Error(err)
		}
	}
}

func TestDemoErrors(t *testing.T) {
	notRecording(t)
	t.Chdir(t.TempDir())
	tests := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"demo", "a", "b"}, ExitUsage, "expected 0 to 1 argument(s), got 2"},
		{[]string{"demo", "-fps", "0"}, ExitError, "-fps must be between 1 and 50"},
		{[]string{"demo", "-countdown", "-1"}, ExitError, "-countdown must not be negative"},
		{[]string{"demo", "missing/dir/x"}, ExitError, "missing"},
	}
	for _, tt := range tests {
		code, _, stderr := run(tt.args, "")
		if code != tt.code || !strings.Contains(stderr, tt.want) {
			t.Errorf("%v: exit %d, stderr %q; want exit %d mentioning %q", tt.args, code, stderr, tt.code, tt.want)
		}
	}
	// Nothing was left behind.
	if files, _ := os.ReadDir("."); len(files) > 0 {
		t.Errorf("files left: %v", files)
	}

	t.Setenv(recordingVar, "1")
	if code, _, stderr := run([]string{"demo"}, ""); code != ExitError || !strings.Contains(stderr, "already inside a dvr recording") {
		t.Errorf("nested demo: exit %d, %q", code, stderr)
	}
}
