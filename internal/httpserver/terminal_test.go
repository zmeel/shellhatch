package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/access/accesstest"
	"github.com/zmeel/shellhatch/internal/sshlogin/sshtest"
)

// page is a browser tab with a terminal.
type page struct {
	socket   *websocket.Conn
	attached attachedMessage
	shown    string
	messages []string
}

// tab is one browser with a session, connected to a running server.
type tab struct {
	*fixture
	address string
	session string
}

func (f *fixture) newTab(t *testing.T) *tab {
	t.Helper()
	running := httptest.NewServer(f)
	t.Cleanup(running.Close)
	id, _ := f.Sessions.Create(accesstest.Subject)
	return &tab{fixture: f, address: "ws" + strings.TrimPrefix(running.URL, "http") + "/ws/terminal", session: id}
}

func (b *tab) dial(t *testing.T, first openMessage) *page {
	t.Helper()
	header := http.Header{
		access.Header: {b.team.Token(t, accesstest.Claims())}, "Origin": {testOrigin},
		"Cookie": {sessionCookie + "=" + b.session}, "Cf-Connecting-Ip": {"203.0.113.7"},
	}
	socket, response, err := websocket.Dial(t.Context(), b.address, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	if response.Body != nil {
		t.Cleanup(func() { closeQuietly(response.Body.Close) })
	}
	t.Cleanup(func() { closeQuietly(socket.CloseNow) })
	opened := &page{socket: socket}
	opened.sendJSON(t, first)
	return opened
}

// closeQuietly is for connections that a test may have closed already.
func closeQuietly(closeIt func() error) {
	if err := closeIt(); err != nil {
		return
	}
}

func (p *page) sendJSON(t *testing.T, message any) {
	t.Helper()
	encoded, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.socket.Write(t.Context(), websocket.MessageText, encoded); err != nil {
		t.Fatal(err)
	}
}

func (p *page) typeText(t *testing.T, text string) {
	t.Helper()
	if err := p.socket.Write(t.Context(), websocket.MessageBinary, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

func (p *page) readOne(t *testing.T) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	kind, data, err := p.socket.Read(ctx)
	if err != nil {
		return err
	}
	if kind == websocket.MessageBinary {
		p.shown += string(data)
		return nil
	}
	return p.remember(data)
}

func (p *page) remember(data []byte) error {
	var message attachedMessage
	if err := json.Unmarshal(data, &message); err != nil {
		return err
	}
	p.messages = append(p.messages, message.Type)
	if message.Type == "attached" {
		p.attached = message
	}
	return nil
}

func (p *page) expect(t *testing.T, text string) {
	t.Helper()
	for !strings.Contains(p.shown, text) {
		if err := p.readOne(t); err != nil {
			t.Fatalf("no %q in %q: %v", text, p.shown, err)
		}
	}
}

func (p *page) expectEnd(t *testing.T, reason string) {
	t.Helper()
	for {
		err := p.readOne(t)
		if err == nil {
			continue
		}
		var closed websocket.CloseError
		if !errors.As(err, &closed) || closed.Reason != reason {
			t.Errorf("ended with %v, want %s", err, reason)
		}
		return
	}
}

// openShell logs in to the shell box in a new terminal.
func (b *tab) openShell(t *testing.T) *page {
	t.Helper()
	opened := b.dial(t, openMessage{Columns: 80, Rows: 24})
	opened.expect(t, "Username: ")
	opened.typeText(t, sshtest.Username+"\r")
	opened.expect(t, "Password: ")
	opened.typeText(t, sshtest.Password+"\r")
	for b.shellBox.OpenShells() == 0 {
		time.Sleep(time.Millisecond)
	}
	opened.typeShell(t, "ready")
	return opened
}

// typeShell repeats the text until the shell answers, because what is typed
// before the shell has started is thrown away.
func (p *page) typeShell(t *testing.T, text string) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	p.typeText(t, text)
	p.expect(t, text)
}

func (p *page) again(key, ticket string) openMessage {
	return openMessage{ID: p.attached.ID, Key: key, Ticket: ticket, Columns: 80, Rows: 24}
}

func TestShellThroughWebSocket(t *testing.T) {
	browser := newFixture(t).newTab(t)
	shell := browser.openShell(t)
	shell.sendJSON(t, pageMessage{Type: "resize", Columns: 100, Rows: 30})
	shell.expect(t, "[size 100x30]")
	if got := strings.Join(shell.messages, " "); got != "attached live shell" {
		t.Errorf("messages: %s", got)
	}
	if strings.Contains(shell.shown, sshtest.Password) {
		t.Error("the password was shown")
	}
	shell.typeText(t, "\x04")
	shell.expectEnd(t, "exited")
}

// V-24: refreshing needs no passkey, and each key is replaced.
func TestReconnectWithKey(t *testing.T) {
	browser := newFixture(t).newTab(t)
	first := browser.openShell(t)
	first.sendJSON(t, pageMessage{Type: "key-stored"})
	second := browser.dial(t, first.again(first.attached.Key, ""))
	second.expect(t, "ready")
	first.expectEnd(t, "taken-over")
	second.sendJSON(t, pageMessage{Type: "key-stored"})
	second.typeText(t, "still running")
	second.expect(t, "still running")
	browser.dial(t, second.again(first.attached.Key, "")).expectEnd(t, "passkey-needed")
	third := browser.dial(t, second.again(second.attached.Key, ""))
	third.expect(t, "still running")
}

// V-24: valid cookies alone never open a running terminal.
func TestCookiesAloneAreNotEnough(t *testing.T) {
	browser := newFixture(t).newTab(t)
	mine, other := browser.openShell(t), browser.openShell(t)
	browser.dial(t, mine.again("", "")).expectEnd(t, "passkey-needed")
	browser.dial(t, mine.again(other.attached.Key, "")).expectEnd(t, "passkey-needed")
	browser.dial(t, mine.again("", "guess")).expectEnd(t, "passkey-needed")
	mine.typeText(t, "not disturbed")
	mine.expect(t, "not disturbed")
}

// V-24: a passkey check opens it, once.
func TestReconnectWithTicket(t *testing.T) {
	browser := newFixture(t).newTab(t)
	mine := browser.openShell(t)
	session, _ := browser.Sessions.Find(browser.session, accesstest.Subject)
	ticket := session.IssueTicket()
	browser.dial(t, mine.again("", ticket)).expect(t, "ready")
	browser.dial(t, mine.again("", ticket)).expectEnd(t, "passkey-needed")
}

// V-08: unknown terminals and those of others give the same answer.
func TestUnknownTerminal(t *testing.T) {
	browser := newFixture(t).newTab(t)
	browser.dial(t, openMessage{ID: "unknown"}).expectEnd(t, "unknown")
	foreign, err := browser.Terminals.Open("someone else", "client", validSize(80, 24))
	if err != nil {
		t.Fatal(err)
	}
	browser.dial(t, openMessage{ID: foreign.ID, Key: foreign.NewKey()}).expectEnd(t, "unknown")
}

// V-09: logout ends the WebSocket and the shell in the shell box.
func TestLogoutClosesShell(t *testing.T) {
	browser := newFixture(t).newTab(t)
	shell := browser.openShell(t)
	response := browser.send(t, "POST", "/api/logout", withHeader("Cookie", sessionCookie+"="+browser.session))
	expectStatus(t, "logout", response, http.StatusNoContent)
	shell.expectEnd(t, "signed-out")
	for range 100 {
		if browser.shellBox.OpenShells() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the shell is still running")
}

// V-21: the limits on terminals and message sizes.
func TestLimits(t *testing.T) {
	browser := newFixture(t).newTab(t)
	for range maxTerminals {
		browser.dial(t, openMessage{}).expect(t, "Username: ")
	}
	browser.dial(t, openMessage{}).expectEnd(t, "too-many")
	oversized := browser.dial(t, openMessage{ID: strings.Repeat("x", maxMessageBytes)})
	if err := oversized.readOne(t); websocket.CloseStatus(err) != websocket.StatusMessageTooBig {
		t.Errorf("oversized message: %v", err)
	}
}

// V-20: a complete login leaves no secrets in the log, but does leave a trace.
func TestLoginLog(t *testing.T) {
	browser := newFixture(t).newTab(t)
	shell := browser.openShell(t)
	shell.typeText(t, "typed text")
	shell.expect(t, "typed text")
	logged := browser.log.String()
	for _, secret := range []string{sshtest.Password, browser.session, shell.attached.Key, "typed text"} {
		if strings.Contains(logged, secret) {
			t.Errorf("%q is in the log", secret)
		}
	}
	if !strings.Contains(logged, `"shell_login","result":"success","client":"203.0.113.7","user":"me"`) {
		t.Errorf("log: %s", logged)
	}
}
