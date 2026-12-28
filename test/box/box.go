//go:build containers

// Package box starts the real shell box for tests, through compose.yml. Build
// the image first, with 'make images'.
package box

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/internal/sshlogin"
)

// The login and the address of the box.
const (
	Address  = "10.213.77.2"
	Username = "tester"
	Password = "a long enough password"
)

// environment fills in compose.yml with values that do not clash with a real
// installation on the same machine.
var environment = []string{
	"COMPOSE_PROJECT_NAME=shellhatch-test",
	"SHELLHATCH_IMAGE=shellhatch:test", "SHELLBOX_IMAGE=shellhatch-shellbox:test",
	"SHELLBOX_ADDRESS=" + Address, "SHELLBOX_SUBNET=10.213.77.0/28",
}

// Box is the shell box from compose.yml.
type Box struct {
	HostKey ssh.PublicKey
}

// Run executes a Docker command next to compose.yml.
func Run(command *exec.Cmd, input string) (string, error) {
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

// Create sets a login and starts the box.
func (b *Box) Create() error {
	if err := b.SetUp(Username, Password); err != nil {
		return err
	}
	return b.Restart()
}

// SetUp runs setup-login.
func (b *Box) SetUp(name, secret string) error {
	command := exec.CommandContext(context.Background(), "docker", "compose", "run", "--rm", "-T", "setup-login")
	line, err := Run(command, name+"\n"+secret+"\n"+secret+"\n")
	if err != nil {
		return err
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimPrefix(line, "SHELLHATCH_SSH_HOST_KEY=")))
	if err != nil {
		return fmt.Errorf("setup-login printed %q: %w", line, err)
	}
	b.HostKey = key
	return nil
}

// Restart makes a new container, as an update does.
func (b *Box) Restart() error {
	command := exec.CommandContext(context.Background(),
		"docker", "compose", "up", "--detach", "--force-recreate", "--no-deps", "shellbox")
	if _, err := Run(command, ""); err != nil {
		return err
	}
	return b.waitUntilReady()
}

func (b *Box) waitUntilReady() error {
	for range 50 {
		logs, err := b.Logs(context.Background())
		if err != nil {
			return err
		}
		if strings.Contains(logs, "Server listening on "+Address) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the shell box did not start listening")
}

// Logs returns what the box has logged.
func (b *Box) Logs(ctx context.Context) (string, error) {
	return Run(exec.CommandContext(ctx, "docker", "compose", "logs", "shellbox"), "")
}

// Remove leaves nothing behind.
func (b *Box) Remove() error {
	command := exec.CommandContext(context.Background(), "docker", "compose",
		"--profile", "setup", "down", "--volumes", "--timeout", "2")
	_, err := Run(command, "")
	return err
}

// Login returns the login code of ShellHatch, with a fresh budget.
func (b *Box) Login() *sshlogin.Login {
	return sshlogin.New(sshlogin.Target{Address: Address + ":2222", HostKey: b.HostKey})
}
