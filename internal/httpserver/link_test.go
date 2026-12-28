package httpserver

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/session"
)

// linkFor creates a link of which only the earlier login steps matter.
func linkFor(limits session.Limits, accessLifetime time.Duration) (*link, *session.Manager) {
	sessions := session.NewManager(limits)
	_, created := sessions.Create("me")
	identity := access.Identity{Subject: "me", Expiry: time.Now().Add(accessLifetime)}
	return &link{caller: &caller{identity: identity, session: created}}, sessions
}

func longLimits() session.Limits {
	return session.Limits{Idle: 24 * time.Hour, Absolute: 24 * time.Hour, Lease: 24 * time.Hour}
}

func expectExpiry(t *testing.T, what string, tested *link, want error, wantAfter time.Duration) {
	t.Helper()
	started := time.Now()
	err := tested.waitForExpiry(t.Context())
	if passed := time.Since(started); !errors.Is(err, want) || passed != wantAfter {
		t.Errorf("%s: ended after %v with %v, want %v with %v", what, passed, err, wantAfter, want)
	}
}

// V-07: the WebSocket ends with whichever login step expires first.
func TestLinkExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tested, sessions := linkFor(longLimits(), time.Hour)
		expectExpiry(t, "Access token", tested, errAccessExpired, time.Hour)
		sessions.EndAll()

		limits := longLimits()
		limits.Idle = 30 * time.Minute
		tested, _ = linkFor(limits, 24*time.Hour)
		expectExpiry(t, "idle session", tested, errSignedOut, 30*time.Minute)

		limits = longLimits()
		limits.Lease = 3 * time.Minute
		tested, sessions = linkFor(limits, 24*time.Hour)
		expectExpiry(t, "no heartbeats", tested, errLeaseExpired, 3*time.Minute)
		sessions.EndAll()
		expectExpiry(t, "logout", tested, errSignedOut, 0)
	})
}
