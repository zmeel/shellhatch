package session

import (
	"time"

	"github.com/zmeel/shellhatch/internal/secret"
)

// ticketLifetime is short: the page uses the ticket right away.
const ticketLifetime = 2 * time.Minute

// ticket proves a recent passkey check. It is not a cookie, so stolen cookies
// alone cannot open a running terminal.
type ticket struct {
	hash    secret.Hash
	expiry  time.Time
	usedFor map[string]bool
}

// IssueTicket creates a ticket and cancels the previous one.
func (s *Session) IssueTicket() string {
	value := secret.New()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.ticket = &ticket{
		hash: secret.HashOf(value), expiry: time.Now().Add(ticketLifetime), usedFor: make(map[string]bool),
	}
	return value
}

// UseTicket opens each terminal at most once, so that one passkey check is
// enough to bring back all terminals after signing in.
func (s *Session) UseTicket(value, terminalID string) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	current := s.ticket
	if current == nil || !time.Now().Before(current.expiry) || !current.hash.Matches(value) {
		return false
	}
	if current.usedFor[terminalID] {
		return false
	}
	current.usedFor[terminalID] = true
	return true
}
