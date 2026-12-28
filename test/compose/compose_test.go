//go:build containers

// Package compose checks both containers as compose.yml really starts them.
package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/zmeel/shellhatch/test/box"
)

const (
	hatchName = "shellhatch-test"
	boxName   = "shellhatch-test-shellbox"
	webPort   = "18081"
)

var settings = map[string]string{
	"SHELLHATCH_PORT": webPort, "SHELLHATCH_ORIGIN": "https://shell.example.com",
	"SHELLHATCH_RP_ID": "shell.example.com", "SHELLHATCH_ACCESS_AUDIENCE": strings.Repeat("a", 64),
	"SHELLHATCH_ACCESS_TEAM_DOMAIN": "https://team.cloudflareaccess.com",
	"SHELLHATCH_ACCESS_EMAIL":       "me@example.com",
}

func TestMain(m *testing.M) {
	code, err := runTests(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

func runTests(m *testing.M) (int, error) {
	shellBox := &box.Box{}
	if err := startBoth(shellBox); err != nil {
		return 1, errors.Join(err, shellBox.Remove())
	}
	return m.Run(), shellBox.Remove()
}

func startBoth(shellBox *box.Box) error {
	for name, value := range settings {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	if err := shellBox.SetUp(box.Username, box.Password); err != nil {
		return err
	}
	hostKey := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(shellBox.HostKey)))
	if err := os.Setenv("SHELLHATCH_SSH_HOST_KEY", hostKey); err != nil {
		return err
	}
	// The other way around hides it when ShellHatch takes the box's address.
	return errors.Join(startShellHatch(), shellBox.Restart())
}

// startShellHatch waits for the health check in the image.
func startShellHatch() error {
	_, err := box.Run(exec.CommandContext(context.Background(), "docker", "compose", "up",
		"--detach", "--no-deps", "--wait", "--wait-timeout", "50", "shellhatch"), "")
	return err
}

// container is the part of 'docker inspect' that matters here.
type container struct {
	Name   string
	Config struct{ User string }
	Mounts []struct {
		Type, Name, Destination string
		RW                      bool
	}
	HostConfig struct {
		ReadonlyRootfs, Privileged    bool
		CapAdd, CapDrop, SecurityOpt  []string
		Memory, PidsLimit             int64
		PidMode, IpcMode, NetworkMode string
		PortBindings                  map[string][]struct {
			HostIP string `json:"HostIp"`
		}
		Devices, DeviceRequests, Binds []any
	}
}

func inspect(t *testing.T, name string) container {
	t.Helper()
	output, err := box.Run(exec.CommandContext(t.Context(), "docker", "inspect", hatchName, boxName), "")
	if err != nil {
		t.Fatal(err)
	}
	var found []container
	if err := json.Unmarshal([]byte(output), &found); err != nil {
		t.Fatal(err)
	}
	for _, running := range found {
		if running.Name == "/"+name {
			return running
		}
	}
	t.Fatalf("%s does not run", name)
	return container{}
}

// V-14: what each container may do is as small as promised.
func TestContainersAreHardened(t *testing.T) {
	t.Parallel()
	for name, user := range map[string]string{hatchName: "65532:65532", boxName: "28722:28722"} {
		running := inspect(t, name)
		host := running.HostConfig
		rights := fmt.Sprint(host.CapDrop, host.CapAdd, host.SecurityOpt, "pid:", host.PidMode, " ipc:", host.IpcMode)
		if running.Config.User != user || rights != "[ALL] [] [no-new-privileges:true]pid: ipc:private" {
			t.Errorf("%s: user %s, %s", name, running.Config.User, rights)
		}
		if !host.ReadonlyRootfs || host.Privileged || len(host.Devices)+len(host.DeviceRequests) != 0 {
			t.Errorf("%s has too many rights: %+v", name, host)
		}
	}
}

// V-14: a runaway program cannot take the server down with it.
func TestContainersHaveLimits(t *testing.T) {
	t.Parallel()
	for _, name := range []string{hatchName, boxName} {
		if host := inspect(t, name).HostConfig; host.Memory <= 0 || host.PidsLimit <= 0 {
			t.Errorf("%s: memory limit %d, process limit %d", name, host.Memory, host.PidsLimit)
		}
	}
}

// V-14: The kernel of a Synology NAS ignores the process limit above. This one it does know.
func TestProcessLimitForOldKernels(t *testing.T) {
	t.Parallel()
	if limit, err := execute(t, boxName, "bash", "-c", "ulimit -u"); err != nil || limit != "512" {
		t.Errorf("limit in the shell box: %q, error %v", limit, err)
	}
}

const busyName = hatchName + "-busy"

// startBusyContainer runs more processes than the shell box may have, as the
// user that many other images use.
func startBusyContainer(t *testing.T) {
	t.Helper()
	const processes = "for i in $(seq 600); do sleep 60 & done; touch /tmp/ready; wait"
	if _, err := box.Run(exec.CommandContext(t.Context(), "docker", "run", "--detach", "--rm", "--name", busyName,
		"--user", "1000:1000", "shellhatch-shellbox:local", "bash", "-c", processes), ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := box.Run(exec.CommandContext(context.Background(), "docker", "rm", "--force", busyName), ""); err != nil {
			t.Error(err)
		}
	})
	if _, err := execute(t, busyName, "bash", "-c", "until [ -e /tmp/ready ]; do sleep 0.1; done"); err != nil {
		t.Fatal(err)
	}
}

