package httpserver

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/access/accesstest"
	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/session"
	"github.com/zmeel/shellhatch/internal/setupcode"
	"github.com/zmeel/shellhatch/internal/sshlogin"
	"github.com/zmeel/shellhatch/internal/sshlogin/sshtest"
	"github.com/zmeel/shellhatch/internal/terminal"
)

const (
	testOrigin   = "https://shell.example.com"
	maxTerminals = 3
)

// safeBuffer can be written by the server while a test reads it.
type safeBuffer struct {
	mutex   sync.Mutex
	content strings.Builder
}

func (b *safeBuffer) Write(data []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.content.Write(data)
}

func (b *safeBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.content.String()
}

type fixture struct {
	*Server
	team     *accesstest.Team
	log      *safeBuffer
	shellBox *sshtest.Server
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
	created := &fixture{team: accesstest.NewTeam(t), log: &safeBuffer{}, shellBox: sshtest.Start(t)}
	log := audit.New(created.log)
	login := sshlogin.New(sshlogin.Target{Address: created.shellBox.Address, HostKey: created.shellBox.HostKey})
	limits := session.Limits{Idle: 30 * time.Minute, Absolute: 12 * time.Hour, Lease: 3 * time.Minute}
	created.Server = New(Dependencies{
		Origin: testOrigin, Host: "shell.example.com", Log: log, Frontend: testFrontend(),
		Access:   access.NewVerifier(accesstest.Settings, created.team),
		Sessions: session.NewManager(limits), Passkeys: testPasskeys(t), Codes: setupcode.New(),
		Terminals: terminal.NewManager(login.Opener(log), maxTerminals, time.Minute),
	})
	t.Cleanup(created.endEverything)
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

func expectError(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: error = %v, want %v", what, got, want)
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
