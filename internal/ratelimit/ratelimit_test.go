package ratelimit

import (
	"strconv"
	"testing"
	"testing/synctest"
	"time"
)

func takeAll(limiter *Limiter, key string, count int) (allowed int, lastWait time.Duration) {
	for range count {
		wait, ok := limiter.Take(key)
		if ok {
			allowed++
		}
		lastWait = wait
	}
	return allowed, lastWait
}

// V-11: the limit triggers, says how long to wait, and recovers without help.
func TestLimitRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := New(5, 2*time.Minute)
		allowed, wait := takeAll(limiter, "me", 50)
		if allowed != 5 || wait != 2*time.Minute {
			t.Fatalf("allowed %d, wait %v", allowed, wait)
		}
		time.Sleep(2 * time.Minute)
		if allowed, _ := takeAll(limiter, "me", 5); allowed != 1 {
			t.Errorf("after one interval: allowed %d, want 1", allowed)
		}
		time.Sleep(10 * time.Minute)
		if allowed, _ := takeAll(limiter, "me", 50); allowed != 5 {
			t.Errorf("after full recovery: allowed %d, want 5", allowed)
		}
	})
}

// V-11: one client cannot use up the attempts of another.
func TestKeysAreIndependent(t *testing.T) {
	limiter := New(3, time.Minute)
	takeAll(limiter, "attacker", 100)
	if allowed, _ := takeAll(limiter, "me", 3); allowed != 3 {
		t.Errorf("allowed %d, want 3", allowed)
	}
}

// V-22: successful logins do not count.
func TestGiveBack(t *testing.T) {
	limiter := New(2, time.Minute)
	for range 10 {
		if _, ok := limiter.Take("me"); !ok {
			t.Fatal("a successful attempt was counted")
		}
		limiter.GiveBack("me")
	}
}

// V-21: many addresses do not fill the memory.
func TestMemoryIsBounded(t *testing.T) {
	limiter := New(1, time.Hour)
	for number := range 5 * maxKeys {
		limiter.Take(strconv.Itoa(number))
	}
	if len(limiter.fullAt) > maxKeys {
		t.Errorf("%d keys", len(limiter.fullAt))
	}
}
