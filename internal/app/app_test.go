package app

import (
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/zmeel/shellhatch/internal/admin"
)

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
