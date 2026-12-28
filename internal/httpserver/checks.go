package httpserver

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/session"
)

// webSocketPath is a GET request, but opening a WebSocket is not harmless.
const webSocketPath = "GET /ws/terminal"

// caller is what the checks found out about a request.
type caller struct {
	identity access.Identity
	client   string
	session  *session.Session
}

type callerKey struct{}

func withCaller(ctx context.Context, found *caller) context.Context {
	return context.WithValue(ctx, callerKey{}, found)
}

// callerOf panics when ServeHTTP was bypassed, which would be a programming
// error that must never pass quietly.
func callerOf(request *http.Request) *caller {
	found, exists := request.Context().Value(callerKey{}).(*caller)
	if !exists {
		panic("request was not verified")
	}
	return found
}

func changesState(pattern string) bool {
	return !strings.HasPrefix(pattern, "GET ") || pattern == webSocketPath
}

// clientAddress is only for the log and for rate limits. Cloudflare sets this
// header, and its value is trusted only after the Access token was verified.
func clientAddress(request *http.Request) string {
	address, err := netip.ParseAddr(request.Header.Get("Cf-Connecting-Ip"))
	if err != nil {
		return "unknown"
	}
	return address.String()
}

// logRefusal keeps a flood of refused requests from filling the disk.
func (s *Server) logRefusal(event audit.Event, client, reason string) {
	if _, allowed := s.refusalLogs.Take(string(event)); allowed {
		s.Log.Failure(event, client, reason)
	}
}

func (s *Server) refuseAccess(response http.ResponseWriter, request *http.Request, cause error) {
	s.logRefusal(audit.AccessDenied, request.RemoteAddr, cause.Error())
	if errors.Is(cause, access.ErrUnavailable) {
		http.Error(response, "ShellHatch cannot reach Cloudflare to check your sign-in. "+
			"Check the internet connection of your server, then reload this page.", http.StatusServiceUnavailable)
		return
	}
	http.Error(response, "ShellHatch only accepts requests that come through Cloudflare Access. "+
		"Open ShellHatch at its normal address and sign in there.", http.StatusForbidden)
}

func (s *Server) limitAttempts(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		caller := callerOf(request)
		wait, allowed := s.attempts.Take(caller.identity.Subject + " " + caller.client)
		if !allowed {
			s.logRefusal(audit.TooManyAttempts, caller.client, "request limit")
			refuseTooMany(response, wait)
			return
		}
		next(response, request)
	}
}

func refuseTooMany(response http.ResponseWriter, wait time.Duration) {
	seconds := int(math.Ceil(wait.Seconds()))
	response.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeError(response, http.StatusTooManyRequests, "too_many",
		fmt.Sprintf("Too many attempts. Try again in %d seconds.", seconds))
}

// requireOrigin stops other websites from acting with the user's cookies. A
// missing header is refused too: every browser sends it for these requests.
func (s *Server) requireOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		origins := request.Header.Values("Origin")
		if len(origins) != 1 || origins[0] != s.Origin {
			s.Log.Failure(audit.CrossOriginRefused, callerOf(request).client, "origin does not match")
			writeError(response, http.StatusForbidden, "wrong_origin",
				"This request came from another website and was refused.")
			return
		}
		next(response, request)
	}
}

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		found, exists := s.findSession(request)
		if !exists {
			refuseWithoutSession(response, request)
			return
		}
		found.RecordPassage()
		callerOf(request).session = found
		next(response, request)
	}
}

func refuseWithoutSession(response http.ResponseWriter, request *http.Request) {
	if request.URL.Path == "/" {
		http.Redirect(response, request, "/login", http.StatusSeeOther)
		return
	}
	writeError(response, http.StatusUnauthorized, "signed_out", "You are signed out. Sign in with your passkey.")
}
