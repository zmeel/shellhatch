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
	found, exists := s.findSession(request)
	if !exists {
		writeError(response, http.StatusUnauthorized, "signed_out", "You are signed out.")
		return
	}
	writeJSON(response, http.StatusOK, found.Status())
}

// acceptHeartbeat hears from the page whether the user did something. Traffic on
// the WebSocket proves nothing: xterm.js answers questions of programs by itself.
// That the request came through Cloudflare was noted by requireSession.
func (s *Server) acceptHeartbeat(response http.ResponseWriter, request *http.Request) {
	var body struct {
		Active bool `json:"active"`
	}
	if !readJSON(response, request, &body) {
		return
	}
	current := callerOf(request).session
	if body.Active {
		current.RecordInput()
	}
	writeJSON(response, http.StatusOK, current.Status())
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
