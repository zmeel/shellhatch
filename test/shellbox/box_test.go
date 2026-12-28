//go:build containers

// Package shellbox tests the real shell box image, through the same login code
// that ShellHatch uses. Build the image first, with 'make images'.
package shellbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/internal/sshlogin"
)

const (
	address  = "10.213.77.2"
	username = "tester"
	password = "a long enough password"
)

// environment fills in compose.yml with values that do not clash with a real
// installation on the same machine.
var environment = []string{
	"COMPOSE_PROJECT_NAME=shellhatch-test",
	"SHELLHATCH_IMAGE=shellhatch:test", "SHELLBOX_IMAGE=shellhatch-shellbox:test",
	"SHELLBOX_ADDRESS=" + address, "SHELLBOX_SUBNET=10.213.77.0/28",
}

// box is the shell box from compose.yml.
type box struct {
	hostKey ssh.PublicKey
}

var shared box

func TestMain(m *testing.M) {
	code := 1
	if err := shared.create(); err != nil {
		fmt.Fprintln(os.Stderr, "start the shell box:", err)
	} else {
		code = m.Run()
	}
	if err := shared.remove(); err != nil {
		fmt.Fprintln(os.Stderr, "clean up:", err)
		code = 1
	}
	os.Exit(code)
}

// run executes a Docker command next to compose.yml.
func run(command *exec.Cmd, input string) (string, error) {
	command.Dir = "../.."
	command.Env = append(os.Environ(), environment...)
	command.Stdin = strings.NewReader(input)
	var output, problems bytes.Buffer
	command.Stdout, command.Stderr = &output, &problems
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("%v: %w: %s", command.Args, err, problems.String())
	}
	return strings.TrimSpace(output.String()), nil
}

func (b *box) create() error {
	if err := b.setUp(username, password); err != nil {
		return err
	}
	return b.restart()
}

func (b *box) setUp(name, secret string) error {
	command := exec.CommandContext(context.Background(), "docker", "compose", "run", "--rm", "-T", "setup-login")
	line, err := run(command, name+"\n"+secret+"\n"+secret+"\n")
	if err != nil {
		return err
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimPrefix(line, "SHELLHATCH_SSH_HOST_KEY=")))
	if err != nil {
		return fmt.Errorf("setup-login printed %q: %w", line, err)
	}
	b.hostKey = key
	return nil
}

// restart makes a new container, as an update does.
func (b *box) restart() error {
	command := exec.CommandContext(context.Background(),
		"docker", "compose", "up", "--detach", "--force-recreate", "--no-deps", "shellbox")
	if _, err := run(command, ""); err != nil {
		return err
	}
	return b.waitUntilReady()
}

func (b *box) waitUntilReady() error {
	for range 50 {
		logs, err := b.logs(context.Background())
		if err != nil {
			return err
		}
		if strings.Contains(logs, "Server listening on "+address) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the shell box did not start listening")
}

func (b *box) logs(ctx context.Context) (string, error) {
	return run(exec.CommandContext(ctx, "docker", "compose", "logs", "shellbox"), "")
}

func (b *box) remove() error {
	command := exec.CommandContext(context.Background(), "docker", "compose",
		"--profile", "setup", "down", "--volumes", "--timeout", "2")
	_, err := run(command, "")
	return err
}

func (b *box) login() *sshlogin.Login {
	return sshlogin.New(sshlogin.Target{Address: address + ":2222", HostKey: b.hostKey})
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

func (b *box) open(t *testing.T, login *sshlogin.Login, secret string) (*ssh.Client, string, error) {
	t.Helper()
	display := &screen{typed: make(chan []byte, 10), answers: map[string]string{
		"Username: ": username, "Password: ": secret,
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

func (b *box) shell(t *testing.T) *shell {
	t.Helper()
	client, _, err := b.open(t, b.login(), password)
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
