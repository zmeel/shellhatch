module github.com/zmeel/shellhatch

go 1.27.5

// Some npm packages contain Go files, which must never become part of this module.
ignore ./web

require (
	github.com/coreos/go-oidc/v3 v3.22.0
	github.com/go-jose/go-jose/v4 v4.1.9
	golang.org/x/crypto v0.62.0
)

require (
	golang.org/x/oauth2 v0.36.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)
