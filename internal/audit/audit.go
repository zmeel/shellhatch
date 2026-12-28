// Package audit writes the login log. Its functions accept only fixed fields,
// so that a password or token cannot end up in the log by accident.
package audit

import (
	"context"
	"io"
	"log/slog"
)

// Event is something worth knowing afterwards.
type Event string

// The events that are logged.
const (
	AccessDenied       Event = "access_denied"
	PasskeyLogin       Event = "passkey_login"
	PasskeyConfirmed   Event = "passkey_confirmed"
	PasskeyCreated     Event = "passkey_created"
	PasskeyReplaced    Event = "passkey_replaced"
	SetupCodeIssued    Event = "setup_code_issued"
	SetupCodeRedeemed  Event = "setup_code_redeemed"
	ShellLogin         Event = "shell_login"
	TerminalAttached   Event = "terminal_attached"
	Logout             Event = "logout"
	TooManyAttempts    Event = "too_many_attempts"
	CrossOriginRefused Event = "cross_origin_refused"
)

// Log writes one JSON object per line. JSON escapes line breaks, so nobody can
// forge a second entry.
type Log struct {
	logger *slog.Logger
}

// New creates a log that writes to output.
func New(output io.Writer) *Log {
	return &Log{logger: slog.New(slog.NewJSONHandler(output, nil))}
}

// Success records that something was allowed.
func (l *Log) Success(event Event, client string) {
	l.logger.LogAttrs(context.Background(), slog.LevelInfo, string(event),
		slog.String("result", "success"), slog.String("client", client))
}

// ShellLogin records a successful login with the user name. Failed logins use
// Failure, because people sometimes type their password as the user name.
func (l *Log) ShellLogin(username, client string) {
	l.logger.LogAttrs(context.Background(), slog.LevelInfo, string(ShellLogin),
		slog.String("result", "success"), slog.String("client", client), slog.String("user", username))
}

// Failure records that something was refused. The reason must be a fixed text or
// an error from verification, never something the user typed.
func (l *Log) Failure(event Event, client, reason string) {
	l.logger.LogAttrs(context.Background(), slog.LevelWarn, string(event),
		slog.String("result", "failure"), slog.String("client", client), slog.String("reason", reason))
}

// Problem records a fault in the server itself.
func (l *Log) Problem(message string, cause error) {
	l.logger.LogAttrs(context.Background(), slog.LevelError, message, slog.String("cause", cause.Error()))
}
