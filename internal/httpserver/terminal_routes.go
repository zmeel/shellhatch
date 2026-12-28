package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/terminal"
)

func (s *Server) addTerminalRoutes() {
	s.private("GET /api/terminals", s.listTerminals)
	s.private(webSocketPath, s.serveTerminal)
}

type listedTerminal struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
}

// listTerminals shows no titles, because those come from inside the shell.
func (s *Server) listTerminals(response http.ResponseWriter, request *http.Request) {
	listed := []listedTerminal{}
	for _, running := range s.Terminals.List(callerOf(request).identity.Subject) {
		listed = append(listed, listedTerminal{ID: running.ID, Created: running.Created})
	}
	writeJSON(response, http.StatusOK, listed)
}

// openMessage is the first message on every WebSocket. Without an ID it asks
// for a new terminal. Secrets are here, because a URL could end up in a log.
type openMessage struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Ticket  string `json:"ticket"`
	Columns int    `json:"columns"`
	Rows    int    `json:"rows"`
}

func (m openMessage) size() terminal.Size {
	return validSize(m.Columns, m.Rows)
}

// validSize keeps nonsense away from the shell.
func validSize(columns, rows int) terminal.Size {
	return terminal.Size{Columns: min(max(columns, 2), 1000), Rows: min(max(rows, 1), 1000)}
}

var (
	errBadMessage     = errors.New("the first message is not usable")
	errUnknown        = errors.New("the terminal does not exist")
	errPasskeyMissing = errors.New("a running terminal needs a passkey")
)

func (s *Server) serveTerminal(response http.ResponseWriter, request *http.Request) {
	socket, err := websocket.Accept(response, request, &websocket.AcceptOptions{OriginPatterns: []string{s.Host}})
	if err != nil {
		return // Accept has already answered.
	}
	link := newLink(socket, callerOf(request))
	link.finish(s.runLink(request, link))
}

func (s *Server) runLink(request *http.Request, link *link) error {
	valid, stop := link.watchSession(request.Context())
	defer stop()
	first, err := link.readFirst(request.Context())
	if err != nil {
		return err
	}
	opened, err := s.findOrOpen(link.caller, first)
	if err != nil {
		return err
	}
	return link.serve(request.Context(), valid, opened)
}

func (s *Server) findOrOpen(caller *caller, first openMessage) (*terminal.Terminal, error) {
	if first.ID == "" {
		return s.Terminals.Open(caller.identity.Subject, caller.client, first.size())
	}
	found, exists := s.Terminals.Find(first.ID, caller.identity.Subject)
	if !exists {
		return nil, errUnknown
	}
	if !found.HasKey(first.Key) && !caller.session.UseTicket(first.Ticket, first.ID) {
		s.Log.Failure(audit.TerminalAttached, caller.client, "no valid reconnect key or passkey ticket")
		return nil, errPasskeyMissing
	}
	s.Log.Success(audit.TerminalAttached, caller.client)
	return found, found.Resize(first.size())
}

func parseFirst(kind websocket.MessageType, data []byte) (openMessage, error) {
	var first openMessage
	if kind != websocket.MessageText || json.Unmarshal(data, &first) != nil {
		return openMessage{}, errBadMessage
	}
	return first, nil
}
