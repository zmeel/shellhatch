package terminal

import (
	"bytes"
	"context"
	"errors"
	"sync"
)

const (
	// scrollbackBytes is what a page gets back after a refresh.
	scrollbackBytes = 256 << 10
	// maxUnsentBytes is how far a slow connection may fall behind before the
	// shell has to wait. It is less than the scrollback, so nothing is skipped.
	maxUnsentBytes = 128 << 10
	// maxChunkBytes keeps single WebSocket messages small.
	maxChunkBytes = 32 << 10
)

var (
	// ErrEnded means that there will be no more output.
	ErrEnded = errors.New("the terminal has ended")
	// ErrTakenOver means that the terminal was opened somewhere else.
	ErrTakenOver = errors.New("the terminal was opened somewhere else")
)

// output remembers the latest output and hands it to at most one viewer.
// Positions count all bytes since the start of the terminal.
type output struct {
	mutex   sync.Mutex
	kept    []byte
	end     int64
	closed  bool
	viewer  *viewer
	changed chan struct{}
}

// viewer is the connection that currently shows the terminal.
type viewer struct {
	position int64
}

func newOutput() *output {
	return &output{changed: make(chan struct{})}
}

// notify wakes everyone who waits. The caller holds the mutex.
func (o *output) notify() {
	close(o.changed)
	o.changed = make(chan struct{})
}

// Write adds output. It waits while a viewer is too far behind, which slows the
// program in the shell down instead of filling the memory.
func (o *output) Write(data []byte) (int, error) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	for !o.closed && o.viewer != nil && o.end-o.viewer.position > maxUnsentBytes {
		o.waitForChange()
	}
	if o.closed {
		return 0, ErrEnded
	}
	o.kept = append(o.kept, data...)
	if surplus := len(o.kept) - scrollbackBytes; surplus > 0 {
		o.kept = append(o.kept[:0], o.kept[surplus:]...)
	}
	o.end += int64(len(data))
	o.notify()
	return len(data), nil
}

// waitForChange releases the mutex while waiting. The caller holds it.
func (o *output) waitForChange() {
	changed := o.changed
	o.mutex.Unlock()
	<-changed
	o.mutex.Lock()
}

// attach makes a new viewer the only one. It returns where live output starts:
// everything before that has been shown before.
func (o *output) attach() (added *viewer, liveFrom int64) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	start := o.end - int64(len(o.kept))
	if start > 0 {
		start += int64(startOfLine(o.kept))
	}
	o.viewer = &viewer{position: start}
	o.notify()
	return o.viewer, o.end
}

// startOfLine avoids starting halfway a character or a colour code.
func startOfLine(text []byte) int {
	return bytes.IndexByte(text, '\n') + 1
}

// detach reports false when another viewer had taken over already.
func (o *output) detach(left *viewer) bool {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if o.viewer != left {
		return false
	}
	o.viewer = nil
	o.notify()
	return true
}

func (o *output) position(watching *viewer) int64 {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	return watching.position
}

// next returns output that the viewer has not seen, up to a limit position. It
// waits for output when there is none.
func (o *output) next(ctx context.Context, watching *viewer, limit int64) ([]byte, error) {
	for {
		data, changed, err := o.unseen(watching, limit)
		if len(data) > 0 || err != nil {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-changed:
		}
	}
}

func (o *output) unseen(watching *viewer, limit int64) ([]byte, <-chan struct{}, error) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if o.viewer != watching {
		return nil, nil, ErrTakenOver
	}
	from := len(o.kept) - int(o.end-watching.position)
	upTo := len(o.kept) - int(o.end-min(o.end, limit))
	if from == len(o.kept) && o.closed {
		return nil, nil, ErrEnded
	}
	return bytes.Clone(o.kept[from:min(upTo, from+maxChunkBytes)]), o.changed, nil
}

// confirm notes that the viewer received this many more bytes.
func (o *output) confirm(watching *viewer, count int) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	watching.position += int64(count)
	o.notify()
}

// close ends the output. The viewer can still read what is left.
func (o *output) close() {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if !o.closed {
		o.closed = true
		o.notify()
	}
}
