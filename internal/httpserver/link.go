package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/coder/websocket"

	"github.com/zmeel/shellhatch/internal/terminal"
)

const (
	firstMessageTimeout = 10 * time.Second
	sendTimeout         = 10 * time.Second
	leaseCheckInterval  = 15 * time.Second
	maxMessageBytes     = 64 << 10
)

var (
	errSignedOut     = errors.New("the ShellHatch session has ended")
	errAccessExpired = errors.New("the Access token has expired")
	errLeaseExpired  = errors.New("no request came through Cloudflare for too long")
)

// link is one WebSocket between a browser tab and a terminal. Binary messages
// carry terminal data, text messages carry JSON.
type link struct {
	socket *websocket.Conn
	caller *caller
}

func newLink(socket *websocket.Conn, caller *caller) *link {
	socket.SetReadLimit(maxMessageBytes)
	return &link{socket: socket, caller: caller}
}

// watchSession ends the link as soon as one of the earlier login steps is no
// longer valid.
func (l *link) watchSession(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := context.WithCancelCause(parent)
	go func() {
		stop(l.waitForExpiry(ctx))
	}()
	return ctx, func() { stop(context.Canceled) }
}

func (l *link) waitForExpiry(ctx context.Context) error {
	accessExpiry := time.After(time.Until(l.caller.identity.Expiry))
	leaseCheck := time.NewTicker(leaseCheckInterval)
	defer leaseCheck.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-l.caller.session.Done():
			return errSignedOut
		case <-accessExpiry:
			return errAccessExpired
		case <-leaseCheck.C:
			if l.caller.session.LeaseExpired() {
				return errLeaseExpired
			}
		}
	}
}

func (l *link) readFirst(ctx context.Context) (openMessage, error) {
	timed, cancel := context.WithTimeoutCause(ctx, firstMessageTimeout, errBadMessage)
	defer cancel()
	kind, data, err := l.socket.Read(timed)
	if err != nil {
		return openMessage{}, causeOr(timed, err)
	}
	return parseFirst(kind, data)
}

// causeOr prefers the reason why a context ended over the error that followed.
func causeOr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

type attachedMessage struct {
	Type    string    `json:"type"`
	ID      string    `json:"id"`
	Key     string    `json:"key"`
	Created time.Time `json:"created"`
}

// serve connects both directions until one of them ends, or until the earlier
// login steps are no longer valid.
//
// The two contexts differ on purpose. Cancelling the context of a read breaks
// the connection, and then the page would not hear why it was closed.
func (l *link) serve(connection, valid context.Context, shown *terminal.Terminal) error {
	ctx, stop := context.WithCancelCause(valid)
	defer stop(nil)
	view := shown.Attach()
	defer view.Detach()
	err := l.send(ctx, attachedMessage{"attached", shown.ID, shown.NewKey(), shown.Created})
	if err != nil {
		return err
	}
	go func() { stop(l.receive(connection, ctx, shown)) }()
	return causeOr(ctx, l.sendOutput(ctx, shown, view))
}

func (l *link) send(ctx context.Context, message any) error {
	encoded, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode a message: %w", err)
	}
	return l.write(ctx, websocket.MessageText, encoded)
}

func (l *link) write(ctx context.Context, kind websocket.MessageType, data []byte) error {
	timed, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	if err := l.socket.Write(timed, kind, data); err != nil {
		return fmt.Errorf("send to the browser: %w", err)
	}
	return nil
}

type stateMessage struct {
	Type string `json:"type"`
}

// sendOutput also tells the page when old output ends and when the shell starts.
func (l *link) sendOutput(ctx context.Context, shown *terminal.Terminal, view *terminal.View) error {
	announcements := []announcement{
		{"live", func() bool { return !view.Replaying() }},
		{"shell", shown.LoggedIn},
	}
	for {
		var err error
		if announcements, err = l.announce(ctx, announcements); err != nil {
			return err
		}
		if err := l.sendNext(ctx, view); errors.Is(err, terminal.ErrEnded) {
			return endingOf(shown)
		} else if err != nil {
			return err
		}
	}
}

func (l *link) sendNext(ctx context.Context, view *terminal.View) error {
	data, err := view.Next(ctx)
	if err != nil {
		return err
	}
	if err := l.write(ctx, websocket.MessageBinary, data); err != nil {
		return err
	}
	view.Confirm(len(data))
	return nil
}

// announcement is something the page has to know once.
type announcement struct {
	kind string
	due  func() bool
}

func (l *link) announce(ctx context.Context, waiting []announcement) (later []announcement, err error) {
	for _, next := range waiting {
		if !next.due() {
			later = append(later, next)
			continue
		}
		if err := l.send(ctx, stateMessage{next.kind}); err != nil {
			return nil, err
		}
	}
	return later, nil
}

// receive passes on keystrokes and handles the messages of the page.
func (l *link) receive(connection, valid context.Context, shown *terminal.Terminal) error {
	for {
		kind, data, err := l.socket.Read(connection)
		if err != nil {
			return fmt.Errorf("receive from the browser: %w", err)
		}
		if valid.Err() != nil {
			return context.Cause(valid)
		}
		if kind == websocket.MessageBinary {
			err = shown.Type(data)
		} else {
			err = l.handle(shown, data)
		}
		if err != nil {
			return err
		}
	}
}

type pageMessage struct {
	Type    string `json:"type"`
	Columns int    `json:"columns"`
	Rows    int    `json:"rows"`
}

func (l *link) handle(shown *terminal.Terminal, data []byte) error {
	var message pageMessage
	if err := json.Unmarshal(data, &message); err != nil {
		return fmt.Errorf("%w: %w", errBadMessage, err)
	}
	return l.obey(shown, message)
}

func (l *link) obey(shown *terminal.Terminal, message pageMessage) error {
	switch message.Type {
	case "resize":
		return shown.Resize(validSize(message.Columns, message.Rows))
	case "key-stored":
		shown.ConfirmKey()
	case "active":
		// Keystrokes cannot count as activity, because xterm.js also answers
		// questions of programs by itself.
		l.caller.session.RecordInput()
	case "close":
		shown.Close()
	default:
		return errBadMessage
	}
	return nil
}
