package rec

import (
	"io"
	"testing"
	"time"
)

func TestInputReadBeforeThenRead(t *testing.T) {
	r, w := io.Pipe()
	in := NewInput(r)

	go w.Write([]byte("reply"))
	b, ok := in.ReadBefore(time.Now().Add(time.Second))
	if !ok || string(b) != "reply" {
		t.Fatalf("ReadBefore = %q, %v", b, ok)
	}

	// Nothing more arrives: ReadBefore gives up at the deadline.
	start := time.Now()
	if b, ok := in.ReadBefore(time.Now().Add(30 * time.Millisecond)); ok || b != nil {
		t.Errorf("ReadBefore = %q, %v; want a timeout", b, ok)
	}
	if time.Since(start) > time.Second {
		t.Error("ReadBefore did not respect the deadline")
	}

	// Unread input comes back first, then the stream continues.
	in.Unread([]byte("ab"))
	go func() {
		w.Write([]byte("cd"))
		w.Close()
	}()
	got, err := io.ReadAll(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "abcd" {
		t.Errorf("ReadAll = %q, want %q", got, "abcd")
	}
}

func TestInputPendingBeforeDeadline(t *testing.T) {
	in := NewInput(eofReader{})
	in.Unread([]byte("x"))
	// Pending input is returned even if the deadline already passed.
	if b, ok := in.ReadBefore(time.Now().Add(-time.Second)); !ok || string(b) != "x" {
		t.Errorf("ReadBefore = %q, %v", b, ok)
	}
}

type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }
