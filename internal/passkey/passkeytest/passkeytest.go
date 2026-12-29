// Package passkeytest is a passkey in software, for tests. Its fields can be
// changed to make it misbehave.
package passkeytest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

const (
	idBytes = 16

	flagUserPresent    = 0x01
	flagUserVerified   = 0x04
	flagBackupEligible = 0x08
	flagBackedUp       = 0x10
	flagHasCredential  = 0x40
)

// Passkey answers registration and sign-in requests.
type Passkey struct {
	RPID   string
	Origin string
	// SkipVerification answers without checking who the user is.
	SkipVerification bool
	// Synced marks the passkey as stored in a password manager.
	Synced bool

	key        *ecdsa.PrivateKey
	id         []byte
	userHandle []byte
}

// New creates a synced passkey, such as one in Bitwarden.
func New(t *testing.T, rpID, origin string) *Passkey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, idBytes)
	rand.Read(id)
	return &Passkey{RPID: rpID, Origin: origin, Synced: true, key: key, id: id}
}

// Create answers a registration request.
func (p *Passkey) Create(t *testing.T, options *protocol.CredentialCreation) []byte {
	t.Helper()
	handle, isBytes := options.Response.User.ID.(protocol.URLEncodedBase64)
	if !isBytes {
		t.Fatalf("user ID is a %T", options.Response.User.ID)
	}
	p.userHandle = handle
	authenticatorData := append(p.authenticatorData(flagHasCredential), p.credentialData(t)...)
	attestation := encodeCBOR(t, map[string]any{
		"fmt": "none", "attStmt": map[string]any{}, "authData": authenticatorData,
	})
	return p.answer(t, map[string]any{
		"clientDataJSON":    encode(p.clientData(t, "webauthn.create", options.Response.Challenge)),
		"attestationObject": encode(attestation),
	})
}

// SignIn answers a sign-in request.
func (p *Passkey) SignIn(t *testing.T, options *protocol.CredentialAssertion) []byte {
	t.Helper()
	clientData := p.clientData(t, "webauthn.get", options.Response.Challenge)
	authenticatorData := p.authenticatorData(0)
	clientHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(append([]byte{}, authenticatorData...), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, p.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return p.answer(t, map[string]any{
		"clientDataJSON": encode(clientData), "authenticatorData": encode(authenticatorData),
		"signature": encode(signature), "userHandle": encode(p.userHandle),
	})
}

func (p *Passkey) authenticatorData(extraFlags byte) []byte {
	flags := byte(flagUserPresent) | extraFlags
	if !p.SkipVerification {
		flags |= flagUserVerified
	}
	if p.Synced {
		flags |= flagBackupEligible | flagBackedUp
	}
	hash := sha256.Sum256([]byte(p.RPID))
	// Four zero bytes: synced passkeys do not count their signatures.
	return append(append(hash[:], flags), 0, 0, 0, 0)
}

func (p *Passkey) credentialData(t *testing.T) []byte {
	t.Helper()
	point, err := p.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	// COSE key: EC2, ES256, P-256, and the two coordinates.
	publicKey := encodeCBOR(t, map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
	// 16 zero bytes for the unknown model, then the length of the ID.
	data := binary.BigEndian.AppendUint16(make([]byte, 16), idBytes)
	return append(append(data, p.id...), publicKey...)
}

func (p *Passkey) clientData(t *testing.T, kind string, challenge protocol.URLEncodedBase64) []byte {
	t.Helper()
	return encodeJSON(t, map[string]any{"type": kind, "challenge": encode(challenge), "origin": p.Origin})
}

func (p *Passkey) answer(t *testing.T, response map[string]any) []byte {
	t.Helper()
	return encodeJSON(t, map[string]any{
		"id": encode(p.id), "rawId": encode(p.id), "type": "public-key", "response": response,
		"clientExtensionResults": map[string]any{"credProps": map[string]any{"rk": true}},
	})
}

func encode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func encodeJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func encodeCBOR(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := webauthncbor.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
