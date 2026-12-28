package admin

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/setupcode"
)

func startServer(t *testing.T, codes *setupcode.Codes, log *bytes.Buffer) string {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "run", "admin.sock")
	listener, err := Listen(socket)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(codes, audit.New(log))
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	t.Cleanup(func() {
		if err := errors.Join(server.Close(), <-stopped); !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	return socket
}

// V-10: the command gives a working code, which stays out of the log.
func TestSetupCodeCommand(t *testing.T) {
	codes, log := setupcode.New(), &bytes.Buffer{}
	socket := startServer(t, codes, log)
	code, err := RequestSetupCode(t.Context(), socket)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := codes.Redeem(code, "me"); err != nil {
		t.Errorf("code %q: %v", code, err)
	}
	if !strings.Contains(log.String(), "setup_code_issued") || strings.Contains(log.String(), code) {
		t.Errorf("log: %s", log)
	}
}

// V-10: only the user of the server process can use the socket.
func TestSocketIsPrivate(t *testing.T) {
	socket := startServer(t, setupcode.New(), &bytes.Buffer{})
	for path, want := range map[string]os.FileMode{socket: 0o600, filepath.Dir(socket): 0o700} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s has mode %v, want %v", path, info.Mode().Perm(), want)
		}
	}
}

func TestHealth(t *testing.T) {
	socket := startServer(t, setupcode.New(), &bytes.Buffer{})
	if err := CheckHealth(t.Context(), socket); err != nil {
		t.Error(err)
	}
	if err := CheckHealth(t.Context(), socket+".missing"); err == nil {
		t.Error("a stopped server was reported as healthy")
	}
}

func TestListenKeepsOtherFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.sock")
	if err := os.WriteFile(path, []byte("important"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(path); err == nil {
		t.Error("a normal file was replaced")
	}
	if info, err := os.Stat(path); err != nil || info.Size() != int64(len("important")) {
		t.Errorf("file %v, error %v", info, err)
	}
}
