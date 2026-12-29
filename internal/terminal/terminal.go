// Package terminal keeps shells running while no browser is connected, so that
// they survive a page refresh or a lost connection.
package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"time"

	"github.com/zmeel/shellhatch/internal/secret"
)

// typedAheadChunks is how much typing is kept while the login is busy.
const typedAheadChunks = 16

// ErrClosed means that the user signed out, or stayed away too long.
var ErrClosed = errors.New("the terminal was closed")

// Shell is a running shell.
type Shell interface {
	io.ReadWriteCloser
	Resize(columns, rows int) error
}

// Size is the size of the text area.
type Size struct {
	Columns int
	Rows    int
}

// OpenRequest is what the login needs to talk to the user.
type OpenRequest struct {
	Input  <-chan []byte
	Output io.Writer
	Size   func() Size
	Client string
}

// Opener logs in and starts a shell.
type Opener func(ctx context.Context, request OpenRequest) (Shell, error)

// Terminal is one tab: first the login, then the shell.
type Terminal struct {
	ID      string
	Created time.Time

	subject       string
	detachTimeout time.Duration
	output        *output
	typed         chan []byte
	stop          context.CancelCauseFunc
	keys          reconnectKeys

	// ended may be read once done is closed.
	done  chan struct{}
	ended error

	mutex  sync.Mutex
	size   Size
	shell  Shell
	expiry *time.Timer
}

func newTerminal(subject string, size Size, detachTimeout time.Duration, stop context.CancelCauseFunc) *Terminal {
	created := &Terminal{
		ID: secret.New(), Created: time.Now(), subject: subject, detachTimeout: detachTimeout,
		output: newOutput(), typed: make(chan []byte, typedAheadChunks), stop: stop, size: size,
		done: make(chan struct{}),
	}
	created.expiry = time.AfterFunc(detachTimeout, created.Close)
	return created
}

// run lasts as long as the terminal.
func (t *Terminal) run(ctx context.Context, open Opener, client string) {
	t.ended = t.logInAndCopy(ctx, open, client)
	close(t.done)
	t.stop(ErrClosed)
	t.output.close()
}

func (t *Terminal) logInAndCopy(ctx context.Context, open Opener, client string) error {
	shell, err := open(ctx, OpenRequest{Input: t.typed, Output: t.output, Size: t.currentSize, Client: client})
	if err != nil {
		return err
	}
	closing := make(chan error, 1)
	context.AfterFunc(ctx, func() {
		t.output.close()
		closing <- shell.Close()
	})
	t.useShell(shell)
	_, copyErr := io.Copy(t.output, shell)
	if ctx.Err() != nil {
		copyErr = context.Cause(ctx)
	}
	t.stop(ErrClosed)
	return errors.Join(copyErr, <-closing)
}

func (t *Terminal) useShell(shell Shell) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.shell = shell
}

func (t *Terminal) currentSize() Size {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.size
}

func (t *Terminal) currentShell() Shell {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.shell
}

// Ended waits for the end and returns the cause. That is nil when the user left
// the shell.
func (t *Terminal) Ended() error {
	<-t.done
	return t.ended
}

// LoggedIn reports whether the shell has started.
func (t *Terminal) LoggedIn() bool {
	return t.currentShell() != nil
}

// Close ends the login or the shell.
func (t *Terminal) Close() {
	t.stop(ErrClosed)
}

// Type passes on what the user typed. During the login, whatever the login does
// not read in time is thrown away.
func (t *Terminal) Type(typed []byte) error {
	shell := t.currentShell()
	if shell == nil {
		select {
		case t.typed <- typed:
		default:
			clear(typed)
		}
		return nil
	}
	if _, err := shell.Write(typed); err != nil {
		return fmt.Errorf("send keystrokes: %w", err)
	}
	return nil
}

// Resize changes the size, now or as soon as there is a shell.
func (t *Terminal) Resize(size Size) error {
	t.mutex.Lock()
	t.size = size
	shell := t.shell
	t.mutex.Unlock()
	if shell == nil {
		return nil
	}
	return shell.Resize(size.Columns, size.Rows)
}

// View is one browser that shows the terminal.
type View struct {
	terminal *Terminal
	viewer   *viewer
	liveFrom int64
}

// Attach connects a browser and disconnects the previous one.
func (t *Terminal) Attach() *View {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.expiry.Stop()
	watching, liveFrom := t.output.attach()
	return &View{terminal: t, viewer: watching, liveFrom: liveFrom}
}

// Detach starts the countdown to closing, unless another browser took over.
func (v *View) Detach() {
	v.terminal.mutex.Lock()
	defer v.terminal.mutex.Unlock()
	if v.terminal.output.detach(v.viewer) {
		v.terminal.expiry.Reset(v.terminal.detachTimeout)
	}
}

// Replaying reports whether the next output was already there when attaching.
func (v *View) Replaying() bool {
	return v.terminal.output.position(v.viewer) < v.liveFrom
}

// Next waits for output. A chunk never mixes old and live output.
func (v *View) Next(ctx context.Context) ([]byte, error) {
	limit := int64(math.MaxInt64)
	if v.Replaying() {
		limit = v.liveFrom
	}
	return v.terminal.output.next(ctx, v.viewer, limit)
}

// Confirm notes that the browser received this many bytes.
func (v *View) Confirm(count int) {
	v.terminal.output.confirm(v.viewer, count)
}
