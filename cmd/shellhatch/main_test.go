package main

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zmeel/shellhatch/internal/admin"
	"github.com/zmeel/shellhatch/internal/config"
	"github.com/zmeel/shellhatch/internal/sshlogin/sshtest"
)

type lockedBuffer struct {
	mutex   sync.Mutex
	content strings.Builder
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.content.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.content.String()
}

func nothingSet(string) string { return "" }

// V-02: without settings, the server does not start.
func TestIncompleteSettings(t *testing.T) {
	err := run(t.Context(), nil, nothingSet, &lockedBuffer{})
	if err == nil || !strings.Contains(err.Error(), "SHELLHATCH_ACCESS_AUDIENCE is not set") {
		t.Errorf("error = %v", err)
	}
}

func TestUnknownCommand(t *testing.T) {
	err := run(t.Context(), []string{"help"}, nothingSet, &lockedBuffer{})
	if err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Errorf("error = %v", err)
	}
}

func testSettings(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		Origin: "https://shell.example.com", Host: "shell.example.com", RPID: "shell.example.com",
		// Nothing listens here, so the signing keys cannot be fetched.
		AccessTeamDomain: "https://127.0.0.1:1", AccessAudience: "audience", AccessEmail: "me@example.com",
		SSHAddress: "127.0.0.1:1", SSHHostKey: sshtest.NewKey(t).PublicKey(),
		SessionIdle: time.Minute, SessionAbsolute: time.Hour, DetachTimeout: time.Minute, MaxTerminals: 1,
		ListenAddress: "127.0.0.1:0", DataDirectory: t.TempDir(),
		AdminSocket: filepath.Join(t.TempDir(), "run", "admin.sock"),
	}
}

func waitUntilHealthy(t *testing.T, environment func(string) string) {
	t.Helper()
	for range 500 {
		if run(t.Context(), []string{"healthcheck"}, environment, &lockedBuffer{}) == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the server did not start")
}

func TestServeAndCommands(t *testing.T) {
	settings, output := testSettings(t), &lockedBuffer{}
	environment := func(name string) string {
		return map[string]string{"SHELLHATCH_ADMIN_SOCKET": settings.AdminSocket, "SHELLHATCH_ORIGIN": settings.Origin}[name]
	}
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- serve(ctx, settings, fstest.MapFS{}, output) }()
	waitUntilHealthy(t, environment)
	if err := run(t.Context(), []string{"setup-code"}, environment, output); err != nil {
		t.Error(err)
	}
	if !strings.Contains(output.String(), "Setup code: ") || !strings.Contains(output.String(), "/setup") {
		t.Errorf("output: %s", output)
	}
	stop()
	if err := <-stopped; err != nil {
		t.Errorf("stopping: %v", err)
	}
}

// A server that cannot continue takes the other one down with it.
func TestOneFailureStopsEverything(t *testing.T) {
	first, err := admin.Listen(filepath.Join(t.TempDir(), "first.sock"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := admin.Listen(filepath.Join(t.TempDir(), "second.sock"))
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	broken := &http.Server{ReadHeaderTimeout: time.Second}
	working := &http.Server{ReadHeaderTimeout: time.Second}
	err = runUntilStopped(t.Context(), map[*http.Server]net.Listener{broken: first, working: second})
	if err == nil {
		t.Error("the failure went unnoticed")
	}
}
