package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"

	"github.com/zmeel/shellhatch/internal/access/accesstest"
	"github.com/zmeel/shellhatch/internal/passkey/passkeytest"
	"github.com/zmeel/shellhatch/internal/terminal"
)

// browser keeps cookies between requests, like a real one.
type browser struct {
	*fixture
	cookies map[string]string
}

func (f *fixture) newBrowser() *browser {
	return &browser{fixture: f, cookies: make(map[string]string)}
}

func (b *browser) post(t *testing.T, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var pairs []string
	for name, value := range b.cookies {
		pairs = append(pairs, name+"="+value)
	}
	response := b.send(t, "POST", path, withBody(body), withHeader("Cookie", strings.Join(pairs, "; ")))
	for _, cookie := range response.Result().Cookies() {
		b.cookies[cookie.Name] = cookie.Value
	}
	return response
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) *T {
	t.Helper()
	expectStatus(t, "question", response, http.StatusOK)
	var decoded T
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return &decoded
}

func (b *browser) signIn(t *testing.T, step string, key *passkeytest.Passkey) *httptest.ResponseRecorder {
	t.Helper()
	question := decode[protocol.CredentialAssertion](t, b.post(t, "/api/"+step+"/begin", nil))
	return b.post(t, "/api/"+step+"/finish", key.SignIn(t, question))
}

func (b *browser) redeem(t *testing.T, code string) *httptest.ResponseRecorder {
	t.Helper()
	return b.post(t, "/api/setup/redeem", []byte(`{"code":"`+code+`"}`))
}

func (b *browser) create(t *testing.T) *passkeytest.Passkey {
	t.Helper()
	key := passkeytest.New(t, "shell.example.com", testOrigin)
	response := b.post(t, "/api/setup/create/begin", nil)
	expectStatus(t, "create", response, http.StatusOK)
	question := decodeCreation(t, response)
	expectStatus(t, "created", b.post(t, "/api/setup/create/finish", key.Create(t, question)), http.StatusNoContent)
	return key
}

// decodeCreation also converts the user ID, which JSON leaves as text.
func decodeCreation(t *testing.T, response *httptest.ResponseRecorder) *protocol.CredentialCreation {
	t.Helper()
	question := decode[protocol.CredentialCreation](t, response)
	text, isText := question.Response.User.ID.(string)
	if !isText {
		t.Fatalf("user ID is a %T", question.Response.User.ID)
	}
	var handle protocol.URLEncodedBase64
	if err := handle.UnmarshalJSON([]byte(`"` + text + `"`)); err != nil {
		t.Fatal(err)
	}
	question.Response.User.ID = handle
	return question
}

func (b *browser) setUp(t *testing.T) *passkeytest.Passkey {
	t.Helper()
	expectStatus(t, "redeem", b.redeem(t, b.Codes.Issue()), http.StatusNoContent)
	key := b.create(t)
	expectStatus(t, "verify", b.signIn(t, "setup/verify", key), http.StatusOK)
	return key
}

func (b *browser) expectSignedIn(t *testing.T, what string, want bool) {
	t.Helper()
	_, found := b.Sessions.Find(b.cookies[sessionCookie], accesstest.Subject)
	if found != want {
		t.Errorf("%s: signed in = %v, want %v", what, found, want)
	}
}

// V-06: signing in gives a new session ID and a ticket outside the cookies.
func TestSetupAndSignIn(t *testing.T) {
	pc := newFixture(t).newBrowser()
	key := pc.setUp(t)
	pc.expectSignedIn(t, "after setup", true)
	before := pc.cookies[sessionCookie]
	response := pc.signIn(t, "login", key)
	if pc.cookies[sessionCookie] == before {
		t.Error("the session ID did not change")
	}
	ticket := (*decode[map[string]string](t, response))["ticket"]
	if ticket == "" || strings.Contains(response.Header().Get("Set-Cookie"), ticket) {
		t.Errorf("ticket %q", ticket)
	}
	expectStatus(t, "confirm", pc.signIn(t, "confirm", key), http.StatusOK)
}

// V-12: recovery ends every session of the old passkey.
func TestRecoveryEndsSessions(t *testing.T) {
	server := newFixture(t)
	thief, me := server.newBrowser(), server.newBrowser()
	oldKey := thief.setUp(t)
	opened, err := server.Terminals.Open(accesstest.Subject, "client", validSize(80, 24))
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, "redeem", me.redeem(t, server.Codes.Issue()), http.StatusNoContent)
	newKey := me.create(t)
	thief.expectSignedIn(t, "before verification", true)
	expectStatus(t, "verify", me.signIn(t, "setup/verify", newKey), http.StatusOK)
	thief.expectSignedIn(t, "after verification", false)
	me.expectSignedIn(t, "new passkey", true)
	expectError(t, "terminal of the thief", opened.Ended(), terminal.ErrClosed)
	expectStatus(t, "old passkey", thief.signIn(t, "login", oldKey), http.StatusForbidden)
}

// V-10: nothing can be set up without a code, or from another browser.
func TestSetupNeedsTicket(t *testing.T) {
	server := newFixture(t)
	me, stranger := server.newBrowser(), server.newBrowser()
	expectStatus(t, "wrong code", stranger.redeem(t, "wrong"), http.StatusForbidden)
	expectStatus(t, "redeem", me.redeem(t, server.Codes.Issue()), http.StatusNoContent)
	for _, step := range []string{"create/begin", "create/finish", "verify/begin", "verify/finish"} {
		expectStatus(t, step, stranger.post(t, "/api/setup/"+step, nil), http.StatusForbidden)
	}
	me.create(t)
	expectStatus(t, "verified", me.post(t, "/api/setup/verify/begin", nil), http.StatusOK)
	server.Codes.Issue()
	expectStatus(t, "cancelled setup", me.post(t, "/api/setup/verify/begin", nil), http.StatusForbidden)
}

// V-05: refused sign-ins give no session and are logged.
func TestRefusedSignIn(t *testing.T) {
	server := newFixture(t)
	stranger := server.newBrowser()
	expectStatus(t, "no passkey yet", stranger.post(t, "/api/login/begin", nil), http.StatusConflict)
	server.newBrowser().setUp(t)
	wrongKey := passkeytest.New(t, "shell.example.com", testOrigin)
	expectStatus(t, "wrong passkey", stranger.signIn(t, "login", wrongKey), http.StatusForbidden)
	stranger.expectSignedIn(t, "wrong passkey", false)
	expectStatus(t, "oversized", stranger.post(t, "/api/login/finish", make([]byte, maxRequestBytes+1)), http.StatusBadRequest)
	if !strings.Contains(server.log.String(), `"passkey_login","result":"failure"`) {
		t.Errorf("log: %s", server.log)
	}
}

// V-20: neither codes, tickets nor cookies reach the log.
func TestSetupSecretsAreNotLogged(t *testing.T) {
	server := newFixture(t)
	pc := server.newBrowser()
	code := server.Codes.Issue()
	pc.redeem(t, code)
	secrets := []string{code, pc.cookies[setupCookie]}
	key := pc.create(t)
	ticket := *decode[map[string]string](t, pc.signIn(t, "setup/verify", key))
	secrets = append(secrets, ticket["ticket"], pc.cookies[sessionCookie])
	for _, secret := range secrets {
		if secret == "" || strings.Contains(server.log.String(), secret) {
			t.Errorf("secret %q is empty or in the log", secret)
		}
	}
}
