package httpserver

import (
	"net/http"

	"github.com/zmeel/shellhatch/internal/audit"
)

func (s *Server) addSessionRoutes() {
	s.public("GET /api/session", s.reportSession)
	s.private("POST /api/heartbeat", s.acceptHeartbeat)
	s.private("POST /api/logout", s.logout)
}

// reportSession lets the login page find out that the user is still signed in.
// After the detour through Cloudflare, the browser does not send the strict
// cookie with the page itself, but it does with this request.
func (s *Server) reportSession(response http.ResponseWriter, request *http.Request) {
	if _, exists := s.findSession(request); !exists {
		writeError(response, http.StatusUnauthorized, "signed_out", "You are signed out.")
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// acceptHeartbeat has nothing to do: requireSession already noted that the
// request came through Cloudflare.
func (s *Server) acceptHeartbeat(response http.ResponseWriter, _ *http.Request) {
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(response http.ResponseWriter, request *http.Request) {
	s.endEverything()
	clearCookie(response, sessionCookie)
	s.Log.Success(audit.Logout, callerOf(request).client)
	response.WriteHeader(http.StatusNoContent)
}

// endEverything leaves no session, WebSocket or terminal behind.
func (s *Server) endEverything() {
	s.Sessions.EndAll()
	s.Terminals.CloseAll()
}
