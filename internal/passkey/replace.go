package passkey

import (
	"fmt"

	"github.com/go-webauthn/webauthn/protocol"
)

// Replacing takes two proofs. First the new passkey is created and set aside as
// the candidate. Only when it has signed in once does it replace the old one.
// Stopping anywhere before that leaves the old passkey untouched.

// DiscardCandidate forgets an unfinished replacement.
func (s *Service) DiscardCandidate() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.candidate = nil
}

// BeginRegistration asks the browser to create a passkey. Each one gets a new
// user handle, because password managers overwrite a passkey with the same one.
func (s *Service) BeginRegistration(subject string) (*protocol.CredentialCreation, string, error) {
	record := &Record{UserHandle: newUserHandle()}
	options, data, err := s.web.BeginRegistration(record)
	if err != nil {
		return nil, "", fmt.Errorf("prepare the registration: %w", err)
	}
	id := s.ceremonies.add(ceremony{purpose: register, subject: subject, data: *data, record: record})
	return options, id, nil
}

// FinishRegistration sets the new passkey aside as the candidate.
func (s *Service) FinishRegistration(id, subject string, answer []byte) error {
	taken, valid := s.ceremonies.take(id, subject, register)
	if !valid {
		return ErrExpired
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return refused(err)
	}
	created, err := s.web.CreateCredential(taken.record, taken.data, parsed)
	if err != nil {
		return refused(err)
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.candidate = &Record{UserHandle: taken.record.UserHandle, Credential: *created}
	return nil
}

// BeginVerification asks for the candidate by name, so that the browser does
// not offer the old passkey.
func (s *Service) BeginVerification(subject string) (*protocol.CredentialAssertion, string, error) {
	candidate := s.waitingCandidate()
	if candidate == nil {
		return nil, "", ErrExpired
	}
	options, data, err := s.web.BeginLogin(candidate)
	if err != nil {
		return nil, "", fmt.Errorf("prepare the verification: %w", err)
	}
	id := s.ceremonies.add(ceremony{purpose: verify, subject: subject, data: *data, record: candidate})
	return options, id, nil
}

// FinishVerification makes the candidate the only passkey.
func (s *Service) FinishVerification(id, subject string, answer []byte) error {
	taken, valid := s.ceremonies.take(id, subject, verify)
	if !valid {
		return ErrExpired
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return refused(err)
	}
	if _, err := s.web.ValidateLogin(taken.record, taken.data, parsed); err != nil {
		return refused(err)
	}
	return s.promote(taken.record)
}

func (s *Service) waitingCandidate() *Record {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.candidate
}

// promote saves first. If that fails, the old passkey is still the valid one.
func (s *Service) promote(verified *Record) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.candidate != verified {
		return ErrExpired
	}
	if err := s.store.save(*verified); err != nil {
		return err
	}
	s.active, s.candidate = verified, nil
	return nil
}
