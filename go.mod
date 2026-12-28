module github.com/zmeel/shellhatch

go 1.27.5

// Some npm packages contain Go files, which must never become part of this module.
ignore ./web
