// Package session keeps track of who has signed in with the passkey. Sessions
// live in memory only, so a restart ends them all.
package session

import (
	"sync"
	"time"

	"github.com/zmeel/shellhatch/internal/secret"
)

// maxSessions bounds memory. One person rarely needs more than a few.
const maxSessions = 16

// Limits says how long a session lasts.
type Limits struct {
	Idle     time.Duration
	Absolute time.Duration
	// Lease is how long a session keeps its WebSockets without an HTTP request.
	// Those pass through Cloudflare, so they stop when access is revoked there.
	Lease time.Duration
}

// Session is one signed-in browser.
type Session struct {
	Subject string

	limits  Limits
	created time.Time
	done    chan struct{}
	endOnce sync.Once

	mutex      sync.Mutex
	lastInput  time.Time
	lastPassed time.Time
	ticket     *ticket
}

func newSession(subject string, limits Limits) *Session {
	now := time.Now()
	return &Session{
		Subject: subject, limits: limits, created: now, done: make(chan struct{}),
		lastInput: now, lastPassed: now,
	}
}

// Done is closed when the session ends.
func (s *Session) Done() <-chan struct{} {
	return s.done
}

// RecordInput notes that the user did something. Terminal output must not lead
// to this, or an unattended session would never end.
func (s *Session) RecordInput() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.lastInput = time.Now()
}

// RecordPassage notes that an HTTP request came through Cloudflare Access.
func (s *Session) RecordPassage() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.lastPassed = time.Now()
}

// LeaseExpired reports whether Cloudflare has let nothing through for too long.
func (s *Session) LeaseExpired() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return time.Since(s.lastPassed) >= s.limits.Lease
}

// Expiry is when the session ends if the user does nothing.
func (s *Session) Expiry() time.Time {
	idle, absolute := s.idleExpiry(), s.created.Add(s.limits.Absolute)
	if idle.Before(absolute) {
		return idle
	}
	return absolute
}

func (s *Session) idleExpiry() time.Time {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.lastInput.Add(s.limits.Idle)
}

// Status is what the page needs to warn the user in time.
type Status struct {
	RemainingSeconds int `json:"remainingSeconds"`
	// Extendable is false once doing something no longer helps.
	Extendable  bool `json:"extendable"`
	IdleMinutes int  `json:"idleMinutes"`
}

// Status describes how long the session still lasts.
func (s *Session) Status() Status {
	expiry := s.Expiry()
	return Status{
		RemainingSeconds: int(time.Until(expiry).Seconds()),
		Extendable:       expiry.Before(s.created.Add(s.limits.Absolute)),
		IdleMinutes:      int(s.limits.Idle.Minutes()),
	}
}

func (s *Session) end() {
	s.endOnce.Do(func() { close(s.done) })
}

// Manager holds all sessions.
type Manager struct {
	limits Limits

	mutex    sync.Mutex
	sessions map[secret.Hash]*Session
}

// NewManager creates an empty manager.
func NewManager(limits Limits) *Manager {
	return &Manager{limits: limits, sessions: make(map[secret.Hash]*Session)}
}

// Create starts a session with a new ID. Only the caller ever sees the ID.
func (m *Manager) Create(subject string) (string, *Session) {
	id, created := secret.New(), newSession(subject, m.limits)
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.makeRoom()
	m.sessions[secret.HashOf(id)] = created
	go m.endOnExpiry(secret.HashOf(id), created)
	return id, created
}

// Find returns the live session with this ID, if it belongs to the subject.
func (m *Manager) Find(id, subject string) (*Session, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	found, exists := m.sessions[secret.HashOf(id)]
	if !exists || found.Subject != subject || !time.Now().Before(found.Expiry()) {
		return nil, false
	}
	return found, true
}

// EndAll ends every session.
func (m *Manager) EndAll() {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	for hash, session := range m.sessions {
		session.end()
		delete(m.sessions, hash)
	}
}

func (m *Manager) makeRoom() {
	for len(m.sessions) >= maxSessions {
		m.endOldest()
	}
}

func (m *Manager) endOldest() {
	var oldestHash secret.Hash
	var oldest *Session
	for hash, session := range m.sessions {
		if oldest == nil || session.created.Before(oldest.created) {
			oldestHash, oldest = hash, session
		}
	}
	oldest.end()
	delete(m.sessions, oldestHash)
}

func (m *Manager) endOnExpiry(hash secret.Hash, session *Session) {
	for {
		remaining := time.Until(session.Expiry())
		if remaining <= 0 {
			break
		}
		select {
		case <-session.Done():
			return
		case <-time.After(remaining):
		}
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	session.end()
	delete(m.sessions, hash)
}
