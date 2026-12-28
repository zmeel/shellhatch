package httpserver

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/access/accesstest"
	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/session"
	"github.com/zmeel/shellhatch/internal/setupcode"
)

const testOrigin = "https://shell.example.com"

type fixture struct {
	*Server
	team   *accesstest.Team
	log    *bytes.Buffer
	closed int
}

func testFrontend() fstest.MapFS {
	return fstest.MapFS{
		"login.html":      {Data: []byte("login page")},
		"setup.html":      {Data: []byte("setup page")},
		"terminal.html":   {Data: []byte("terminal page {{.StyleNonce}}")},
		"public/login.js": {Data: []byte("public script")},
		"app/terminal.js": {Data: []byte("private script")},
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	created := &fixture{team: accesstest.NewTeam(t), log: &bytes.Buffer{}}
	limits := session.Limits{Idle: 30 * time.Minute, Absolute: 12 * time.Hour, Lease: 3 * time.Minute}
	created.Server = New(Dependencies{
		Origin: testOrigin, Host: "shell.example.com",
		Access:   access.NewVerifier(accesstest.Settings, created.team),
		Sessions: session.NewManager(limits), Log: audit.New(created.log), Frontend: testFrontend(),
		Passkeys: testPasskeys(t), Codes: setupcode.New(),
		CloseTerminals: func() { created.closed++ },
	})
	return created
}

func testPasskeys(t *testing.T) *passkey.Service {
	t.Helper()
	store, err := passkey.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service, err := passkey.NewService("shell.example.com", testOrigin, store)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

type change func(*http.Request)

func withHeader(name, value string) change {
	return func(request *http.Request) { request.Header.Set(name, value) }
}

func withBody(body []byte) change {
	return func(request *http.Request) { request.Body = io.NopCloser(bytes.NewReader(body)) }
}

func withoutHeader(name string) change {
	return func(request *http.Request) { request.Header.Del(name) }
}

func (f *fixture) withSession(subject string) change {
	id, _ := f.Sessions.Create(subject)
	return withHeader("Cookie", sessionCookie+"="+id)
}

// send makes a request that is valid, except for the given changes.
func (f *fixture) send(t *testing.T, method, path string, changes ...change) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, testOrigin+path, strings.NewReader("{}"))
	request.Header.Set(access.Header, f.team.Token(t, accesstest.Claims()))
	request.Header.Set("Origin", testOrigin)
	request.Header.Set("Cf-Connecting-Ip", "203.0.113.7")
	for _, apply := range changes {
		apply(request)
	}
	recorder := httptest.NewRecorder()
	f.ServeHTTP(recorder, request)
	return recorder
}

func examplePath(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = strings.ReplaceAll(path, "{$}", "")
	return method, strings.ReplaceAll(path, "{file}", "terminal.js")
}

func expectStatus(t *testing.T, what string, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Errorf("%s: status %d, want %d (%s)", what, response.Code, want, response.Body)
	}
}

// V-01: no route works without a valid Access token, not even with a session.
func TestEveryRouteNeedsAccess(t *testing.T) {
	server := newFixture(t)
	signedIn := server.withSession(accesstest.Subject)
	for _, route := range server.routes {
		method, path := examplePath(route.pattern)
		response := server.send(t, method, path, signedIn, withoutHeader(access.Header))
		expectStatus(t, route.pattern, response, http.StatusForbidden)
		response = server.send(t, method, path, signedIn, withHeader(access.Header, "junk"))
		expectStatus(t, route.pattern+" with junk", response, http.StatusForbidden)
	}
	expectStatus(t, "unknown path", server.send(t, "GET", "/nothing", withoutHeader(access.Header)), http.StatusForbidden)
}

// V-02: no keys means no service.
func TestUnavailableKeysRefuseEverything(t *testing.T) {
	server := newFixture(t)
	server.team.SetDown(true)
	expectStatus(t, "login page", server.send(t, "GET", "/login"), http.StatusServiceUnavailable)
}

var publicRoutes = map[string]bool{
	"GET /login": true, "GET /setup": true, "GET /assets/public/{file}": true, "GET /api/session": true,
	"POST /api/login/begin": true, "POST /api/login/finish": true, "POST /api/setup/redeem": true,
	"POST /api/setup/create/begin": true, "POST /api/setup/create/finish": true,
	"POST /api/setup/verify/begin": true, "POST /api/setup/verify/finish": true,
}

// V-04: everything outside the short public list needs a session. Making a
// route public requires a change here too.
func TestPrivateRoutesNeedSession(t *testing.T) {
	server := newFixture(t)
	for _, route := range server.routes {
		if route.public != publicRoutes[route.pattern] {
			t.Errorf("%s: public = %v", route.pattern, route.public)
		}
		if route.public {
			continue
		}
		method, path := examplePath(route.pattern)
		want := http.StatusUnauthorized
		if path == "/" {
			want = http.StatusSeeOther
		}
		expectStatus(t, route.pattern, server.send(t, method, path), want)
		other := server.withSession("another user")
		expectStatus(t, route.pattern+" as another user", server.send(t, method, path, other), want)
	}
}

// V-15: state changes need exactly our own origin.
func TestStateChangesNeedOrigin(t *testing.T) {
	server := newFixture(t)
	foreign := []change{
		withoutHeader("Origin"), withHeader("Origin", "null"), withHeader("Origin", "https://evil.example"),
		withHeader("Origin", testOrigin+".evil.example"), withHeader("Origin", "http://shell.example.com"),
	}
	for _, route := range server.routes {
		if !changesState(route.pattern) {
			continue
		}
		method, path := examplePath(route.pattern)
		for number, change := range foreign {
			client := withHeader("Cf-Connecting-Ip", "2001:db8::"+string(rune('a'+number)))
			response := server.send(t, method, path, server.withSession(accesstest.Subject), client, change)
			expectStatus(t, route.pattern, response, http.StatusForbidden)
		}
	}
}
