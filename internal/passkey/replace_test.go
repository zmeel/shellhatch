package passkey_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/passkey/passkeytest"
)

// V-12: the old passkey works until the new one has signed in, then never again.
func TestReplacement(t *testing.T) {
	directory := t.TempDir()
	service := open(t, directory)
	oldKey, newKey := registered(t, service), passkeytest.New(t, rpID, origin)
	expect(t, "create", create(t, service, newKey), nil)
	expect(t, "old key before verification", signIn(t, service, oldKey), nil)
	expect(t, "new key before verification", signIn(t, service, newKey), passkey.ErrRefused)
	expect(t, "verify with the old key", verify(t, service, oldKey), passkey.ErrRefused)
	expect(t, "verify", verify(t, service, newKey), nil)
	expect(t, "old key afterwards", signIn(t, service, oldKey), passkey.ErrRefused)
	expect(t, "new key afterwards", signIn(t, service, newKey), nil)
	expect(t, "new key after a restart", signIn(t, open(t, directory), newKey), nil)
}

// V-12: stopping halfway leaves only the old passkey.
func TestInterruptedReplacement(t *testing.T) {
	directory := t.TempDir()
	service := open(t, directory)
	oldKey, newKey := registered(t, service), passkeytest.New(t, rpID, origin)
	expect(t, "create", create(t, service, newKey), nil)
	restarted := open(t, directory)
	expect(t, "old key after a restart", signIn(t, restarted, oldKey), nil)
	expect(t, "verify after a restart", verify(t, restarted, newKey), passkey.ErrExpired)
	service.DiscardCandidate()
	expect(t, "verify after a new setup code", verify(t, service, newKey), passkey.ErrExpired)
	expect(t, "old key", signIn(t, service, oldKey), nil)
}

// V-12: a request made with the old passkey dies with it.
func TestReplacementCancelsOpenRequests(t *testing.T) {
	service := open(t, t.TempDir())
	oldKey := registered(t, service)
	options, id := begin(t, service, passkey.SignIn)
	registered(t, service)
	expect(t, "old request", service.Finish(passkey.SignIn, id, me, oldKey.SignIn(t, options)), passkey.ErrExpired)
}

// V-12: when the new passkey cannot be saved, the old one stays valid.
func TestFailedSaveKeepsOldPasskey(t *testing.T) {
	directory := t.TempDir()
	service := open(t, directory)
	oldKey, newKey := registered(t, service), passkeytest.New(t, rpID, origin)
	expect(t, "create", create(t, service, newKey), nil)
	// A folder in the way makes writing fail, also when the test runs as root.
	if err := os.Mkdir(filepath.Join(directory, "passkey.json.new"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := verify(t, service, newKey); err == nil {
		t.Error("the failed save went unnoticed")
	}
	expect(t, "old key", signIn(t, service, oldKey), nil)
	expect(t, "old key after a restart", signIn(t, open(t, directory), oldKey), nil)
}

// Damage must not look like a fresh installation.
func TestDamagedFileStopsStart(t *testing.T) {
	for _, content := range []string{"", "{", "{}"} {
		directory := t.TempDir()
		if err := os.WriteFile(filepath.Join(directory, "passkey.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := tryOpen(t, directory); err == nil {
			t.Errorf("content %q was accepted", content)
		}
	}
}
