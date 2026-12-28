// Command shellhatch serves a web terminal for one Synology NAS.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// errNotReady keeps early builds closed: until Access verification exists,
// starting a server would expose an unprotected route to the NAS.
var errNotReady = errors.New("this build cannot serve requests yet: Cloudflare Access verification is not implemented")

func main() {
	os.Exit(run(os.Stderr))
}

func run(errorOutput io.Writer) int {
	if _, err := fmt.Fprintf(errorOutput, "shellhatch: %v\n", errNotReady); err != nil {
		return 2
	}
	return 1
}
