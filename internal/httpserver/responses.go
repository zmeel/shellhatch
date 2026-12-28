package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"
)

// setSecurityHeaders applies to every response, also to refusals.
func setSecurityHeaders(header http.Header, host string) {
	header.Set("Content-Security-Policy", contentSecurityPolicy(host, ""))
	header.Set("Cache-Control", "no-store")
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Permissions-Policy", "publickey-credentials-get=(self), publickey-credentials-create=(self), "+
		"clipboard-read=(self), clipboard-write=(self), camera=(), microphone=(), geolocation=(), usb=(), serial=()")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Strict-Transport-Security", "max-age=31536000")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
}

// contentSecurityPolicy allows nothing from outside and nothing inline. Only
// the terminal page passes a nonce, because xterm.js creates style elements.
func contentSecurityPolicy(host, styleNonce string) string {
	styles := "style-src 'self'"
	if styleNonce != "" {
		styles += " 'nonce-" + styleNonce + "'"
	}
	return strings.Join([]string{
		"default-src 'none'", "script-src 'self'", styles, "img-src 'self'",
		// Older Safari versions do not count wss as 'self'.
		"connect-src 'self' wss://" + host,
		"base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'",
	}, "; ")
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeError sends a code for the page and a message for the user.
func writeError(response http.ResponseWriter, status int, code, message string) {
	writeJSON(response, status, errorBody{Code: code, Message: message})
}

func writeJSON(response http.ResponseWriter, status int, body any) {
	encoded, err := json.Marshal(body)
	if err != nil {
		http.Error(response, "ShellHatch could not create an answer.", http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	if _, err := response.Write(encoded); err != nil {
		return // The browser is gone, so there is nobody left to tell.
	}
}
