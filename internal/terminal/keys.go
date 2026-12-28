package terminal

import (
	"sync"

	"github.com/zmeel/shellhatch/internal/secret"
)

// reconnectKeys lets the tab that shows a terminal come back to it without a
// passkey. Every attach gives a new key.
type reconnectKeys struct {
	mutex   sync.Mutex
	current *secret.Hash
	// next is the newest key. The current one stays valid until the page has
	// stored the next, so that a badly timed disconnect loses neither.
	next *secret.Hash
}

func (k *reconnectKeys) issue() string {
	key := secret.New()
	hash := secret.HashOf(key)
	k.mutex.Lock()
	defer k.mutex.Unlock()
	k.next = &hash
	return key
}

func (k *reconnectKeys) confirmStored() {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	if k.next != nil {
		k.current, k.next = k.next, nil
	}
}

func (k *reconnectKeys) matches(key string) bool {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	return k.current != nil && k.current.Matches(key) || k.next != nil && k.next.Matches(key)
}

// NewKey returns the key for the browser that just attached.
func (t *Terminal) NewKey() string { return t.keys.issue() }

// ConfirmKey makes all older keys worthless.
func (t *Terminal) ConfirmKey() { t.keys.confirmStored() }

// HasKey checks a key from a browser that wants to come back.
func (t *Terminal) HasKey(key string) bool { return t.keys.matches(key) }
