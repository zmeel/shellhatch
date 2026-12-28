package httpserver

import (
	"net/http"

	"github.com/zmeel/shellhatch/internal/session"
)

// The __Host- prefix makes browsers refuse these cookies unless they are
// Secure, have no domain, and were set by this exact host.
const sessionCookie = "__Host-shellhatch-session"

func setCookie(response http.ResponseWriter, name, value string) {
	http.SetCookie(response, &http.Cookie{
		Name: name, Value: value, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func clearCookie(response http.ResponseWriter, name string) {
	http.SetCookie(response, &http.Cookie{
		Name: name, Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func readCookie(request *http.Request, name string) string {
	cookie, err := request.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Server) findSession(request *http.Request) (*session.Session, bool) {
	return s.Sessions.Find(readCookie(request, sessionCookie), callerOf(request).identity.Subject)
}

// startSession always creates a new ID, so an ID from before the login is worthless.
func (s *Server) startSession(response http.ResponseWriter, request *http.Request) *session.Session {
	id, created := s.Sessions.Create(callerOf(request).identity.Subject)
	setCookie(response, sessionCookie, id)
	return created
}
