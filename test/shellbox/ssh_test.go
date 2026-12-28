//go:build containers

package shellbox

import (
	"strings"
	"testing"
	"time"
)

// The tests below are not parallel, because one of them restarts the box. Go
// runs them before all the parallel ones.

// V-27: ssh asks about a new server, hides the password, and lands there. The
// shell box itself plays the part of the other server.
func TestSSHToAnotherServer(t *testing.T) {
	terminal := shared.shell(t)
	terminal.send(t, "ssh -p 2222 "+address+"\r")
	terminal.expect(t, "The authenticity of host")
	terminal.expect(t, "(yes/no/[fingerprint])?")
	terminal.send(t, "yes\r")
	terminal.expect(t, "password:")
	terminal.send(t, password+"\r")
	if shown := terminal.expect(t, "$ "); strings.Contains(shown, password) {
		t.Errorf("the password is visible: %q", shown)
	}
	expectOutput(t, terminal, "echo ${SSH_CONNECTION%% *}", address)
	expectFailure(t, terminal, "ssh-keygen -F unknown-server")
}

// V-27: a server with a changed key is refused, also by a new container.
func TestChangedKeyIsRefused(t *testing.T) {
	terminal := shared.shell(t)
	known := "[" + address + "]:2222 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	terminal.execute(t, "mkdir -p ~/.ssh; echo '"+known+"' > ~/.ssh/known_hosts")
	if err := shared.restart(); err != nil {
		t.Fatal(err)
	}
	restarted := shared.shell(t)
	output, exitCode := restarted.execute(t, "ssh -p 2222 "+address)
	if exitCode != "255" || !strings.Contains(output, "REMOTE HOST IDENTIFICATION HAS CHANGED") {
		t.Errorf("exit code %s, output %q", exitCode, output)
	}
}

// V-09: closing the connection ends the programs of that terminal.
func TestClosingEndsPrograms(t *testing.T) {
	terminal := shared.shell(t)
	terminal.send(t, "sleep 4321\r")
	time.Sleep(300 * time.Millisecond)
	if err := terminal.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	expectFailure(t, shared.shell(t), "pgrep -f 'sleep 432[1]'")
}
