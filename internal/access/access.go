// Package access verifies the token that Cloudflare Access adds to every
// request. It is the first of the three login steps.
package access

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// Header carries the token. The CF_Authorization cookie holds the same token,
// but a browser would send that along without Cloudflare being involved.
const Header = "Cf-Access-Jwt-Assertion"

var (
	// ErrDenied means that the request did not come through Access as the user.
	ErrDenied = errors.New("access denied")
	// ErrUnavailable means that Cloudflare's signing keys could not be fetched.
	ErrUnavailable = errors.New("cannot fetch the signing keys of Cloudflare Access")
)

// Identity is who Access says is making the request, and until when.
type Identity struct {
	Subject string
	Expiry  time.Time
}

// Settings says which tokens to accept.
type Settings struct {
	TeamDomain string
	Audience   string
	Email      string
}

// Verifier checks tokens. Create it with NewVerifier.
type Verifier struct {
	tokens *oidc.IDTokenVerifier
	keys   *limitedKeys
	email  string
}

// NewVerifier prepares verification against the team's published signing keys.
func NewVerifier(settings Settings, transport http.RoundTripper) *Verifier {
	keys := newLimitedKeys(settings.TeamDomain+"/cdn-cgi/access/certs", transport)
	tokens := oidc.NewVerifier(settings.TeamDomain, keys, &oidc.Config{
		ClientID:             settings.Audience,
		SupportedSigningAlgs: []string{oidc.RS256},
	})
	return &Verifier{tokens: tokens, keys: keys, email: settings.Email}
}

// Verify accepts exactly one valid token that belongs to the configured user.
func (v *Verifier) Verify(ctx context.Context, header http.Header) (Identity, error) {
	values := header.Values(Header)
	if len(values) != 1 {
		return Identity{}, fmt.Errorf("%w: found %d tokens instead of one", ErrDenied, len(values))
	}
	token, err := v.tokens.Verify(ctx, values[0])
	if err != nil {
		return Identity{}, v.explain(err)
	}
	if err := v.checkUser(token); err != nil {
		return Identity{}, err
	}
	return Identity{Subject: token.Subject, Expiry: token.Expiry}, nil
}

func (v *Verifier) explain(cause error) error {
	if v.keys.unavailable() {
		return fmt.Errorf("%w: %w", ErrUnavailable, cause)
	}
	return fmt.Errorf("%w: %w", ErrDenied, cause)
}

// checkUser refuses service tokens and organisation-wide tokens. Those are
// validly signed too, but do not stand for the user of this application.
func (v *Verifier) checkUser(token *oidc.IDToken) error {
	var claims struct {
		Type  string `json:"type"`
		Email string `json:"email"`
	}
	if err := token.Claims(&claims); err != nil {
		return fmt.Errorf("%w: unreadable claims: %w", ErrDenied, err)
	}
	if claims.Type != "app" || token.Subject == "" {
		return fmt.Errorf("%w: not a user token for an application", ErrDenied)
	}
	if !strings.EqualFold(claims.Email, v.email) {
		return fmt.Errorf("%w: token belongs to another user", ErrDenied)
	}
	return nil
}
