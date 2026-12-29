package httpserver

import (
	"errors"
	"net/http"
	"time"

	"github.com/zmeel/shellhatch/internal/audit"
	"github.com/zmeel/shellhatch/internal/setupcode"
)

// setupCookie holds the ticket that a setup code was exchanged for.
const setupCookie = "__Host-shellhatch-setup"

func (s *Server) addSetupRoutes() {
	s.public("POST /api/setup/redeem", s.redeemCode)
	s.public("POST /api/setup/create/begin", s.requireTicket(s.beginCreate))
	s.public("POST /api/setup/create/finish", s.requireTicket(s.finishCreate))
	s.public("POST /api/setup/verify/begin", s.requireTicket(s.beginVerify))
	s.public("POST /api/setup/verify/finish", s.requireTicket(s.finishVerify))
}

func (s *Server) redeemCode(response http.ResponseWriter, request *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if !readJSON(response, request, &body) {
		return
	}
	client := callerOf(request).client
	ticket, wait, err := s.Codes.Redeem(body.Code, client)
	if err != nil {
		s.Log.Failure(audit.SetupCodeRedeemed, client, err.Error())
		refuseCode(response, wait, err)
		return
	}
	s.Passkeys.DiscardCandidate()
	setCookie(response, setupCookie, ticket)
	s.Log.Success(audit.SetupCodeRedeemed, client)
	response.WriteHeader(http.StatusNoContent)
}

func refuseCode(response http.ResponseWriter, wait time.Duration, cause error) {
	if errors.Is(cause, setupcode.ErrTooMany) {
		refuseTooMany(response, wait)
		return
	}
	writeError(response, http.StatusForbidden, "wrong_code",
		"This setup code does not work. It may be mistyped, used before or older than 15 minutes. Get a new one on your server.")
}

func (s *Server) requireTicket(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		if !s.Codes.Check(readCookie(request, setupCookie)) {
			writeError(response, http.StatusForbidden, "setup_expired",
				"The 15 minutes for this setup are over. Get a new setup code on your server. Your old passkey still works.")
			return
		}
		next(response, request)
	}
}

func (s *Server) beginCreate(response http.ResponseWriter, request *http.Request) {
	options, id, err := s.Passkeys.BeginRegistration(callerOf(request).identity.Subject)
	s.sendQuestion(response, options, id, err)
}

func (s *Server) finishCreate(response http.ResponseWriter, request *http.Request) {
	if s.checkAnswer(response, request, audit.PasskeyCreated, s.Passkeys.FinishRegistration) {
		response.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) beginVerify(response http.ResponseWriter, request *http.Request) {
	options, id, err := s.Passkeys.BeginVerification(callerOf(request).identity.Subject)
	s.sendQuestion(response, options, id, err)
}

// finishVerify is a real passkey sign-in, so it also starts a session.
func (s *Server) finishVerify(response http.ResponseWriter, request *http.Request) {
	if !s.checkAnswer(response, request, audit.PasskeyReplaced, s.Passkeys.FinishVerification) {
		return
	}
	s.Codes.Finish()
	clearCookie(response, setupCookie)
	s.endEverything()
	sendTicket(response, s.startSession(response, request))
}
