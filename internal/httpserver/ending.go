package httpserver

import (
	"errors"

	"github.com/coder/websocket"

	"github.com/zmeel/shellhatch/internal/sshlogin"
	"github.com/zmeel/shellhatch/internal/terminal"
)

// closeStatus is from the range that is free for applications. The page looks
// at the reason text.
const closeStatus = websocket.StatusCode(4000)

// ended says that the terminal itself is over, instead of just this link.
type ended struct{ cause error }

func (e ended) Error() string { return "the terminal ended" }
func (e ended) Unwrap() error { return e.cause }

func endingOf(shown *terminal.Terminal) error {
	return ended{cause: shown.Ended()}
}

// reasons are the texts that the page knows. The first match counts.
var reasons = []struct {
	cause  error
	reason string
}{
	{errSignedOut, "signed-out"},
	{errAccessExpired, "access-expired"},
	{errLeaseExpired, "access-expired"},
	{terminal.ErrTakenOver, "taken-over"},
	{terminal.ErrTooMany, "too-many"},
	{errUnknown, "unknown"},
	{errPasskeyMissing, "passkey-needed"},
	{sshlogin.ErrHostKey, "host-key"},
	{sshlogin.ErrUnreachable, "unreachable"},
	{sshlogin.ErrTooManyTries, "too-many-tries"},
	{sshlogin.ErrTooSlow, "too-slow"},
	{terminal.ErrClosed, "closed"},
	{errBadMessage, "bad-message"},
}

func reasonFor(cause error) string {
	for _, known := range reasons {
		if errors.Is(cause, known.cause) {
			return known.reason
		}
	}
	var over ended
	if errors.As(cause, &over) && over.cause == nil {
		return "exited"
	}
	return "lost"
}

// finish tells the page why the link ends. When the browser is already gone,
// closing fails, and there is nobody left to tell.
func (l *link) finish(cause error) {
	select {
	case <-l.caller.session.Done():
		// Signing out also closes the terminals. This is the reason that counts.
		cause = errSignedOut
	default:
	}
	if err := l.socket.Close(closeStatus, reasonFor(cause)); err != nil {
		return
	}
}
