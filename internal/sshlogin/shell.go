package sshlogin

import (
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/ssh"
)

const terminalType = "xterm-256color"

// Shell is a running shell in the shell box.
type Shell struct {
	client  *ssh.Client
	session *ssh.Session
	input   io.WriteCloser
	output  io.Reader
}

// StartShell starts the shell that the user logged in for.
func StartShell(client *ssh.Client, columns, rows int) (*Shell, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open a session: %w", err), client.Close())
	}
	shell := &Shell{client: client, session: session}
	if err := shell.start(columns, rows); err != nil {
		return nil, errors.Join(err, client.Close())
	}
	return shell, nil
}

func (s *Shell) start(columns, rows int) error {
	var inputErr, outputErr error
	s.input, inputErr = s.session.StdinPipe()
	s.output, outputErr = s.session.StdoutPipe()
	if err := errors.Join(inputErr, outputErr); err != nil {
		return fmt.Errorf("connect the shell: %w", err)
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.IUTF8: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}
	if err := s.session.RequestPty(terminalType, rows, columns, modes); err != nil {
		return fmt.Errorf("request a terminal: %w", err)
	}
	if err := s.session.Shell(); err != nil {
		return fmt.Errorf("start the shell: %w", err)
	}
	return nil
}

// Read returns output. It ends with io.EOF when the shell has exited.
func (s *Shell) Read(buffer []byte) (int, error) { return s.output.Read(buffer) }

// Write sends keystrokes.
func (s *Shell) Write(typed []byte) (int, error) { return s.input.Write(typed) }

// Resize tells the shell the new size.
func (s *Shell) Resize(columns, rows int) error {
	if err := s.session.WindowChange(rows, columns); err != nil {
		return fmt.Errorf("resize the shell: %w", err)
	}
	return nil
}

// Close ends the shell and everything connected to it.
func (s *Shell) Close() error {
	return ignoreClosed(s.client.Close())
}
