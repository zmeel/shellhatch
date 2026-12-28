// Package admin is the local entrance for commands on the server itself. It is
// a Unix socket, so nothing on the network can reach it.
package admin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/setupcode"
)

const (
	timeout          = 5 * time.Second
	maxResponseBytes = 1024
	// The host name is ignored on a Unix socket, but HTTP needs one.
	baseAddress = "http://admin"
)

// Listen creates the socket, for the user of this program only.
func Listen(path string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create the folder of the admin socket: %w", err)
	}
	if err := removeStaleSocket(path); err != nil {
		return nil, err
	}
	listener, err := new(net.ListenConfig).Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, fmt.Errorf("open the admin socket: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, errors.Join(fmt.Errorf("protect the admin socket: %w", err), listener.Close())
	}
	return listener, nil
}

// removeStaleSocket cleans up after a crash, but never deletes a real file.
func removeStaleSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect the admin socket: %w", err)
	}
	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("%s exists and is not a socket", path)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove the old admin socket: %w", err)
	}
	return nil
}

// NewServer answers the commands.
func NewServer(codes *setupcode.Codes, log *audit.Log) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /setup-code", func(response http.ResponseWriter, _ *http.Request) {
		log.Success(audit.SetupCodeIssued, "server")
		answer(response, codes.Issue())
	})
	mux.HandleFunc("GET /health", func(response http.ResponseWriter, _ *http.Request) {
		answer(response, "ok")
	})
	return &http.Server{Handler: mux, ReadTimeout: timeout, WriteTimeout: timeout}
}

func answer(response http.ResponseWriter, text string) {
	if _, err := io.WriteString(response, text); err != nil {
		return // The command was interrupted, so there is nobody left to tell.
	}
}

// RequestSetupCode asks the running server for a new code.
func RequestSetupCode(ctx context.Context, socket string) (string, error) {
	return request(ctx, socket, http.MethodPost, "/setup-code")
}

// CheckHealth reports whether the server is running and responsive.
func CheckHealth(ctx context.Context, socket string) error {
	_, err := request(ctx, socket, http.MethodGet, "/health")
	return err
}

func request(ctx context.Context, socket, method, path string) (answer string, err error) {
	created, err := http.NewRequestWithContext(ctx, method, baseAddress+path, nil)
	if err != nil {
		return "", fmt.Errorf("prepare the request: %w", err)
	}
	response, err := clientFor(socket).Do(created)
	if err != nil {
		return "", fmt.Errorf("ShellHatch is not running or not reachable: %w", err)
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ShellHatch answered with %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("read the answer: %w", err)
	}
	return string(body), nil
}

func clientFor(socket string) *http.Client {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", socket)
	}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}}
}
