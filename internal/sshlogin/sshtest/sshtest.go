// Package sshtest is a small SSH server that stands in for the shell box in
// tests. Its "shell" sends back every byte, and exits on Ctrl+D.
package sshtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

// The login that the server accepts.
const (
	Username = "me"
	Password = "correct horse"
)

const ctrlD = 0x04

// Server listens on the loopback address until the test ends.
type Server struct {
	Address string
	HostKey ssh.PublicKey

	config *ssh.ServerConfig

	mutex  sync.Mutex
	logins int
	open   int
}

// NewKey creates a host key.
func NewKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// Start runs a server.
func Start(t *testing.T) *Server {
	t.Helper()
	key := NewKey(t)
	server := &Server{HostKey: key.PublicKey()}
	server.config = &ssh.ServerConfig{PasswordCallback: server.checkPassword}
	server.config.AddHostKey(key)
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server.Address = listener.Addr().String()
	go server.accept(listener)
	t.Cleanup(func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})
	return server
}

// PasswordTries counts how often a password arrived.
func (s *Server) PasswordTries() int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.logins
}

// OpenShells counts the running shells.
func (s *Server) OpenShells() int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.open
}

func (s *Server) countShell(change int) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.open += change
}

func (s *Server) checkPassword(user ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.logins++
	if user.User() != Username || string(password) != Password {
		return nil, errors.New("wrong login")
	}
	return &ssh.Permissions{}, nil
}

func (s *Server) accept(listener net.Listener) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go s.serve(connection)
	}
}

func (s *Server) serve(connection net.Conn) {
	secured, channels, requests, err := ssh.NewServerConn(connection, s.config)
	if err != nil {
		return // A refused login or a key check, both of which tests expect.
	}
	go ssh.DiscardRequests(requests)
	for offered := range channels {
		channel, channelRequests, err := offered.Accept()
		if err != nil {
			return
		}
		go s.runShell(secured, channel, channelRequests)
	}
}

func (s *Server) runShell(connection io.Closer, channel ssh.Channel, requests <-chan *ssh.Request) {
	s.countShell(1)
	defer s.countShell(-1)
	go answerRequests(channel, requests)
	echoUntilExit(channel)
	if err := errors.Join(channel.Close(), connection.Close()); err != nil {
		return // The client closed first.
	}
}

// answerRequests shows the terminal size, so that tests can see it arrive.
func answerRequests(channel io.Writer, requests <-chan *ssh.Request) {
	for request := range requests {
		if request.Type == "window-change" {
			var size struct{ Columns, Rows, Width, Height uint32 }
			if err := ssh.Unmarshal(request.Payload, &size); err != nil {
				return
			}
			if _, err := fmt.Fprintf(channel, "[size %dx%d]", size.Columns, size.Rows); err != nil {
				return
			}
		}
		if err := request.Reply(true, nil); err != nil {
			return
		}
	}
}

func echoUntilExit(channel io.ReadWriter) {
	buffer := make([]byte, 1024)
	for {
		count, err := channel.Read(buffer)
		if err != nil || (count > 0 && buffer[0] == ctrlD) {
			return
		}
		if _, err := channel.Write(buffer[:count]); err != nil {
			return
		}
	}
}
