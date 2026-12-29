// Package app puts all parts of the server together and runs it.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/admin"
	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/config"
	"github.com/zmeel/shellhatch/internal/httpserver"
	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/session"
	"github.com/zmeel/shellhatch/internal/setupcode"
	"github.com/zmeel/shellhatch/internal/sshlogin"
	"github.com/zmeel/shellhatch/internal/terminal"
)

const (
	// The page sends a heartbeat every minute, so this allows for two misses.
	heartbeatLease = 3 * time.Minute
	stopTimeout    = 5 * time.Second
	maxHeaderBytes = 32 << 10
)

// Outside is what the server gets from its surroundings.
type Outside struct {
	Frontend fs.FS
	// Log receives one JSON object per line.
	Log io.Writer
	// AccessKeys fetches the signing keys of Cloudflare Access.
	AccessKeys http.RoundTripper
}

// Serve runs until the context ends or something fails.
func Serve(ctx context.Context, settings config.Config, outside Outside) error {
	if err := disableCoreDumps(); err != nil {
		return err
	}
	log, codes := audit.New(outside.Log), setupcode.New()
	terminals := newTerminals(settings, log)
	defer terminals.CloseAll()
	web, err := newWebServer(settings, outside, log, codes, terminals)
	if err != nil {
		return err
	}
	webListener, adminListener, err := openListeners(ctx, settings)
	if err != nil {
		return err
	}
	return runUntilStopped(ctx, map[*http.Server]net.Listener{
		web: webListener, admin.NewServer(codes, log): adminListener,
	})
}

func openListeners(ctx context.Context, settings config.Config) (web, local net.Listener, err error) {
	web, err = new(net.ListenConfig).Listen(ctx, "tcp", settings.ListenAddress)
	if err != nil {
		return nil, nil, fmt.Errorf("open the web port: %w", err)
	}
	local, err = admin.Listen(settings.AdminSocket)
	if err != nil {
		return nil, nil, errors.Join(err, web.Close())
	}
	return web, local, nil
}

// disableCoreDumps keeps passwords in memory from ending up in a file.
func disableCoreDumps() error {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		return fmt.Errorf("disable core dumps: %w", err)
	}
	return nil
}

func newTerminals(settings config.Config, log *audit.Log) *terminal.Manager {
	login := sshlogin.New(sshlogin.Target{Address: settings.SSHAddress, HostKey: settings.SSHHostKey})
	return terminal.NewManager(login.Opener(log), settings.MaxTerminals, settings.DetachTimeout)
}

func newWebServer(
	settings config.Config, outside Outside, log *audit.Log, codes *setupcode.Codes, terminals *terminal.Manager,
) (*http.Server, error) {
	passkeys, err := openPasskeys(settings)
	if err != nil {
		return nil, err
	}
	handler := httpserver.New(httpserver.Dependencies{
		Origin: settings.Origin, Host: settings.Host, Access: newAccessVerifier(settings, outside.AccessKeys),
		Sessions: session.NewManager(session.Limits{
			Idle: settings.SessionIdle, Absolute: settings.SessionAbsolute, Lease: heartbeatLease,
		}),
		Passkeys: passkeys, Codes: codes, Log: log, Frontend: outside.Frontend, Terminals: terminals,
	})
	return &http.Server{
		Handler: handler, MaxHeaderBytes: maxHeaderBytes, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}, nil
}

func newAccessVerifier(settings config.Config, keys http.RoundTripper) *access.Verifier {
	return access.NewVerifier(access.Settings{
		TeamDomain: settings.AccessTeamDomain, Audience: settings.AccessAudience, Email: settings.AccessEmail,
	}, keys)
}

func openPasskeys(settings config.Config) (*passkey.Service, error) {
	store, err := passkey.OpenStore(settings.DataDirectory)
	if err != nil {
		return nil, err
	}
	return passkey.NewService(settings.RPID, settings.Origin, store)
}

// runUntilStopped stops all servers as soon as one of them fails.
func runUntilStopped(ctx context.Context, servers map[*http.Server]net.Listener) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	failures := make(chan error, len(servers))
	for server, listener := range servers {
		go func() {
			failures <- server.Serve(listener)
			stop()
		}()
	}
	<-ctx.Done()
	return errors.Join(stopServers(servers), collectFailures(failures, len(servers)))
}

func stopServers(servers map[*http.Server]net.Listener) error {
	var problems []error
	for server := range servers {
		problems = append(problems, stopServer(server))
	}
	return errors.Join(problems...)
}

func collectFailures(failures <-chan error, count int) error {
	var problems []error
	for range count {
		if err := <-failures; !errors.Is(err, http.ErrServerClosed) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func stopServer(server *http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("stop a server: %w", err)
	}
	return nil
}
