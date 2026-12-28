package passkey

import (
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/zmeel/shellhatch/internal/secret"
)

const (
	ceremonyLifetime = 5 * time.Minute
	// maxCeremonies bounds memory. The rate limit keeps the number far lower.
	maxCeremonies = 512
)

// Purpose says what a passkey is asked for. An answer that was given for one
// purpose is worthless for another.
type Purpose string

// The reasons to ask for a passkey.
const (
	SignIn   Purpose = "sign in"
	Confirm  Purpose = "confirm"
	register Purpose = "register"
	verify   Purpose = "verify"
)

// ceremony is one question to the browser that waits for its answer.
type ceremony struct {
	purpose Purpose
	subject string
	data    webauthn.SessionData
	// record is the passkey that has to answer. For a registration it is the
	// new user handle, still without a credential.
	record  *Record
	started time.Time
}

type ceremonies struct {
	mutex   sync.Mutex
	waiting map[secret.Hash]ceremony
}

func newCeremonies() *ceremonies {
	return &ceremonies{waiting: make(map[secret.Hash]ceremony)}
}

// add remembers a ceremony and returns the ID for the browser's cookie.
func (c *ceremonies) add(added ceremony) string {
	added.started = time.Now()
	id := secret.New()
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.makeRoom()
	c.waiting[secret.HashOf(id)] = added
	return id
}

// take returns a ceremony once. It is gone afterwards, even if the answer turns
// out to be wrong, so that every challenge gets one chance.
func (c *ceremonies) take(id, subject string, purpose Purpose) (ceremony, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	hash := secret.HashOf(id)
	taken, exists := c.waiting[hash]
	delete(c.waiting, hash)
	valid := exists && taken.subject == subject && taken.purpose == purpose &&
		time.Since(taken.started) < ceremonyLifetime
	return taken, valid
}

func (c *ceremonies) makeRoom() {
	var oldest secret.Hash
	var oldestStart time.Time
	for hash, waiting := range c.waiting {
		if time.Since(waiting.started) >= ceremonyLifetime {
			delete(c.waiting, hash)
			continue
		}
		if oldestStart.IsZero() || waiting.started.Before(oldestStart) {
			oldest, oldestStart = hash, waiting.started
		}
	}
	if len(c.waiting) >= maxCeremonies {
		delete(c.waiting, oldest)
	}
}
