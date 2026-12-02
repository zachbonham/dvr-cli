package rec

import (
	"io"
	"sync"
	"time"
)

// Input reads a stream, usually the terminal's stdin, in the background.
// It lets dvr read the terminal's replies to queries with a deadline, then
// hand the same stream, including anything read but not consumed, to the
// recorded program.
//
// One goroutine owns the underlying reader for the life of the process, so
// no reply or key press is lost between the query and the recording.
type Input struct {
	chunks chan []byte

	mu      sync.Mutex
	pending []byte
	err     error // set once the reader fails; returned after chunks drain
}

// NewInput starts reading r.
func NewInput(r io.Reader) *Input {
	in := &Input{chunks: make(chan []byte, 16)}
	go func() {
		for {
			buf := make([]byte, 4096)
			n, err := r.Read(buf)
			if n > 0 {
				in.chunks <- buf[:n]
			}
			if err != nil {
				in.mu.Lock()
				in.err = err
				in.mu.Unlock()
				close(in.chunks)
				return
			}
		}
	}()
	return in
}

// ReadBefore returns the next input that arrives before deadline. ok is
// false once the deadline passes or the stream ends.
func (in *Input) ReadBefore(deadline time.Time) (b []byte, ok bool) {
	if p := in.takePending(); p != nil {
		return p, true
	}
	wait := time.Until(deadline)
	if wait <= 0 {
		return nil, false
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case b, open := <-in.chunks:
		return b, open
	case <-timer.C:
		return nil, false
	}
}

// Unread puts b back in front of the stream.
func (in *Input) Unread(b []byte) {
	if len(b) == 0 {
		return
	}
	in.mu.Lock()
	in.pending = append(append([]byte(nil), b...), in.pending...)
	in.mu.Unlock()
}

// Read implements io.Reader, blocking until input arrives.
func (in *Input) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		in.mu.Lock()
		if len(in.pending) > 0 {
			n := copy(p, in.pending)
			in.pending = in.pending[n:]
			in.mu.Unlock()
			return n, nil
		}
		in.mu.Unlock()

		b, open := <-in.chunks
		if !open {
			in.mu.Lock()
			err := in.err
			in.mu.Unlock()
			return 0, err
		}
		in.Unread(b)
	}
}

func (in *Input) takePending() []byte {
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.pending) == 0 {
		return nil
	}
	p := in.pending
	in.pending = nil
	return p
}
