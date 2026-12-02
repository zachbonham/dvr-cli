package rec

import (
	"bytes"
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
)

// record runs opts and decodes the result. It also checks that what was
// shown live matches what was recorded.
func record(t *testing.T, opts Options) (cast.Header, []cast.Event, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var out, live bytes.Buffer
	opts.Stdout = &live
	if err := Record(ctx, &out, opts); err != nil {
		t.Fatalf("Record: %v", err)
	}
	h, events, err := cast.Decode(&out)
	if err != nil {
		t.Fatalf("Decode: %v\n%s", err, out.String())
	}

	var all strings.Builder
	for _, e := range events {
		if e.Code == cast.Output {
			all.WriteString(e.Data)
		}
	}
	if all.String() != live.String() {
		t.Errorf("recorded output differs from live output:\nrecorded %q\nlive     %q", all.String(), live.String())
	}
	return h, events, all.String()
}

func TestRecordMissingProgram(t *testing.T) {
	var out bytes.Buffer
	err := Record(context.Background(), &out, Options{Command: []string{"/no/such/program"}})
	if err == nil {
		t.Fatal("Record succeeded, want error")
	}
}

func TestDrain(t *testing.T) {
	start := time.Now()
	since := func() time.Duration { return time.Since(start) }

	t.Run("copier finishes on its own", func(t *testing.T) {
		done := make(chan error, 1)
		done <- nil
		var last atomic.Int64
		closed := false
		drain(done, since, &last, func() error { closed = true; return nil })
		if closed {
			t.Error("closed the terminal although the copier had finished")
		}
	})

	t.Run("quiet output closes the terminal", func(t *testing.T) {
		done := make(chan error, 1)
		var last atomic.Int64
		last.Store(int64(since()))
		begin := time.Now()
		drain(done, since, &last, func() error { done <- nil; return nil })
		if d := time.Since(begin); d < drainQuiet || d > drainTimeout {
			t.Errorf("drain took %v, want about %v", d, drainQuiet)
		}
	})

	t.Run("steady output stops at the timeout", func(t *testing.T) {
		done := make(chan error, 1)
		var last atomic.Int64
		stop := make(chan struct{})
		go func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(drainQuiet / 4):
					last.Store(int64(since()))
				}
			}
		}()
		begin := time.Now()
		drain(done, since, &last, func() error { close(stop); done <- nil; return nil })
		if d := time.Since(begin); d < drainTimeout {
			t.Errorf("drain took %v, want it to wait for the %v timeout", d, drainTimeout)
		}
	})
}
