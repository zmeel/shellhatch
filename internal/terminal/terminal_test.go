package terminal

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

const detachTimeout = 15 * time.Minute

// fakeShell sends back what is typed.
type fakeShell struct {
	*io.PipeReader
	*io.PipeWriter
	sizes chan Size
}

func newFakeShell() *fakeShell {
	reader, writer := io.Pipe()
	return &fakeShell{PipeReader: reader, PipeWriter: writer, sizes: make(chan Size, 10)}
}

func (s *fakeShell) Resize(columns, rows int) error {
	s.sizes <- Size{columns, rows}
	return nil
}

func (s *fakeShell) Close() error { return s.PipeWriter.Close() }

func managerWith(shell Shell, err error) *Manager {
	open := func(context.Context, OpenRequest) (Shell, error) { return shell, err }
	return NewManager(open, 2, detachTimeout)
}

func openTerminal(t *testing.T, manager *Manager) *Terminal {
	t.Helper()
	opened, err := manager.Open("me", "client", Size{80, 24})
	if err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
	return opened
}

func expectOpen(t *testing.T, manager *Manager, id string, want bool) {
	t.Helper()
	synctest.Wait()
	if _, found := manager.Find(id, "me"); found != want {
		t.Errorf("terminal found = %v, want %v", found, want)
	}
}

func expectNext(t *testing.T, view *View, want string) {
	t.Helper()
	data, err := view.Next(t.Context())
	if err != nil || string(data) != want {
		t.Errorf("output %q, error %v, want %q", data, err, want)
	}
	view.Confirm(len(data))
}

// V-08: a terminal belongs to one user.
func TestOwnership(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := managerWith(newFakeShell(), nil)
		opened := openTerminal(t, manager)
		defer manager.CloseAll()
		expectOpen(t, manager, opened.ID, true)
		if _, found := manager.Find(opened.ID, "someone else"); found {
			t.Error("another user finds the terminal")
		}
		if len(manager.List("me")) != 1 || len(manager.List("someone else")) != 0 {
			t.Error("the list shows terminals of another user")
		}
	})
}

func typeAndExpect(t *testing.T, opened *Terminal, view *View, text string) {
	t.Helper()
	typed := make(chan error, 1)
	go func() { typed <- opened.Type([]byte(text)) }()
	expectNext(t, view, text)
	if err := <-typed; err != nil {
		t.Error(err)
	}
}

func TestReattachReplaysOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := managerWith(newFakeShell(), nil)
		opened := openTerminal(t, manager)
		defer manager.CloseAll()
		first := opened.Attach()
		typeAndExpect(t, opened, first, "hello")
		first.Detach()
		second := opened.Attach()
		if !second.Replaying() {
			t.Error("old output is not marked as old")
		}
		expectNext(t, second, "hello")
		if second.Replaying() {
			t.Error("live output is marked as old")
		}
	})
}

// V-09: a detached terminal closes on time, and only when it stays detached.
func TestDetachTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := managerWith(newFakeShell(), nil)
		opened := openTerminal(t, manager)
		view := opened.Attach()
		time.Sleep(10 * detachTimeout)
		expectOpen(t, manager, opened.ID, true)
		view.Detach()
		time.Sleep(detachTimeout - time.Second)
		view = opened.Attach()
		time.Sleep(time.Hour)
		expectOpen(t, manager, opened.ID, true)
		view.Detach()
		time.Sleep(detachTimeout)
		expectOpen(t, manager, opened.ID, false)
		if !errors.Is(opened.Ended(), ErrClosed) {
			t.Errorf("ended because of %v", opened.Ended())
		}
	})
}

// V-08: when the first browser leaves after a takeover, nothing closes.
func TestLeavingAfterTakeover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := managerWith(newFakeShell(), nil)
		opened := openTerminal(t, manager)
		defer manager.CloseAll()
		first := opened.Attach()
		opened.Attach()
		first.Detach()
		time.Sleep(2 * detachTimeout)
		expectOpen(t, manager, opened.ID, true)
	})
}

// V-09: logout closes everything, also when a program floods a slow browser.
func TestCloseAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shell := newFakeShell()
		manager := managerWith(shell, nil)
		opened := openTerminal(t, manager)
		opened.Attach()
		go func() {
			for opened.Type(make([]byte, 32<<10)) == nil {
				continue
			}
		}()
		time.Sleep(time.Second)
		manager.CloseAll()
		expectOpen(t, manager, opened.ID, false)
	})
}

// V-21: the number of terminals is limited, and a closed one makes room.
func TestMaximum(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := managerWith(newFakeShell(), nil)
		first := openTerminal(t, manager)
		openTerminal(t, manager)
		if _, err := manager.Open("me", "client", Size{}); !errors.Is(err, ErrTooMany) {
			t.Errorf("third terminal: %v", err)
		}
		first.Close()
		synctest.Wait()
		openTerminal(t, manager)
		manager.CloseAll()
	})
}

func TestEndings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shell := newFakeShell()
		opened := openTerminal(t, managerWith(shell, nil))
		if err := shell.Close(); err != nil {
			t.Fatal(err)
		}
		if err := opened.Ended(); err != nil {
			t.Errorf("after leaving the shell: %v", err)
		}
		refused := errors.New("refused")
		if err := openTerminal(t, managerWith(nil, refused)).Ended(); !errors.Is(err, refused) {
			t.Errorf("after a refused login: %v", err)
		}
	})
}

// V-24: a key is replaced once the page has stored the next one.
func TestReconnectKeys(t *testing.T) {
	var keys reconnectKeys
	first := keys.issue()
	keys.confirmStored()
	second := keys.issue()
	if !keys.matches(first) || !keys.matches(second) {
		t.Error("a key was lost before the page stored the next one")
	}
	keys.confirmStored()
	if keys.matches(first) || !keys.matches(second) || keys.matches("") {
		t.Error("the replaced key still works")
	}
}

// A new size reaches the shell, also when it changed during the login.
func TestResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shell := newFakeShell()
		opened := newTerminal("me", Size{80, 24}, detachTimeout, func(error) {})
		if err := opened.Resize(Size{100, 30}); err != nil || opened.currentSize() != (Size{100, 30}) {
			t.Errorf("size %v, error %v", opened.currentSize(), err)
		}
		opened.useShell(shell)
		if err := opened.Resize(Size{120, 40}); err != nil || <-shell.sizes != (Size{120, 40}) {
			t.Errorf("the shell did not get the size: %v", err)
		}
	})
}
