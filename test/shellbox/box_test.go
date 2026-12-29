//go:build containers

// Package shellbox tests the real shell box image, through the same login code
// that ShellHatch uses.
package shellbox

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/internal/sshlogin"
	"github.com/zmeel/shellhatch/test/box"
)

var shared box.Box

func TestMain(m *testing.M) {
	code := 1
	if err := shared.Create(); err != nil {
		fmt.Fprintln(os.Stderr, "start the shell box:", err)
	} else {
		code = m.Run()
	}
	if err := shared.Remove(); err != nil {
		fmt.Fprintln(os.Stderr, "clean up:", err)
		code = 1
	}
	os.Exit(code)
}

// screen collects output, and answers the login questions.
type screen struct {
	shown   strings.Builder
	typed   chan []byte
	answers map[string]string
}

func (s *screen) Write(output []byte) (int, error) {
	if answer := s.answers[string(output)]; answer != "" {
		s.typed <- []byte(answer + "\r")
	}
	return s.shown.Write(output)
}

func (s *screen) ShellLoginSucceeded(string) {}
func (s *screen) ShellLoginFailed(string)    {}

func open(t *testing.T, login *sshlogin.Login, secret string) (*ssh.Client, string, error) {
	t.Helper()
	display := &screen{typed: make(chan []byte, 10), answers: map[string]string{
		"Username: ": box.Username, "Password: ": secret,
	}}
	client, err := login.Open(t.Context(), display.typed, display, display)
	return client, display.shown.String(), err
}

// shell is a logged-in terminal, read by a goroutine.
type shell struct {
	*sshlogin.Shell
	output chan string
	seen   string
}

func openShell(t *testing.T) *shell {
	t.Helper()
	client, _, err := open(t, shared.Login(), box.Password)
	if err != nil {
		t.Fatal(err)
	}
	started, err := sshlogin.StartShell(client, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	opened := &shell{Shell: started, output: make(chan string, 1000)}
	go opened.read()
	t.Cleanup(func() {
		if err := opened.Close(); err != nil && !errors.Is(err, io.EOF) {
			t.Error(err)
		}
	})
	opened.expect(t, "$ ")
	return opened
}

func (s *shell) read() {
	defer close(s.output)
	buffer := make([]byte, 4096)
	for {
		count, err := s.Read(buffer)
		s.output <- string(buffer[:count])
		if err != nil {
			return
		}
	}
}

func (s *shell) send(t *testing.T, keys string) {
	t.Helper()
	if _, err := s.Write([]byte(keys)); err != nil {
		t.Fatal(err)
	}
}

// expect waits for text, and returns everything up to and including it.
func (s *shell) expect(t *testing.T, text string) string {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		if before, after, found := strings.Cut(s.seen, text); found {
			s.seen = after
			return before + text
		}
		select {
		case more := <-s.output:
			s.seen += more
		case <-deadline:
			t.Fatalf("no %q in %q", text, s.seen)
		}
	}
}

// execute runs a command and returns its output and exit code. The markers are
// split in the typed text, so that the echo of the command does not match.
func (s *shell) execute(t *testing.T, command string) (output, exitCode string) {
	t.Helper()
	s.send(t, "echo BEG''IN; "+command+"; echo EN''D=$?.\r")
	s.expect(t, "BEGIN\r\n")
	output = strings.TrimSuffix(s.expect(t, "END="), "END=")
	exitCode = strings.TrimSuffix(s.expect(t, "."), ".")
	return strings.TrimSpace(output), exitCode
}