// The kernel adds up the processes of all containers with the same user ID. The
// usual one, 1000, must not count for the shell box, or it would not start.
func TestOtherContainersDoNotUseUpTheLimit(t *testing.T) {
	t.Parallel()
	startBusyContainer(t)
	if _, err := execute(t, boxName, "true"); err != nil {
		t.Errorf("the shell box cannot start a program: %v", err)
	}
}

// V-14 and V-25: only named volumes, and none of them in both containers.
func TestVolumes(t *testing.T) {
	t.Parallel()
	expected := map[string]string{
		hatchName: "volume shellhatch-test_passkey /data true",
		boxName:   "volume shellhatch-test_home /home/box true, volume shellhatch-test_login /login false",
	}
	for name, want := range expected {
		var mounts []string
		for _, mount := range inspect(t, name).Mounts {
			mounts = append(mounts, fmt.Sprint(mount.Type, " ", mount.Name, " ", mount.Destination, " ", mount.RW))
		}
		if len(mounts) == 2 && mounts[0] > mounts[1] {
			mounts[0], mounts[1] = mounts[1], mounts[0]
		}
		if got := strings.Join(mounts, ", "); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// V-14: only ShellHatch has a port, and only on the server itself.
func TestPorts(t *testing.T) {
	t.Parallel()
	if ports := inspect(t, boxName).HostConfig.PortBindings; len(ports) != 0 {
		t.Errorf("the shell box publishes %v", ports)
	}
	ports := inspect(t, hatchName).HostConfig.PortBindings
	if len(ports) != 1 || len(ports["8080/tcp"]) != 1 || ports["8080/tcp"][0].HostIP != "127.0.0.1" {
		t.Errorf("ShellHatch publishes %v", ports)
	}
}

func execute(t *testing.T, name string, arguments ...string) (string, error) {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	command := exec.CommandContext(ctx, "docker", "exec")
	command.Args = append(append(command.Args, name), arguments...)
	return box.Run(command, "")
}

// V-14: an intruder in ShellHatch finds no tools.
func TestShellHatchHasNoShell(t *testing.T) {
	t.Parallel()
	for _, program := range []string{"sh", "/bin/sh", "/bin/busybox", "/bin/bash"} {
		if output, err := execute(t, hatchName, program, "-c", "echo found"); err == nil {
			t.Errorf("%s works: %s", program, output)
		}
	}
}

func TestSetupCodeCommand(t *testing.T) {
	t.Parallel()
	output, err := execute(t, hatchName, "shellhatch", "setup-code")
	if err != nil || !strings.Contains(output, "https://shell.example.com/setup") {
		t.Errorf("output %q, error %v", output, err)
	}
}

// V-25: the shell box cannot connect to ShellHatch, on either of its addresses.
func TestShellBoxCannotReachShellHatch(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"shellhatch", "10.213.77.3", "10.213.77.18"} {
		output, err := execute(t, boxName, "curl", "--silent", "--show-error", "--max-time", "3", "http://"+host+":8080/login")
		if err == nil {
			t.Errorf("%s answers: %s", host, output)
		}
	}
}

// V-01: cloudflared does reach it, through the port on the server itself.
func TestPublishedPortRefusesWithoutAccess(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/", "/login", "/setup", "/api/session", "/assets/public/login.js"} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:"+webPort+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil || response.StatusCode != http.StatusForbidden {
			t.Errorf("%s: status %d, error %v", path, response.StatusCode, err)
		}
	}
}

// V-25: nothing of ShellHatch is visible in the shell box.
func TestShellBoxSeesNothingOfShellHatch(t *testing.T) {
	t.Parallel()
	output, err := execute(t, boxName, "sh", "-c", "ls -d /data /run/shellhatch /var/run/docker.sock 2>/dev/null; ps -e")
	if err != nil || strings.Contains(output, "/data") || strings.Contains(output, "shellhatch") || strings.Contains(output, "docker.sock") {
		t.Errorf("visible: %s, error %v", output, err)
	}
}

// The passkey survives an update, because the server can write to its volume.
func TestPasskeyVolumeBelongsToServer(t *testing.T) {
	t.Parallel()
	owner, err := box.Run(exec.CommandContext(t.Context(), "docker", "run", "--rm", "--volume", "shellhatch-test_passkey:/data:ro",
		"shellhatch-shellbox:local", "stat", "--format", "%u:%g", "/data"), "")
	if err != nil || owner != "65532:65532" {
		t.Errorf("owner %q, error %v", owner, err)
	}
}

// Docker gives these ranges to other containers. A server with enough of them has
// no room left there, and ShellHatch would not start.
func TestDefaultNetworkDoesNotClashWithDocker(t *testing.T) {
	t.Parallel()
	settings, err := os.ReadFile("../../compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`SHELLHATCH_NETWORK:-([0-9.]+)`).FindSubmatch(settings)
	if found == nil {
		t.Fatal("compose.yml has no default range")
	}
	chosen := netip.MustParsePrefix(string(found[1]) + ".0/24")
	for _, taken := range []string{"172.16.0.0/12", "192.168.0.0/16"} {
		if chosen.Overlaps(netip.MustParsePrefix(taken)) {
			t.Errorf("%s is part of %s", chosen, taken)
		}
	}
}
