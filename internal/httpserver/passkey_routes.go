package httpserver

import (
	"errors"
	"net/http"

	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/passkey"
	"github.com/zmeel/shellhatch/internal/session"
)

// ceremonyCookie ties the answer of a passkey to the browser that was asked.
const ceremonyCookie = "__Host-shellhatch-passkey"

func (s *Server) addPasskeyRoutes() {
	s.public("POST /api/login/begin", s.beginPasskey(passkey.SignIn))
	s.public("POST /api/login/finish", s.finishLogin)
	s.private("POST /api/confirm/begin", s.beginPasskey(passkey.Confirm))
	s.private("POST /api/confirm/finish", s.finishConfirm)
}

func (s *Server) beginPasskey(purpose passkey.Purpose) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		options, id, err := s.Passkeys.Begin(purpose, callerOf(request).identity.Subject)
		s.sendQuestion(response, options, id, err)
	}
}

// sendQuestion hands the options for the passkey to the page.
func (s *Server) sendQuestion(response http.ResponseWriter, options any, id string, err error) {
	if err != nil {
		s.refusePasskey(response, err)
		return
	}
	setCookie(response, ceremonyCookie, id)
	writeJSON(response, http.StatusOK, options)
}

func (s *Server) finishLogin(response http.ResponseWriter, request *http.Request) {
	if !s.checkAnswer(response, request, audit.PasskeyLogin, s.passkeyCheck(passkey.SignIn)) {
		return
	}
	sendTicket(response, s.startSession(response, request))
}

func (s *Server) finishConfirm(response http.ResponseWriter, request *http.Request) {
	if !s.checkAnswer(response, request, audit.PasskeyConfirmed, s.passkeyCheck(passkey.Confirm)) {
		return
	}
	confirmed := callerOf(request).session
	confirmed.RecordInput()
	sendTicket(response, confirmed)
}

type answerCheck func(ceremonyID, subject string, answer []byte) error

func (s *Server) passkeyCheck(purpose passkey.Purpose) answerCheck {
	return func(ceremonyID, subject string, answer []byte) error {
		return s.Passkeys.Finish(purpose, ceremonyID, subject, answer)
	}
}

// checkAnswer verifies what the passkey answered, and logs the outcome.
func (s *Server) checkAnswer(
	response http.ResponseWriter, request *http.Request, event audit.Event, check answerCheck,
) bool {
	answer, complete := readBody(response, request)
	if !complete {
		return false
	}
	caller := callerOf(request)
	err := check(readCookie(request, ceremonyCookie), caller.identity.Subject, answer)
	clearCookie(response, ceremonyCookie)
	if err != nil {
		s.Log.Failure(event, caller.client, err.Error())
		s.refusePasskey(response, err)
		return false
	}
	s.Log.Success(event, caller.client)
	return true
}

// sendTicket goes into the answer, not into a cookie: see Session.IssueTicket.
func sendTicket(response http.ResponseWriter, owner *session.Session) {
	writeJSON(response, http.StatusOK, map[string]string{"ticket": owner.IssueTicket()})
}

func (s *Server) refusePasskey(response http.ResponseWriter, cause error) {
	switch {
	case errors.Is(cause, passkey.ErrNoPasskey):
		writeError(response, http.StatusConflict, "no_passkey",
			"No passkey has been set up yet. Get a setup code on your server, then choose \"Set up passkey\".")
	case errors.Is(cause, passkey.ErrExpired):
		writeError(response, http.StatusConflict, "expired", "This took too long or was already used. Try again.")
	case errors.Is(cause, passkey.ErrRefused):
		writeError(response, http.StatusForbidden, "refused",
			"This passkey was not accepted. Choose the passkey that you saved for ShellHatch.")
	default:
		s.Log.Problem("passkey request failed", cause)
		writeError(response, http.StatusInternalServerError, "server",
			"ShellHatch could not finish this. Look in its log on your server for the cause.")
	}
}
