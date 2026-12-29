// Package passkey registers and checks the one passkey that opens ShellHatch.
// All cryptography is done by go-webauthn.
package passkey

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const userHandleBytes = 64

var (
	// ErrNoPasskey means that nothing has been registered yet.
	ErrNoPasskey = errors.New("no passkey is registered")
	// ErrExpired means that the answer came too late, twice or from elsewhere.
	ErrExpired = errors.New("the passkey request is no longer valid")
	// ErrRefused means that the answer did not prove possession of the passkey.
	ErrRefused = errors.New("the passkey was not accepted")
)

// Service holds the passkey, and during a replacement also its successor.
type Service struct {
	web        *webauthn.WebAuthn
	store      Store
	ceremonies *ceremonies

	mutex     sync.Mutex
	active    *Record
	candidate *Record
}

// NewService loads the passkey, if there is one.
func NewService(rpID, origin string, store Store) (*Service, error) {
	web, err := webauthn.New(relyingParty(rpID, origin))
	if err != nil {
		return nil, fmt.Errorf("configure passkeys: %w", err)
	}
	active, err := store.load()
	if err != nil {
		return nil, err
	}
	return &Service{web: web, store: store, ceremonies: newCeremonies(), active: active}, nil
}

func relyingParty(rpID, origin string) *webauthn.Config {
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyLifetime, TimeoutUVD: ceremonyLifetime}
	return &webauthn.Config{
		RPID: rpID, RPDisplayName: "ShellHatch", RPOrigins: []string{origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
		// Some password managers report extensions nobody asked for. ShellHatch
		// uses no extensions at all, so there is nothing to be misled by.
		ExtensionsUnsolicitedOutputPolicy: protocol.UnsolicitedOutputPolicyIgnore,
	}
}

// Begin asks for the registered passkey. The question names no passkey, so that
// the browser also offers to use a phone.
func (s *Service) Begin(purpose Purpose, subject string) (*protocol.CredentialAssertion, string, error) {
	active := s.current()
	if active == nil {
		return nil, "", ErrNoPasskey
	}
	options, data, err := s.web.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, "", fmt.Errorf("prepare the passkey request: %w", err)
	}
	id := s.ceremonies.add(ceremony{purpose: purpose, subject: subject, data: *data, record: active})
	return options, id, nil
}

// Finish checks the answer to Begin.
func (s *Service) Finish(purpose Purpose, id, subject string, answer []byte) error {
	taken, valid := s.ceremonies.take(id, subject, purpose)
	if !valid || taken.record != s.current() {
		return ErrExpired
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return refused(err)
	}
	if _, _, err := s.web.ValidatePasskeyLogin(taken.record.findByHandle, taken.data, parsed); err != nil {
		return refused(err)
	}
	return nil
}

func (s *Service) current() *Record {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.active
}

// refused keeps only the kind of error. Its details can quote the request.
func refused(cause error) error {
	var known *protocol.Error
	if errors.As(cause, &known) {
		return fmt.Errorf("%w: %s", ErrRefused, known.Type)
	}
	return ErrRefused
}

func newUserHandle() []byte {
	handle := make([]byte, userHandleBytes)
	rand.Read(handle)
	return handle
}

func (r *Record) findByHandle(_, userHandle []byte) (webauthn.User, error) {
	if !bytes.Equal(userHandle, r.UserHandle) {
		return nil, ErrRefused
	}
	return r, nil
}

// WebAuthnID and the methods below describe the user to go-webauthn.
func (r *Record) WebAuthnID() []byte { return r.UserHandle }

// WebAuthnName is what password managers show.
func (r *Record) WebAuthnName() string { return "ShellHatch" }

// WebAuthnDisplayName is what password managers show.
func (r *Record) WebAuthnDisplayName() string { return "ShellHatch" }

// WebAuthnCredentials returns the passkey, once there is one.
func (r *Record) WebAuthnCredentials() []webauthn.Credential {
	if len(r.Credential.ID) == 0 {
		return nil
	}
	return []webauthn.Credential{r.Credential}
}
