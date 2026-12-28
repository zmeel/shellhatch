package sshlogin

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/internal/sshlogin/sshtest"
)

// person types answers as soon as the matching question appears.
type person struct {
	input   chan []byte
	answers map[string][]string

	mutex   sync.Mutex
	screen  strings.Builder
	reports []string
}

func newPerson(usernames, passwords []string) *person {
	return &person{
		input:   make(chan []byte, 10),
		answers: map[string][]string{"Username: ": usernames, "Password: ": passwords},
	}
}

func (p *person) Write(output []byte) (int, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.screen.Write(output)
	if waiting := p.answers[string(output)]; len(waiting) > 0 {
		p.input <- []byte(waiting[0])
		p.answers[string(output)] = waiting[1:]
	}
	return len(output), nil
}

func (p *person) ShellLoginSucceeded(username string) { p.reports = append(p.reports, "ok "+username) }
func (p *person) ShellLoginFailed(reason string)      { p.reports = append(p.reports, reason) }

func (p *person) logIn(t *testing.T, login *Login) error {
	t.Helper()
	client, err := login.Open(t.Context(), p.input, p, p)
	if err == nil {
		t.Cleanup(func() {
			if err := ignoreClosed(client.Close()); err != nil {
				t.Error(err)
			}
		})
	}
	return err
}

func loginTo(server *sshtest.Server) *Login {
	return New(Target{Address: server.Address, HostKey: server.HostKey})
}

func expectError(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: error = %v, want %v", what, got, want)
	}
}

// V-19: the password is not shown, and the log gets only the name.
func TestLogin(t *testing.T) {
	me := newPerson([]string{"mx\x7fe\r"}, []string{sshtest.Password + "\rtyped too early"})
	if err := me.logIn(t, loginTo(sshtest.Start(t))); err != nil {
		t.Fatal(err)
	}
	screen := me.screen.String()
	if !strings.Contains(screen, "verified") || strings.Contains(screen, "correct") || strings.Contains(screen, "early") {
		t.Errorf("screen: %q", screen)
	}
	if len(me.reports) != 1 || me.reports[0] != "ok me" {
		t.Errorf("reports: %q", me.reports)
	}
}

// V-13: with another host key, no question appears and no password is sent.
func TestWrongHostKey(t *testing.T) {
	server := sshtest.Start(t)
	login := New(Target{Address: server.Address, HostKey: sshtest.NewKey(t).PublicKey()})
	me := newPerson([]string{"me\r"}, []string{sshtest.Password + "\r"})
	expectError(t, "login", me.logIn(t, login), ErrHostKey)
	if me.screen.Len() != 0 || server.PasswordTries() != 0 {
		t.Errorf("screen %q, %d passwords sent", me.screen.String(), server.PasswordTries())
	}
}

// V-13: the key is checked again on the connection that carries the password.
func TestHostKeyIsCheckedBeforePassword(t *testing.T) {
	server := sshtest.Start(t)
	target := Target{Address: server.Address, HostKey: sshtest.NewKey(t).PublicKey()}
	_, err := target.logIn(t.Context(), sshtest.Username, sshtest.Password)
	expectError(t, "login", err, ErrHostKey)
	if server.PasswordTries() != 0 {
		t.Error("the password was sent to the wrong machine")
	}
}

func TestUnreachableShellBox(t *testing.T) {
	login := New(Target{Address: "127.0.0.1:1", HostKey: sshtest.NewKey(t).PublicKey()})
	expectError(t, "login", newPerson(nil, nil).logIn(t, login), ErrUnreachable)
}

// V-20: a wrong attempt never puts the username in the log, as it may be a password.
func TestWrongPassword(t *testing.T) {
	server := sshtest.Start(t)
	me := newPerson([]string{"hunter2\r", "me\r", "me\r"}, []string{"a\r", "b\r", "c\r", "d\r"})
	expectError(t, "login", me.logIn(t, loginTo(server)), ErrTooManyTries)
	if server.PasswordTries() != triesPerTerminal {
		t.Errorf("%d tries", server.PasswordTries())
	}
	for _, report := range me.reports {
		if report != errWrongPassword.Error() {
			t.Errorf("report %q", report)
		}
	}
	if len(me.reports) != triesPerTerminal {
		t.Errorf("%d reports", len(me.reports))
	}
}

// V-22: after a wrong try, the right password still works.
func TestSecondTry(t *testing.T) {
	me := newPerson([]string{"me\r", "me\r"}, []string{"wrong\r", sshtest.Password + "\r"})
	expectError(t, "login", me.logIn(t, loginTo(sshtest.Start(t))), nil)
}

// V-22: the budget makes everyone wait, counts down and goes on by itself.
func TestBudgetRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		login, me := New(Target{}), newPerson(nil, nil)
		prompt := prompter{input: me.input, output: me}
		started := time.Now()
		for range failureBurst {
			expectError(t, "within the budget", login.waitForBudget(t.Context(), prompt), nil)
		}
		if waited := time.Since(started); waited != 0 {
			t.Errorf("waited %v within the budget", waited)
		}
		expectError(t, "over the budget", login.waitForBudget(t.Context(), prompt), nil)
		if waited := time.Since(started); waited != failureInterval {
			t.Errorf("waited %v", waited)
		}
		if !strings.Contains(me.screen.String(), "Next try in 1m59s.") {
			t.Errorf("screen: %q", me.screen.String())
		}
	})
}

// V-21: an unanswered question does not wait forever.
func TestLoginTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		me := newPerson(nil, nil)
		_, err := New(Target{}).try(t.Context(), prompter{input: me.input, output: me}, me)
		expectError(t, "login", err, ErrTooSlow)
	})
}

func TestShell(t *testing.T) {
	server := sshtest.Start(t)
	client, err := Target{Address: server.Address, HostKey: server.HostKey}.
		logIn(context.Background(), sshtest.Username, sshtest.Password)
	if err != nil {
		t.Fatal(err)
	}
	checkShell(t, client)
}

func checkShell(t *testing.T, client *ssh.Client) {
	t.Helper()
	shell, err := StartShell(client, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := shell.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 100)
	count, err := shell.Read(buffer)
	if err != nil || string(buffer[:count]) != "[size 100x30]" {
		t.Errorf("output %q, error %v", buffer[:count], err)
	}
	if err := errors.Join(shell.Close(), shell.Close()); err != nil {
		t.Error(err)
	}
}
