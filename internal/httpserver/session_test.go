package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zmeel/shellhatch/internal/access/accesstest"
)

const expectedPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; " +
	"connect-src 'self' wss://shell.example.com; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

var expectedHeaders = map[string]string{
	"Content-Security-Policy": expectedPolicy,
	"Cache-Control":           "no-store", "X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff",
	"Referrer-Policy": "no-referrer", "Cross-Origin-Opener-Policy": "same-origin",
}

// V-16: refusals and successes carry the same protection.
func TestSecurityHeaders(t *testing.T) {
	server := newFixture(t)
	responses := []*httptest.ResponseRecorder{
		server.send(t, "GET", "/login"),
		server.send(t, "GET", "/nothing"),
		server.send(t, "GET", "/login", withoutHeader("Cf-Access-Jwt-Assertion")),
	}
	for _, response := range responses {
		for name, want := range expectedHeaders {
			if got := response.Header().Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
	}
}

// V-16: the terminal page gets a new style nonce every time, and scripts none.
func TestTerminalPageNonce(t *testing.T) {
	server := newFixture(t)
	signedIn := server.withSession(accesstest.Subject)
	first, second := server.send(t, "GET", "/", signedIn), server.send(t, "GET", "/", signedIn)
	nonce := strings.TrimPrefix(first.Body.String(), "terminal page ")
	policy := first.Header().Get("Content-Security-Policy")
	if len(nonce) < 40 || !strings.Contains(policy, "style-src 'self' 'nonce-"+nonce+"';") {
		t.Errorf("nonce %q, policy %s", nonce, policy)
	}
	if !strings.Contains(policy, "script-src 'self';") || strings.Contains(policy, "unsafe") {
		t.Errorf("policy %s", policy)
	}
	if first.Body.String() == second.Body.String() {
		t.Error("the nonce is reused")
	}
}

func TestSignedInPagesAndAssets(t *testing.T) {
	server := newFixture(t)
	signedIn := server.withSession(accesstest.Subject)
	expectStatus(t, "session check", server.send(t, "GET", "/api/session", signedIn), http.StatusNoContent)
	expectStatus(t, "session check without session", server.send(t, "GET", "/api/session"), http.StatusUnauthorized)
	expectStatus(t, "app script", server.send(t, "GET", "/assets/app/terminal.js", signedIn), http.StatusOK)
	expectStatus(t, "private file on public route",
		server.send(t, "GET", "/assets/public/..%2Fapp%2Fterminal.js"), http.StatusNotFound)
	expectStatus(t, "heartbeat", server.send(t, "POST", "/api/heartbeat", signedIn), http.StatusNoContent)
}

// V-06: the cookie has every protection a browser offers.
func TestSessionCookie(t *testing.T) {
	server := newFixture(t)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
	caller := &caller{}
	server.startSession(recorder, request.WithContext(withCaller(request.Context(), caller)))
	cookie := recorder.Header().Get("Set-Cookie")
	for _, part := range []string{"__Host-shellhatch-session=", "Path=/", "Secure", "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(cookie, part) {
			t.Errorf("cookie %q lacks %s", cookie, part)
		}
	}
	if strings.Contains(cookie, "Domain") {
		t.Error("cookie is shared with other hosts")
	}
}

// V-09: logout ends all sessions, not only this one, and closes the terminals.
func TestLogout(t *testing.T) {
	server := newFixture(t)
	here, elsewhere := server.withSession(accesstest.Subject), server.withSession(accesstest.Subject)
	response := server.send(t, "POST", "/api/logout", here)
	expectStatus(t, "logout", response, http.StatusNoContent)
	if !strings.Contains(response.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Error("the cookie was not removed")
	}
	expectStatus(t, "this session", server.send(t, "GET", "/api/session", here), http.StatusUnauthorized)
	expectStatus(t, "other session", server.send(t, "GET", "/api/session", elsewhere), http.StatusUnauthorized)
	if len(server.loggedOut) != 1 || server.loggedOut[0] != accesstest.Subject {
		t.Errorf("terminals closed for %v", server.loggedOut)
	}
}

// V-11: too many requests are refused per client address.
func TestAttemptsAreLimited(t *testing.T) {
	server := newFixture(t)
	signedIn := server.withSession(accesstest.Subject)
	for range attemptBurst + 5 {
		server.send(t, "POST", "/api/heartbeat", signedIn)
	}
	refused := server.send(t, "POST", "/api/heartbeat", signedIn)
	expectStatus(t, "after many requests", refused, http.StatusTooManyRequests)
	if refused.Header().Get("Retry-After") == "" {
		t.Error("the client is not told how long to wait")
	}
	elsewhere := server.send(t, "POST", "/api/heartbeat", signedIn, withHeader("Cf-Connecting-Ip", "198.51.100.9"))
	expectStatus(t, "from another address", elsewhere, http.StatusNoContent)
}

// V-20: refused requests leave a trace, without the token.
func TestRefusalIsLoggedWithoutToken(t *testing.T) {
	server := newFixture(t)
	claims := accesstest.Claims()
	claims["email"] = "stranger@example.com"
	token := server.team.Token(t, claims)
	server.send(t, "GET", "/login", withHeader("Cf-Access-Jwt-Assertion", token))
	logged := server.log.String()
	if !strings.Contains(logged, "access_denied") || strings.Contains(logged, token) {
		t.Errorf("log: %s", logged)
	}
}
