package sshlogin

import (
	"bytes"
	"testing"
)

var editedLines = map[string]struct{ typed, text, screen string }{
	"plain":          {"abc\r", "abc", "abc\r\n"},
	"line feed":      {"abc\n", "abc", "abc\r\n"},
	"backspace":      {"abx\x7fc\r", "abc", "abx\b \bc\r\n"},
	"erase too much": {"a\x7f\x7fb\r", "b", "a\b \bb\r\n"},
	"accent":         {"aé\x7fb\r", "ab", "aé\b \bb\r\n"},
	"start again":    {"no\x03yes\r", "yes", "no\b \b\b \byes\r\n"},
	"arrow keys":     {"a\x1b[Db\x1bOC\x1b[1;5Cc\r", "abc", "abc\r\n"},
	"control keys":   {"a\x00\x07\tb\r", "ab", "ab\r\n"},
}

func TestLineEditing(t *testing.T) {
	for name, test := range editedLines {
		for _, echo := range []bool{true, false} {
			var screen bytes.Buffer
			current := newLine(echo)
			done, err := prompter{output: &screen}.handle(current, []byte(test.typed))
			if !done || err != nil || string(current.text) != test.text {
				t.Errorf("%s: text %q, done %v, error %v", name, current.text, done, err)
			}
			want := test.screen
			if !echo {
				want = "\r\n"
			}
			if screen.String() != want {
				t.Errorf("%s: screen %q, want %q", name, screen.String(), want)
			}
		}
	}
}

// V-21: a huge paste does not grow the line forever.
func TestLineLength(t *testing.T) {
	current := newLine(false)
	for range 10 * maxLineBytes {
		current.press('a')
	}
	if len(current.text) != maxLineBytes || cap(current.text) != maxLineBytes {
		t.Errorf("%d bytes, space for %d", len(current.text), cap(current.text))
	}
}

// V-19: text that was typed before the question is not used as an answer.
func TestTypedAheadIsDiscarded(t *testing.T) {
	me := newPerson([]string{"answer\r"}, nil)
	me.input <- []byte("too early\r")
	answer, err := prompter{input: me.input, output: me}.ask(t.Context(), "Username: ", true)
	if err != nil || string(answer) != "answer" {
		t.Errorf("answer %q, error %v", answer, err)
	}
}
