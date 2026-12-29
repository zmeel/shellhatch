package session

import (
	"testing"
	"testing/synctest"
	"time"
)

var testLimits = Limits{Idle: 30 * time.Minute, Absolute: 12 * time.Hour, Lease: 3 * time.Minute}

func ended(session *Session) bool {
	synctest.Wait()
	select {
	case <-session.Done():
		return true
	default:
		return false
	}
}

func expectAlive(t *testing.T, manager *Manager, id string, want bool) {
	t.Helper()
	if _, found := manager.Find(id, "me"); found != want {
		t.Errorf("after %v: session found = %v, want %v", time.Now(), found, want)
	}
}

// V-06: a session is found only with its own ID and for its own user.
func TestSessionBelongsToOneUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(testLimits)
		defer manager.EndAll()
		id, _ := manager.Create("me")
		expectAlive(t, manager, id, true)
		expectAlive(t, manager, id+"x", false)
		expectAlive(t, manager, "", false)
		if _, found := manager.Find(id, "someone else"); found {
			t.Error("another Access user can use the session")
		}
	})
}

// V-06: idle timeout, with and without input.
func TestIdleTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(testLimits)
		id, session := manager.Create("me")
		time.Sleep(29 * time.Minute)
		session.RecordInput()
		time.Sleep(29 * time.Minute)
		expectAlive(t, manager, id, true)
		time.Sleep(time.Minute)
		expectAlive(t, manager, id, false)
		if !ended(session) {
			t.Error("nobody was told that the session ended")
		}
	})
}

// V-06: heartbeats do not keep an unattended session alive.
func TestHeartbeatsDoNotExtendSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(testLimits)
		id, session := manager.Create("me")
		for range 30 {
			time.Sleep(time.Minute)
			session.RecordPassage()
		}
		expectAlive(t, manager, id, false)
	})
}

// V-06: constant input does not extend a session forever.
func TestAbsoluteTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(testLimits)
		id, session := manager.Create("me")
		for range 12*6 - 1 {
			time.Sleep(10 * time.Minute)
			session.RecordInput()
		}
		expectAlive(t, manager, id, true)
		time.Sleep(10 * time.Minute)
		expectAlive(t, manager, id, false)
	})
}

func TestStatus(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := newSession("me", testLimits)
		time.Sleep(10 * time.Minute)
		if status := session.Status(); status != (Status{RemainingSeconds: 1200, Extendable: true, IdleMinutes: 30}) {
			t.Errorf("status %+v", status)
		}
		time.Sleep(11*time.Hour + 40*time.Minute)
		session.RecordInput()
		if status := session.Status(); status != (Status{RemainingSeconds: 600, Extendable: false, IdleMinutes: 30}) {
			t.Errorf("status near the end %+v", status)
		}
	})
}

// V-07: the lease ends without requests through Cloudflare.
func TestLease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := newSession("me", testLimits)
		time.Sleep(2 * time.Minute)
		session.RecordPassage()
		time.Sleep(2 * time.Minute)
		if session.LeaseExpired() {
			t.Error("lease expired in spite of a heartbeat")
		}
		time.Sleep(time.Minute)
		if !session.LeaseExpired() {
			t.Error("lease did not expire")
		}
	})
}

// V-09: logout ends every session.
func TestEndAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(testLimits)
		firstID, first := manager.Create("me")
		secondID, second := manager.Create("me")
		manager.EndAll()
		expectAlive(t, manager, firstID, false)
		expectAlive(t, manager, secondID, false)
		if !ended(first) || !ended(second) {
			t.Error("a session did not end")
		}
	})
}

// V-21: the number of sessions is bounded, and the oldest goes first.
func TestOldestSessionMakesRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(testLimits)
		defer manager.EndAll()
		oldest, _ := manager.Create("me")
		time.Sleep(time.Second)
		second, _ := manager.Create("me")
		for range maxSessions - 1 {
			manager.Create("me")
		}
		expectAlive(t, manager, oldest, false)
		expectAlive(t, manager, second, true)
	})
}
