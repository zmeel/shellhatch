// Package accesstest plays the part of Cloudflare Access in tests, with its own
// signing keys. The real verification code runs unchanged.
package accesstest

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zmeel/shellhatch/internal/access"
)

// Settings that the tokens from Claims fulfil.
var Settings = access.Settings{
	TeamDomain: "https://team.cloudflareaccess.com",
	Audience:   "test-audience",
	Email:      "me@example.com",
}

// Subject is the user ID in the tokens from Claims.
const Subject = "test-user"

// Team signs tokens and publishes its keys through RoundTrip.
type Team struct {
	mutex   sync.Mutex
	key     *rsa.PrivateKey
	keyID   string
	down    bool
	fetches int
}

// NewTeam creates a team with a fresh signing key.
func NewTeam(t *testing.T) *Team {
	t.Helper()
	team := &Team{}
	team.Rotate(t, "key-1")
	return team
}

// Rotate replaces the signing key.
func (team *Team) Rotate(t *testing.T, keyID string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	team.mutex.Lock()
	defer team.mutex.Unlock()
	team.key, team.keyID = key, keyID
}

// SetDown makes the keys unreachable, or reachable again.
func (team *Team) SetDown(down bool) {
	team.mutex.Lock()
	defer team.mutex.Unlock()
	team.down = down
}

// Fetches counts how often the keys were requested.
func (team *Team) Fetches() int {
	team.mutex.Lock()
	defer team.mutex.Unlock()
	return team.fetches
}

// RoundTrip answers the request for the signing keys without a network.
func (team *Team) RoundTrip(request *http.Request) (*http.Response, error) {
	team.mutex.Lock()
	defer team.mutex.Unlock()
	team.fetches++
	if team.down {
		return nil, errors.New("test: keys are unreachable")
	}
	public := jose.JSONWebKey{Key: team.key.Public(), KeyID: team.keyID, Algorithm: "RS256", Use: "sig"}
	body, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{public}})
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(bytes.NewReader(body)), Request: request,
	}, nil
}

// Claims returns valid claims, which a test can then spoil.
func Claims() map[string]any {
	now := time.Now()
	return map[string]any{
		"iss": Settings.TeamDomain, "aud": []string{Settings.Audience}, "sub": Subject,
		"email": Settings.Email, "type": "app",
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
}

// Token signs claims the way Access does.
func (team *Team) Token(t *testing.T, claims map[string]any) string {
	t.Helper()
	team.mutex.Lock()
	defer team.mutex.Unlock()
	return Sign(t, jose.RS256, jose.JSONWebKey{Key: team.key, KeyID: team.keyID}, claims)
}

// Sign makes a token with any algorithm and key.
func Sign(t *testing.T, algorithm jose.SignatureAlgorithm, key any, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	token, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}
