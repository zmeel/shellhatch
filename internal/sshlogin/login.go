// Package sshlogin is the third login step: it asks for the username and
// password of the shell box in the terminal, and opens a shell there.
package sshlogin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/internal/ratelimit"
)

const (
	triesPerTerminal = 3
	timePerTry       = 2 * time.Minute

	failureBurst    = 5
	failureInterval = 2 * time.Minute
	// There is one user, so all failures count together.
	failureKey = "shell box"
)

var (
	// ErrTooManyTries means that this terminal used all its tries.
	ErrTooManyTries = errors.New("too many wrong passwords in this terminal")
	// ErrTooSlow means that nobody finished the login in time.
	ErrTooSlow = errors.New("the login took too long")
)

// Login opens shells. All terminals share one, and so one budget of failures.
type Login struct {
	target Target
	budget *ratelimit.Limiter
}

// New creates the login for the shell box.
func New(target Target) *Login {
	return &Login{target: target, budget: ratelimit.New(failureBurst, failureInterval)}
}

// Reporter is told about each attempt, for the login log. The username is only
// given after a success, because people type passwords into the wrong field.
type Reporter interface {
	ShellLoginSucceeded(username string)
	ShellLoginFailed(reason string)
}

// Open asks for the login in the terminal and returns the shell.
func (l *Login) Open(
	ctx context.Context, input <-chan []byte, output io.Writer, reporter Reporter,
) (*ssh.Client, error) {
	prompt := prompter{input: input, output: output}
	if err := l.target.verify(ctx); err != nil {
		reporter.ShellLoginFailed(err.Error())
		return nil, err
	}
	if err := prompt.say("\x1b[90mShell box verified.\x1b[0m\r\n\r\n"); err != nil {
		return nil, err
	}
	for range triesPerTerminal {
		client, err := l.try(ctx, prompt, reporter)
		if !errors.Is(err, errWrongPassword) {
			return client, err
		}
	}
	return nil, ErrTooManyTries
}

func (l *Login) try(ctx context.Context, prompt prompter, reporter Reporter) (*ssh.Client, error) {
	if err := l.waitForBudget(ctx, prompt); err != nil {
		return nil, err
	}
	timed, cancel := context.WithTimeoutCause(ctx, timePerTry, ErrTooSlow)
	defer cancel()
	username, client, err := l.askAndLogIn(timed, prompt)
	if err == nil {
		l.budget.GiveBack(failureKey)
		reporter.ShellLoginSucceeded(username)
		return client, nil
	}
	if !errors.Is(err, errWrongPassword) {
		l.budget.GiveBack(failureKey)
		reporter.ShellLoginFailed(err.Error())
		return nil, err
	}
	reporter.ShellLoginFailed(err.Error())
	return nil, errors.Join(err, prompt.say("\r\nThe username or password is wrong.\r\n\r\n"))
}

func (l *Login) askAndLogIn(ctx context.Context, prompt prompter) (string, *ssh.Client, error) {
	username, err := prompt.ask(ctx, "Username: ", true)
	if err != nil {
		return "", nil, err
	}
	password, err := prompt.ask(ctx, "Password: ", false)
	if err != nil {
		return "", nil, err
	}
	// The SSH library needs a string, which cannot be wiped. Nothing refers to
	// it after this function, so the garbage collector removes it.
	client, err := l.target.logIn(ctx, string(username), string(password))
	clear(password)
	return string(username), client, err
}

// waitForBudget counts down when there were too many failures. It then goes on
// by itself, so nobody can be locked out for good.
func (l *Login) waitForBudget(ctx context.Context, prompt prompter) error {
	wait, allowed := l.budget.Take(failureKey)
	if allowed {
		return nil
	}
	for !allowed {
		if err := showCountdown(ctx, prompt, wait); err != nil {
			return err
		}
		wait, allowed = l.budget.Take(failureKey)
	}
	return prompt.say("\r\x1b[K")
}

func showCountdown(ctx context.Context, prompt prompter, wait time.Duration) error {
	text := fmt.Sprintf("\r\x1b[KToo many wrong passwords. Next try in %s.", wait.Round(time.Second))
	if err := prompt.say(text); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-time.After(min(wait, time.Second)):
		return nil
	}
}
