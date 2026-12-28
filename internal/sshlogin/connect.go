package sshlogin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	dialTimeout      = 10 * time.Second
	handshakeTimeout = 20 * time.Second
)

var (
	// ErrUnreachable means that there is no working connection to the shell box.
	ErrUnreachable = errors.New("the shell box cannot be reached")
	// ErrHostKey means that something else answered, or the box has a new key.
	ErrHostKey = errors.New("the shell box has an unexpected key")

	errWrongPassword = errors.New("wrong username or password")
	errProbeFinished = errors.New("the key was checked")
)

// Target is the only machine ShellHatch ever logs in to.
type Target struct {
	Address string
	HostKey ssh.PublicKey
}

// verify checks the host key without logging in. It runs before any question,
// so that nobody types a password for a machine that is not the shell box.
func (t Target) verify(ctx context.Context) error {
	verified := false
	client, err := t.connect(ctx, &ssh.ClientConfig{
		HostKeyCallback: func(name string, address net.Addr, key ssh.PublicKey) error {
			if err := t.checkKey(name, address, key); err != nil {
				return err
			}
			verified = true
			return errProbeFinished
		},
	})
	if verified {
		return nil
	}
	if err == nil {
		return errors.Join(ErrHostKey, client.Close())
	}
	return err
}

// logIn checks the host key again, before the password is sent.
func (t Target) logIn(ctx context.Context, username, password string) (*ssh.Client, error) {
	passwordSent := false
	sendPassword := func() (string, error) {
		passwordSent = true
		return password, nil
	}
	client, err := t.connect(ctx, &ssh.ClientConfig{
		User: username, Auth: []ssh.AuthMethod{ssh.PasswordCallback(sendPassword)}, HostKeyCallback: t.checkKey,
	})
	if err != nil && passwordSent && !isConnectionLoss(err) {
		return nil, errWrongPassword
	}
	return client, err
}

// isConnectionLoss separates a broken connection from a refused password, for
// which the SSH library has no error of its own.
func isConnectionLoss(err error) bool {
	var network net.Error
	return errors.Is(err, io.EOF) || errors.As(err, &network)
}

func (t Target) checkKey(name string, address net.Addr, key ssh.PublicKey) error {
	if err := ssh.FixedHostKey(t.HostKey)(name, address, key); err != nil {
		return fmt.Errorf("%w: %w", ErrHostKey, err)
	}
	return nil
}

func (t Target) connect(ctx context.Context, config *ssh.ClientConfig) (*ssh.Client, error) {
	config.HostKeyAlgorithms = []string{t.HostKey.Type()}
	dialer := net.Dialer{Timeout: dialTimeout}
	connection, err := dialer.DialContext(ctx, "tcp", t.Address)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	client, err := handshake(connection, t.Address, config)
	if err != nil {
		return nil, errors.Join(classify(err), ignoreClosed(connection.Close()))
	}
	return client, nil
}

func handshake(connection net.Conn, address string, config *ssh.ClientConfig) (*ssh.Client, error) {
	if err := connection.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return nil, fmt.Errorf("limit the login time: %w", err)
	}
	secured, channels, requests, err := ssh.NewClientConn(connection, address, config)
	if err != nil {
		return nil, err
	}
	client := ssh.NewClient(secured, channels, requests)
	if err := connection.SetDeadline(time.Time{}); err != nil {
		return nil, errors.Join(fmt.Errorf("lift the login time limit: %w", err), client.Close())
	}
	return client, nil
}

func classify(cause error) error {
	var noCommonAlgorithm *ssh.AlgorithmNegotiationError
	if errors.Is(cause, ErrHostKey) {
		return cause
	}
	if errors.As(cause, &noCommonAlgorithm) {
		return fmt.Errorf("%w: %w", ErrHostKey, cause)
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, cause)
}

func ignoreClosed(err error) error {
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}
