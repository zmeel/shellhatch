package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRunRefusesToStart(t *testing.T) {
	var output bytes.Buffer
	if exitCode := run(&output); exitCode != 1 {
		t.Errorf("exit code = %d, want 1", exitCode)
	}
	if !strings.Contains(output.String(), errNotReady.Error()) {
		t.Errorf("output %q does not explain the refusal", output.String())
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, errors.New("broken")
}

func TestRunStillFailsWhenOutputIsBroken(t *testing.T) {
	if exitCode := run(brokenWriter{}); exitCode != 2 {
		t.Errorf("exit code = %d, want 2", exitCode)
	}
}
