package sshlogin

import (
	"context"

	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/terminal"
)

// Opener connects the login to the terminals and to the login log.
func (l *Login) Opener(log *audit.Log) terminal.Opener {
	return func(ctx context.Context, request terminal.OpenRequest) (terminal.Shell, error) {
		client, err := l.Open(ctx, request.Input, request.Output, loggedAttempts{log: log, client: request.Client})
		if err != nil {
			return nil, err
		}
		size := request.Size()
		shell, err := StartShell(client, size.Columns, size.Rows)
		if err != nil {
			return nil, err
		}
		return shell, nil
	}
}

type loggedAttempts struct {
	log    *audit.Log
	client string
}

func (a loggedAttempts) ShellLoginSucceeded(username string) { a.log.ShellLogin(username, a.client) }

func (a loggedAttempts) ShellLoginFailed(reason string) {
	a.log.Failure(audit.ShellLogin, a.client, reason)
}
