package httpserver

import (
	"html/template"
	"io/fs"
	"net/http"

	"github.com/zmeel/shellhatch/internal/secret"
)

func (s *Server) addPages() {
	s.public("GET /login", s.servePage("login.html"))
	s.public("GET /setup", s.servePage("setup.html"))
	s.public("GET /assets/public/{file}", s.serveAsset("public"))
	s.private("GET /assets/app/{file}", s.serveAsset("app"))
	s.private("GET /{$}", s.serveTerminalPage)
}

func (s *Server) servePage(name string) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		http.ServeFileFS(response, request, s.Frontend, name)
	}
}

func (s *Server) serveAsset(folder string) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		name := folder + "/" + request.PathValue("file")
		if info, err := fs.Stat(s.Frontend, name); err != nil || info.IsDir() {
			http.NotFound(response, request)
			return
		}
		http.ServeFileFS(response, request, s.Frontend, name)
	}
}

func (s *Server) serveTerminalPage(response http.ResponseWriter, _ *http.Request) {
	page, err := template.ParseFS(s.Frontend, "terminal.html")
	if err != nil {
		s.Log.Problem("terminal page is unusable", err)
		http.Error(response, "ShellHatch is damaged. Install it again.", http.StatusInternalServerError)
		return
	}
	nonce := secret.New()
	response.Header().Set("Content-Security-Policy", contentSecurityPolicy(s.Host, nonce))
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(response, struct{ StyleNonce string }{nonce}); err != nil {
		s.Log.Problem("terminal page was not sent", err)
	}
}
