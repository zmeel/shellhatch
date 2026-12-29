package sshlogin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	maxLineBytes = 256

	keyCtrlC     = 0x03
	keyCtrlD     = 0x04
	keyBackspace = 0x08
	keyCtrlU     = 0x15
	keyEscape    = 0x1b
	keyDelete    = 0x7f
)

var errClosed = errors.New("the terminal was closed")

// prompter asks questions in the terminal, before there is a shell.
type prompter struct {
	input  <-chan []byte
	output io.Writer
}

func (p prompter) say(text string) error {
	if _, err := io.WriteString(p.output, text); err != nil {
		return fmt.Errorf("write to the terminal: %w", err)
	}
	return nil
}

// ask returns one line. What was typed before the question appeared is thrown
// away, so that a pasted text cannot answer several questions at once.
func (p prompter) ask(ctx context.Context, question string, echo bool) ([]byte, error) {
	p.discardTyped()
	if err := p.say(question); err != nil {
		return nil, err
	}
	line := newLine(echo)
	for {
		typed, err := p.nextTyped(ctx)
		if err != nil {
			line.wipe()
			return nil, err
		}
		done, err := p.handle(line, typed)
		if done || err != nil {
			return line.text, err
		}
	}
}

func (p prompter) nextTyped(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	case typed, open := <-p.input:
		if !open {
			return nil, errClosed
		}
		return typed, nil
	}
}

func (p prompter) handle(line *line, typed []byte) (done bool, err error) {
	var echo []byte
	for _, key := range typed {
		answer, finished := line.press(key)
		echo = append(echo, answer...)
		if finished {
			done = true
			break
		}
	}
	clear(typed)
	return done, p.say(string(echo))
}

func (p prompter) discardTyped() {
	for {
		select {
		case typed, open := <-p.input:
			clear(typed)
			if !open {
				return
			}
		default:
			return
		}
	}
}

// line is a minimal line editor.
type line struct {
	echo   bool
	text   []byte
	escape escapeState
}

type escapeState int

const (
	noEscape escapeState = iota
	afterEscape
	inSequence
)

// newLine reserves all space at once. A growing slice would leave copies of the
// password behind in memory.
func newLine(echo bool) *line {
	return &line{echo: echo, text: make([]byte, 0, maxLineBytes)}
}

// press handles one byte and returns what to show for it.
func (l *line) press(key byte) (echo string, finished bool) {
	if l.skipsEscape(key) {
		return "", false
	}
	switch key {
	case '\r', '\n':
		return "\r\n", true
	case keyCtrlC, keyCtrlD, keyCtrlU:
		return l.eraseAll(), false
	case keyBackspace, keyDelete:
		return l.eraseOne(), false
	default:
		return l.add(key), false
	}
}

func (l *line) add(key byte) (echo string) {
	if key < ' ' || len(l.text) >= maxLineBytes {
		return ""
	}
	l.text = append(l.text, key)
	if !l.echo {
		return ""
	}
	return string([]byte{key})
}

// skipsEscape ignores arrow keys and the like, which send several bytes.
func (l *line) skipsEscape(key byte) bool {
	before := l.escape
	switch {
	case key == keyEscape:
		l.escape = afterEscape
	case before == afterEscape && strings.IndexByte("[O", key) >= 0:
		l.escape = inSequence
	case before == inSequence && key < '@':
		return true
	default:
		l.escape = noEscape
	}
	return before != noEscape || key == keyEscape
}

func (l *line) eraseOne() string {
	if len(l.text) == 0 {
		return ""
	}
	_, size := utf8.DecodeLastRune(l.text)
	clear(l.text[len(l.text)-size:])
	l.text = l.text[:len(l.text)-size]
	if !l.echo {
		return ""
	}
	return "\b \b"
}

func (l *line) eraseAll() string {
	var echo string
	for len(l.text) > 0 {
		echo += l.eraseOne()
	}
	return echo
}

func (l *line) wipe() {
	clear(l.text)
	l.text = nil
}
