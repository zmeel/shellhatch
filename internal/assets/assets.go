// Package assets holds the built frontend inside the program, so that the
// container needs no files besides the program itself.
package assets

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

var required = []string{"login.html", "setup.html", "terminal.html"}

// Load returns the frontend. It fails when the program was built without it.
func Load() (fs.FS, error) {
	files, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, fmt.Errorf("open the frontend: %w", err)
	}
	for _, name := range required {
		if _, err := fs.Stat(files, name); err != nil {
			return nil, errors.Join(errors.New("the frontend is missing; run 'make web' before building"), err)
		}
	}
	return files, nil
}
