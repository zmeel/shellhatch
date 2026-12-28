// Package httpserver is the only way in from the web. Every request passes the
// same checks in the same order: Access token, rate limit, origin, session.
package httpserver

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/ratelimit"
	"github.com/zmeel/shellhatch/internal/session"
	"github.com/zmeel/shellhatch/internal/setupcode"
	"github.com/zmeel/shellhatch/internal/terminal"
)

const (
	// Enough for normal use, including a burst of reconnecting tabs.
	attemptBurst    = 30
	attemptInterval = 2 * time.Second
	// The log needs a trace of refused requests, not a copy of each.
	refusalLogBurst    = 10
	refusalLogInterval = time.Minute
)

// AccessVerifier checks the token of Cloudflare Access.
type AccessVerifier interface {
	Verify(ctx context.Context, header http.Header) (access.Identity, error)
}

// Dependencies is everything the server needs.
type Dependencies struct {
	Origin   string
	Host     string
	Access   AccessVerifier
	Sessions *session.Manager
	Passkeys *passkey.Service
	Codes    *setupcode.Codes
	Log      *audit.Log
	Frontend fs.FS
	// Terminals is everything that is open in the shell box.
	Terminals *terminal.Manager
}

// Server handles all web requests.
type Server struct {
	Dependencies

	mux         *http.ServeMux
	routes      []route
	attempts    *ratelimit.Limiter
	refusalLogs *ratelimit.Limiter
}

type route struct {
	pattern string
	public  bool
}

// New creates the server with all its routes.
func New(dependencies Dependencies) *Server {
	server := &Server{
		Dependencies: dependencies,
		mux:          http.NewServeMux(),
		attempts:     ratelimit.New(attemptBurst, attemptInterval),
		refusalLogs:  ratelimit.New(refusalLogBurst, refusalLogInterval),
	}
	server.addPages()
	server.addSessionRoutes()
	server.addPasskeyRoutes()
	server.addSetupRoutes()
	server.addTerminalRoutes()
	return server
}

// ServeHTTP verifies the Access token before anything else can happen. Because
// this wraps the whole router, no route can be added without the check.
func (s *Server) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	setSecurityHeaders(response.Header(), s.Host)
	identity, err := s.Access.Verify(request.Context(), request.Header)
	if err != nil {
		s.refuseAccess(response, request, err)
		return
	}
	caller := &caller{identity: identity, client: clientAddress(request)}
	s.mux.ServeHTTP(response, request.WithContext(withCaller(request.Context(), caller)))
}

// public adds a route that works before the passkey login. Keep this list short.
func (s *Server) public(pattern string, handler http.HandlerFunc) {
	s.add(route{pattern: pattern, public: true}, handler)
}

// private adds a route that needs a session.
func (s *Server) private(pattern string, handler http.HandlerFunc) {
	s.add(route{pattern: pattern}, s.requireSession(handler))
}

func (s *Server) add(added route, handler http.HandlerFunc) {
	if changesState(added.pattern) {
		handler = s.limitAttempts(s.requireOrigin(handler))
	}
	s.routes = append(s.routes, added)
	s.mux.HandleFunc(added.pattern, handler)
}
