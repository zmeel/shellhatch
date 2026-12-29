//go:build containers

// Package browser runs the real server and the real shell box behind a stand-in
// for Cloudflare, and lets the browser tests in web/browser loose on them.
package browser

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/zmeel/shellhatch/internal/access/accesstest"
	"github.com/zmeel/shellhatch/internal/admin"
	"github.com/zmeel/shellhatch/internal/app"
	"github.com/zmeel/shellhatch/internal/assets"
	"github.com/zmeel/shellhatch/internal/config"
	"github.com/zmeel/shellhatch/test/box"
)

const (
	serverAddress = "127.0.0.1:18080"
	origin        = "https://localhost:18443"
)

func settingsFor(t *testing.T, shellBox *box.Box) config.Config {
	t.Helper()
	return config.Config{
		Origin: origin, Host: "localhost:18443", RPID: "localhost",
		AccessTeamDomain: accesstest.Settings.TeamDomain, AccessAudience: accesstest.Settings.Audience,
		AccessEmail: accesstest.Settings.Email,
		SSHAddress:  box.Address + ":2222", SSHHostKey: shellBox.HostKey,
		SessionIdle: 30 * time.Minute, SessionAbsolute: 12 * time.Hour,
		DetachTimeout: 15 * time.Minute, MaxTerminals: 8,
		ListenAddress: serverAddress, DataDirectory: t.TempDir(),
		AdminSocket: filepath.Join(t.TempDir(), "run", "admin.sock"),
	}
}

func startBox(t *testing.T) *box.Box {
	t.Helper()
	shellBox := &box.Box{}
	t.Cleanup(func() {
		if err := shellBox.Remove(); err != nil {
			t.Error(err)
		}
	})
	if err := shellBox.Create(); err != nil {
		t.Fatal(err)
	}
	return shellBox
}

func startServer(t *testing.T, settings config.Config, team http.RoundTripper) {
	t.Helper()
	frontend, err := assets.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	outside := app.Outside{Frontend: frontend, Log: os.Stderr, AccessKeys: team}
	go func() { stopped <- app.Serve(ctx, settings, outside) }()
	t.Cleanup(func() {
		stop()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
	})
}

func waitUntilHealthy(t *testing.T, socket string) {
	t.Helper()
	for range 500 {
		if admin.CheckHealth(t.Context(), socket) == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the server did not start")
}

func TestInBrowsers(t *testing.T) {
	team := accesstest.NewTeam(t)
	settings := settingsFor(t, startBox(t))
	startServer(t, settings, team)
	waitUntilHealthy(t, settings.AdminSocket)
	certificate, keyHash := newCertificate(t)
	startCloudflare(t, &cloudflare{t: t, team: team, socket: settings.AdminSocket, lifetime: time.Hour, cut: make(chan struct{})}, certificate)

	command := exec.CommandContext(t.Context(), "sh", "../../scripts/run-browser-tests.sh")
	command.Env = append(os.Environ(),
		"TEST_ORIGIN="+origin, "TEST_KEY_HASH="+base64.StdEncoding.EncodeToString(keyHash),
		"TEST_USERNAME="+box.Username, "TEST_PASSWORD="+box.Password,
	)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		t.Error(errors.Join(errors.New("the browser tests failed"), err))
	}
}
