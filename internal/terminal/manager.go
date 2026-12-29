package terminal

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// ErrTooMany means that the maximum number of terminals is open.
var ErrTooMany = errors.New("too many terminals are open")

// Manager holds all running terminals.
type Manager struct {
	open          Opener
	maxTerminals  int
	detachTimeout time.Duration

	mutex     sync.Mutex
	terminals map[string]*Terminal
}

// NewManager creates a manager that opens shells with the given login.
func NewManager(open Opener, maxTerminals int, detachTimeout time.Duration) *Manager {
	return &Manager{
		open: open, maxTerminals: maxTerminals, detachTimeout: detachTimeout, terminals: make(map[string]*Terminal),
	}
}

// Open starts a terminal for a user. It asks for the shell login by itself.
func (m *Manager) Open(subject, client string, size Size) (*Terminal, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if len(m.terminals) >= m.maxTerminals {
		return nil, ErrTooMany
	}
	// The terminal outlives the request that opened it.
	ctx, stop := context.WithCancelCause(context.Background())
	created := newTerminal(subject, size, m.detachTimeout, stop)
	m.terminals[created.ID] = created
	go func() {
		created.run(ctx, m.open, client)
		m.remove(created.ID)
	}()
	return created, nil
}

// Find returns a terminal only to the user it belongs to.
func (m *Manager) Find(id, subject string) (*Terminal, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	found, exists := m.terminals[id]
	if !exists || found.subject != subject {
		return nil, false
	}
	return found, true
}

// List returns the terminals of a user, oldest first.
func (m *Manager) List(subject string) []*Terminal {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	var found []*Terminal
	for _, terminal := range m.terminals {
		if terminal.subject == subject {
			found = append(found, terminal)
		}
	}
	slices.SortFunc(found, func(a, b *Terminal) int { return a.Created.Compare(b.Created) })
	return found
}

// CloseAll ends every terminal.
func (m *Manager) CloseAll() {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	for _, terminal := range m.terminals {
		terminal.Close()
	}
}

func (m *Manager) remove(id string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	delete(m.terminals, id)
}
