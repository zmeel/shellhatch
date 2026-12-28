package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
)

const maxRequestBytes = 64 << 10

// readBody reads a small request body, or answers with an error.
func readBody(response http.ResponseWriter, request *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, maxRequestBytes))
	if err != nil {
		refuseUnreadable(response)
		return nil, false
	}
	return body, true
}

func readJSON(response http.ResponseWriter, request *http.Request, target any) bool {
	body, complete := readBody(response, request)
	if !complete {
		return false
	}
	if err := json.Unmarshal(body, target); err != nil {
		refuseUnreadable(response)
		return false
	}
	return true
}

func refuseUnreadable(response http.ResponseWriter) {
	writeError(response, http.StatusBadRequest, "bad_request",
		"ShellHatch did not understand the request. Reload the page and try again.")
}
