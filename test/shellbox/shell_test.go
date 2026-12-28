//go:build containers

package shellbox

import (
	"strings"
	"testing"
	"time"

	"github.com/zmeel/shellhatch/test/box"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

func expectOutput(t *testing.T, terminal *shell, command, want string) {
	t.Helper()
	if output, _ := terminal.execute(t, command); output != want {
		t.Errorf("%s: output %q, want %q", command, output, want)
	}
}

func expectFailure(t *testing.T, terminal *shell, command string) {
	t.Helper()
	if output, exitCode := terminal.execute(t, command); exitCode == "0" {
		t.Errorf("%s succeeded: %q", command, output)
	}
}

// V-28: a normal, complete terminal for the right user.
func TestShellBasics(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	expectOutput(t, terminal, "whoami", box.Username)
	expectOutput(t, terminal, "echo $SHELL $TERM $LANG", "/bin/bash xterm-256color C.UTF-8")
	expectOutput(t, terminal, "stty size", "30 100")
	if err := terminal.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	expectOutput(t, terminal, "stty size", "40 120")
	expectOutput(t, terminal, "printf é | wc -m", "1")
	tools := "ssh scp sftp rsync tmux vi nano less git curl jq dig ping top ps"
	expectOutput(t, terminal, "for tool in "+tools+"; do command -v $tool >/dev/null || echo $tool; done", "")
}

// V-28: Ctrl+C stops a program, Ctrl+Z pauses it.
func TestJobControl(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	terminal.send(t, "sleep 60\r")
	time.Sleep(200 * time.Millisecond)
	terminal.send(t, "\x03")
	terminal.expect(t, "^C")
	expectOutput(t, terminal, "echo still here", "still here")
	terminal.send(t, "sleep 60\r")
	time.Sleep(200 * time.Millisecond)
	terminal.send(t, "\x1a")
	terminal.expect(t, "Stopped")
	expectOutput(t, terminal, "jobs %1 | grep -c Stopped", "1")
	terminal.execute(t, "kill -9 %1")
}

func TestTabCompletion(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	terminal.send(t, "whoa\t")
	terminal.expect(t, "whoami")
	terminal.send(t, "\r")
	terminal.expect(t, box.Username+"\r\n")
	terminal.send(t, "git sta\t\t")
	terminal.expect(t, "status")
}

// V-18: pasted lines wait for Enter, and then run in order.
func TestMultiLinePaste(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	terminal.send(t, "\r")
	terminal.expect(t, "\x1b[?2004h")
	terminal.send(t, pasteStart+"echo one$((1))\necho two$((2))"+pasteEnd)
	terminal.expect(t, "two$((2))")
	time.Sleep(300 * time.Millisecond)
	select {
	case early := <-terminal.output:
		if strings.Contains(early, "one1") {
			t.Errorf("pasted text ran before Enter: %q", early)
		}
	default:
	}
	terminal.send(t, "\r")
	terminal.expect(t, "one1")
	terminal.expect(t, "two2")
}

func TestTmux(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	terminal.send(t, "tmux new -s test\r")
	terminal.expect(t, "[test]")
	terminal.send(t, "exit\r")
	terminal.expect(t, "[exited]")
}

// V-26: the shell can change nothing that guards its own login.
func TestLoginDataIsProtected(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	for _, path := range []string{
		"/login/shadow", "/login/passwd", "/login/host_key", "/etc/shellbox/sshd_config", "/usr/local/bin/start-shell-box",
	} {
		expectFailure(t, terminal, "echo x >> "+path)
		expectFailure(t, terminal, "rm -f "+path)
	}
	expectFailure(t, terminal, "touch /login/new")
	expectFailure(t, terminal, "command -v sudo")
	expectFailure(t, terminal, "su -c true </dev/null")
	expectOutput(t, terminal, "touch ~/mine /tmp/mine && echo writable", "writable")
}

// V-14: the processes have no rights beyond those of a normal user.
func TestNoPrivileges(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	expectOutput(t, terminal, "id -u", "28722")
	expectOutput(t, terminal, "grep -E '^Cap(Prm|Eff|Bnd|Amb)' /proc/self/status | tr -d '0\\t\\r\\n' | tr -s ':'", "CapPrm:CapEff:CapBnd:CapAmb:")
	expectOutput(t, terminal, "grep NoNewPrivs /proc/self/status | tr -dc 0-9", "1")
	expectOutput(t, terminal, "ls /var/run/docker.sock 2>/dev/null", "")
}

// V-27: nothing in a new shell box opens another server.
func TestNoKeysIncluded(t *testing.T) {
	t.Parallel()
	terminal := openShell(t)
	expectOutput(t, terminal, "grep -rl 'PRIVATE KEY' ~ /etc/ssh /etc/shellbox 2>/dev/null", "")
}
