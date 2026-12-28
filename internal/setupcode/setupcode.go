// Package setupcode manages the one-time code that allows someone to register
// a passkey. A code can only be created on the server itself.
package setupcode

import (
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/zmeel/shellhatch/internal/ratelimit"
	"github.com/zmeel/shellhatch/internal/secret"
)

// Lifetime is how long a code works, and also the ticket it is exchanged for.
const Lifetime = 15 * time.Minute

const (
	wrongBurst    = 10
	wrongInterval = 6 * time.Second
)

var (
	// ErrInvalid covers wrong, used, expired and absent codes alike, so that the
	// answer tells an attacker nothing.
	ErrInvalid = errors.New("setup code is not valid")
	// ErrTooMany means that this client tried too many wrong codes.
	ErrTooMany = errors.New("too many wrong setup codes")
)

// Codes holds at most one code or ticket, as a hash and in memory only.
type Codes struct {
	wrong *ratelimit.Limiter

	mutex  sync.Mutex
	expiry time.Time
	code   *secret.Hash
	ticket *secret.Hash
}

// New creates an empty holder. Nothing can be set up until Issue is called.
func New() *Codes {
	return &Codes{wrong: ratelimit.New(wrongBurst, wrongInterval)}
}

// Issue creates a code and cancels an earlier code or ticket.
func (c *Codes) Issue() string {
	code := rand.Text()
	hash := secret.HashOf(code)
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.code, c.ticket, c.expiry = &hash, nil, time.Now().Add(Lifetime)
	return inGroups(code)
}

// Redeem exchanges a code for a ticket that belongs to one browser. When the
// client has to wait first, it returns ErrTooMany and how long.
func (c *Codes) Redeem(code, client string) (ticket string, wait time.Duration, err error) {
	if wait, allowed := c.wrong.Take(client); !allowed {
		return "", wait, ErrTooMany
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if !c.live(c.code, normalize(code)) {
		return "", 0, ErrInvalid
	}
	c.wrong.GiveBack(client)
	ticket = secret.New()
	hash := secret.HashOf(ticket)
	c.code, c.ticket = nil, &hash
	return ticket, 0, nil
}

// Check reports whether the ticket still allows setting up a passkey.
func (c *Codes) Check(ticket string) bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.live(c.ticket, ticket)
}

// Finish makes the ticket worthless.
func (c *Codes) Finish() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.ticket = nil
}

func (c *Codes) live(hash *secret.Hash, value string) bool {
	return hash != nil && time.Now().Before(c.expiry) && hash.Matches(value)
}

// inGroups makes the code easier to read and to type over.
func inGroups(code string) string {
	var grouped strings.Builder
	for index, letter := range code {
		if index > 0 && index%4 == 0 {
			grouped.WriteByte('-')
		}
		grouped.WriteRune(letter)
	}
	return grouped.String()
}

func normalize(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
}
