package passkey_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/passkey/passkeytest"
)

const (
	rpID   = "shell.example.com"
	origin = "https://shell.example.com"
	me     = "test-user"
)

func open(t *testing.T, directory string) *passkey.Service {
	t.Helper()
	service, err := tryOpen(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func tryOpen(t *testing.T, directory string) (*passkey.Service, error) {
	t.Helper()
	store, err := passkey.OpenStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	return passkey.NewService(rpID, origin, store)
}

func create(t *testing.T, service *passkey.Service, key *passkeytest.Passkey) error {
	t.Helper()
	options, id, err := service.BeginRegistration(me)
	if err != nil {
		t.Fatal(err)
	}
	return service.FinishRegistration(id, me, key.Create(t, options))
}

func verify(t *testing.T, service *passkey.Service, key *passkeytest.Passkey) error {
	t.Helper()
	options, id, err := service.BeginVerification(me)
	if err != nil {
		return err
	}
	return service.FinishVerification(id, me, key.SignIn(t, options))
}

func signIn(t *testing.T, service *passkey.Service, key *passkeytest.Passkey) error {
	t.Helper()
	options, id, err := service.Begin(passkey.SignIn, me)
	if err != nil {
		return err
	}
	return service.Finish(passkey.SignIn, id, me, key.SignIn(t, options))
}

func registered(t *testing.T, service *passkey.Service) *passkeytest.Passkey {
	t.Helper()
	key := passkeytest.New(t, rpID, origin)
	if err := errors.Join(create(t, service, key), verify(t, service, key)); err != nil {
		t.Fatal(err)
	}
	return key
}

func expect(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: error = %v, want %v", what, got, want)
	}
}

// V-05: synced passkeys work, and keep working after a restart.
func TestSignIn(t *testing.T) {
	directory := t.TempDir()
	service := open(t, directory)
	expect(t, "before registration", signIn(t, service, passkeytest.New(t, rpID, origin)), passkey.ErrNoPasskey)
	key := registered(t, service)
	expect(t, "sign in", signIn(t, service, key), nil)
	expect(t, "after a restart", signIn(t, open(t, directory), key), nil)
	info, err := os.Stat(filepath.Join(directory, "passkey.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v, error %v", info.Mode(), err)
	}
}

// V-05: a passkey that answers wrongly is refused.
func TestWrongAnswersAreRefused(t *testing.T) {
	service := open(t, t.TempDir())
	key := registered(t, service)
	mistakes := map[string]func(*passkeytest.Passkey){
		"no user verification": func(wrong *passkeytest.Passkey) { wrong.SkipVerification = true },
		"wrong origin":         func(wrong *passkeytest.Passkey) { wrong.Origin = "https://evil.example" },
		"sibling origin":       func(wrong *passkeytest.Passkey) { wrong.Origin = "https://other.example.com" },
		"wrong RP ID":          func(wrong *passkeytest.Passkey) { wrong.RPID = "example.com" },
	}
	for name, spoil := range mistakes {
		wrong := *key
		spoil(&wrong)
		expect(t, name, signIn(t, service, &wrong), passkey.ErrRefused)
	}
	expect(t, "unknown passkey", signIn(t, service, passkeytest.New(t, rpID, origin)), passkey.ErrRefused)
	expect(t, "junk", finishWith(t, service, []byte("junk")), passkey.ErrRefused)
}

func begin(t *testing.T, service *passkey.Service, purpose passkey.Purpose) (*protocol.CredentialAssertion, string) {
	t.Helper()
	options, id, err := service.Begin(purpose, me)
	if err != nil {
		t.Fatal(err)
	}
	return options, id
}

func finishWith(t *testing.T, service *passkey.Service, answer []byte) error {
	t.Helper()
	_, id := begin(t, service, passkey.SignIn)
	return service.Finish(passkey.SignIn, id, me, answer)
}

// V-05: user verification is also required when creating a passkey.
func TestRegistrationNeedsUserVerification(t *testing.T) {
	service := open(t, t.TempDir())
	key := passkeytest.New(t, rpID, origin)
	key.SkipVerification = true
	expect(t, "registration", create(t, service, key), passkey.ErrRefused)
	expect(t, "verification", verify(t, service, key), passkey.ErrExpired)
}

// V-05: every challenge gets one answer, for one purpose, from one user.
func TestChallengeIsUsedOnce(t *testing.T) {
	service := open(t, t.TempDir())
	key := registered(t, service)
	options, id := begin(t, service, passkey.SignIn)
	answer := key.SignIn(t, options)
	expect(t, "first use", service.Finish(passkey.SignIn, id, me, answer), nil)
	expect(t, "second use", service.Finish(passkey.SignIn, id, me, answer), passkey.ErrExpired)
	expect(t, "for another challenge", finishWith(t, service, answer), passkey.ErrRefused)
	options, id = begin(t, service, passkey.Confirm)
	expect(t, "other purpose", service.Finish(passkey.SignIn, id, me, key.SignIn(t, options)), passkey.ErrExpired)
	options, id = begin(t, service, passkey.SignIn)
	expect(t, "other user", service.Finish(passkey.SignIn, id, "you", key.SignIn(t, options)), passkey.ErrExpired)
}

// V-05: an answer that comes too late is refused.
func TestChallengeExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := open(t, t.TempDir())
		key := registered(t, service)
		options, id := begin(t, service, passkey.SignIn)
		time.Sleep(5 * time.Minute)
		expect(t, "late answer", service.Finish(passkey.SignIn, id, me, key.SignIn(t, options)), passkey.ErrExpired)
	})
}
