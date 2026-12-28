//go:build containers

package shellbox

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/internal/sshlogin"
	"github.com/zmeel/shellhatch/test/box"
)

// V-13: another machine at the same address never sees the password.
func TestOtherHostKey(t *testing.T) {
	t.Parallel()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	login := sshlogin.New(sshlogin.Target{Address: box.Address + ":2222", HostKey: key})
	if _, shown, err := open(t, login, box.Password); !errors.Is(err, sshlogin.ErrHostKey) || shown != "" {
		t.Errorf("screen %q, error %v", shown, err)
	}
}

// V-22: sshd does not start blocking ShellHatch after many wrong passwords.
func TestRightPasswordWorksAfterWrongOnes(t *testing.T) {
	t.Parallel()
	for range 4 {
		_, _, err := open(t, shared.Login(), "wrong password")
		if !errors.Is(err, sshlogin.ErrTooManyTries) {
			t.Fatal(err)
		}
	}
	openShell(t)
}

// V-20 and V-19: the password appears neither on the screen nor in the log.
func TestPasswordStaysSecret(t *testing.T) {
	t.Parallel()
	client, shown, err := open(t, shared.Login(), box.Password)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	logs, err := shared.Logs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(shown+logs, box.Password) {
		t.Error("the password is visible")
	}
}

func connect(t *testing.T) *ssh.Client {
	t.Helper()
	client, _, err := open(t, shared.Login(), box.Password)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})
	return client
}

// V-25: the SSH connection gives a shell, not a way into the network.
func TestForwardingIsRefused(t *testing.T) {
	t.Parallel()
	client := connect(t)
	if _, err := client.Dial("tcp", box.Address+":2222"); err == nil {
		t.Error("forwarding to an box.Address was allowed")
	}
	if _, err := client.Dial("unix", "/tmp/socket"); err == nil {
		t.Error("forwarding to a socket was allowed")
	}
	if _, err := client.Listen("tcp", "127.0.0.1:0"); err == nil {
		t.Error("remote forwarding was allowed")
	}
}

// V-25: sshd does not answer on the network that leads outside.
func TestSSHListensInsideOnly(t *testing.T) {
	t.Parallel()
	command := exec.CommandContext(t.Context(), "docker", "inspect", "shellhatch-test-shellbox-1", "--format",
		`{{(index .NetworkSettings.Networks "shellhatch-test_outside").IPAddress}}`)
	outside, err := box.Run(command, "")
	if err != nil || outside == "" {
		t.Fatalf("address %q, error %v", outside, err)
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	connection, err := dialer.DialContext(t.Context(), "tcp", net.JoinHostPort(outside, "2222"))
	if err == nil {
		t.Error("sshd answers on the outside network", connection.Close())
	}
}

// V-26: a box without a login or without a fixed address does not start.
func TestIncompleteBoxDoesNotStart(t *testing.T) {
	t.Parallel()
	_, err := box.Run(exec.CommandContext(t.Context(), "docker", "run", "--rm",
		"--env", "SHELLBOX_LISTEN_ADDRESS=127.0.0.1", "shellhatch-shellbox:test"), "")
	if err == nil || !strings.Contains(err.Error(), "no login yet") {
		t.Errorf("without a login: %v", err)
	}
	_, err = box.Run(exec.CommandContext(t.Context(), "docker", "run", "--rm",
		"--volume", "shellhatch-test_login:/login:ro", "shellhatch-shellbox:test"), "")
	if err == nil || !strings.Contains(err.Error(), "SHELLBOX_LISTEN_ADDRESS is not set") {
		t.Errorf("without an box.Address: %v", err)
	}
}

var refusedLogins = map[string]struct{ name, secret string }{
	"short password": {"me", "short"},
	"root":           {"root", box.Password},
	"empty name":     {"", box.Password},
	"injected line":  {"me:x:0:0", box.Password},
	"capitals":       {"Me", box.Password},
}

// V-26: setup-login refuses weak or dangerous input and changes nothing.
func TestSetupLoginRefusesBadInput(t *testing.T) {
	t.Parallel()
	for name, login := range refusedLogins {
		attempt := shared
		if err := attempt.SetUp(login.name, login.secret); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	openShell(t)
}
