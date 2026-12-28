package access_test

import (
	"encoding/base64"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/access/accesstest"
)

func headerWith(tokens ...string) http.Header {
	return http.Header{access.Header: tokens}
}

func verify(t *testing.T, team *accesstest.Team, tokens ...string) error {
	t.Helper()
	verifier := access.NewVerifier(accesstest.Settings, team)
	_, err := verifier.Verify(t.Context(), headerWith(tokens...))
	return err
}

func TestValidTokenIsAccepted(t *testing.T) {
	team := accesstest.NewTeam(t)
	verifier := access.NewVerifier(accesstest.Settings, team)
	identity, err := verifier.Verify(t.Context(), headerWith(team.Token(t, accesstest.Claims())))
	if err != nil {
		t.Fatal(err)
	}
	if identity.Subject != accesstest.Subject || time.Until(identity.Expiry) < 50*time.Minute {
		t.Errorf("identity = %+v", identity)
	}
}

func TestEmailComparisonIgnoresCase(t *testing.T) {
	team := accesstest.NewTeam(t)
	claims := accesstest.Claims()
	claims["email"] = "Me@Example.com"
	if err := verify(t, team, team.Token(t, claims)); err != nil {
		t.Error(err)
	}
}

var refusedClaims = map[string]struct {
	claim string
	value any
}{
	"wrong issuer":   {"iss", "https://other.cloudflareaccess.com"},
	"wrong audience": {"aud", []string{"other"}},
	"no audience":    {"aud", nil},
	"expired":        {"exp", time.Now().Add(-time.Second).Unix()},
	"no expiry":      {"exp", nil},
	"not yet valid":  {"nbf", time.Now().Add(time.Hour).Unix()},
	"org token":      {"type", "org"},
	"no type":        {"type", nil},
	"no email":       {"email", nil},
	"empty email":    {"email", ""},
	"other email":    {"email", "you@example.com"},
	"service token":  {"sub", ""},
}

// V-01: a valid signature alone is never enough.
func TestWrongClaimsAreDenied(t *testing.T) {
	team := accesstest.NewTeam(t)
	for name, test := range refusedClaims {
		claims := accesstest.Claims()
		claims[test.claim] = test.value
		if test.value == nil {
			delete(claims, test.claim)
		}
		if err := verify(t, team, team.Token(t, claims)); !errors.Is(err, access.ErrDenied) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func unsignedToken(t *testing.T, signed string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	parsed, err := jose.ParseSignedCompact(signed, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	return header + "." + base64.RawURLEncoding.EncodeToString(parsed.UnsafePayloadWithoutVerification()) + "."
}

// V-01: forged signatures and other algorithms.
func TestForgedTokensAreDenied(t *testing.T) {
	team, stranger := accesstest.NewTeam(t), accesstest.NewTeam(t)
	valid := team.Token(t, accesstest.Claims())
	forged := map[string]string{
		"signed by a stranger": stranger.Token(t, accesstest.Claims()),
		"no signature":         unsignedToken(t, valid),
		"HS256":                accesstest.Sign(t, jose.HS256, make([]byte, 32), accesstest.Claims()),
		"changed signature":    valid[:len(valid)-8] + "AAAAAAAA",
		"not a token":          "junk",
		"empty":                "",
	}
	for name, token := range forged {
		if err := verify(t, team, token); !errors.Is(err, access.ErrDenied) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

// V-01: no token, or more than one.
func TestExactlyOneTokenIsRequired(t *testing.T) {
	team := accesstest.NewTeam(t)
	valid := team.Token(t, accesstest.Claims())
	if err := verify(t, team); !errors.Is(err, access.ErrDenied) {
		t.Errorf("no token: error = %v", err)
	}
	if err := verify(t, team, valid, valid); !errors.Is(err, access.ErrDenied) {
		t.Errorf("two tokens: error = %v", err)
	}
}

// V-02: without keys, everything is refused.
func TestUnreachableKeysAreReported(t *testing.T) {
	team := accesstest.NewTeam(t)
	team.SetDown(true)
	if err := verify(t, team, team.Token(t, accesstest.Claims())); !errors.Is(err, access.ErrUnavailable) {
		t.Errorf("error = %v", err)
	}
}

type rotatingTeam struct {
	*accesstest.Team
	verifier *access.Verifier
}

func (r rotatingTeam) check(t *testing.T) error {
	t.Helper()
	_, err := r.verifier.Verify(t.Context(), headerWith(r.Token(t, accesstest.Claims())))
	return err
}

func newRotatingTeam(t *testing.T) rotatingTeam {
	t.Helper()
	team := accesstest.NewTeam(t)
	rotating := rotatingTeam{team, access.NewVerifier(accesstest.Settings, team)}
	if err := rotating.check(t); err != nil {
		t.Fatal(err)
	}
	team.Rotate(t, "key-2")
	return rotating
}

// V-02: junk tokens cannot cause endless requests.
func TestKeyFetchesAreLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		team := newRotatingTeam(t)
		for range 20 {
			if err := team.check(t); !errors.Is(err, access.ErrDenied) {
				t.Fatalf("error = %v", err)
			}
		}
		if team.Fetches() != 1 {
			t.Errorf("fetched %d times", team.Fetches())
		}
	})
}

// V-02: a new signing key is picked up without a restart.
func TestKeyRotation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		team := newRotatingTeam(t)
		time.Sleep(31 * time.Second)
		if err := team.check(t); err != nil {
			t.Error(err)
		}
	})
}
