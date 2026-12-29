// Package ratelimit slows down repeated attempts. Every limit refills by
// itself, so an attacker can never lock the user out for good.
package ratelimit

import (
	"sync"
	"time"
)

// maxKeys bounds memory when an attacker uses many addresses.
const maxKeys = 1024

// Limiter allows a burst of attempts per key, and one more every interval.
type Limiter struct {
	burst    int
	interval time.Duration

	mutex sync.Mutex
	// fullAt says per key when all used attempts have refilled.
	fullAt map[string]time.Time
}

// New creates a limiter.
func New(burst int, interval time.Duration) *Limiter {
	return &Limiter{burst: burst, interval: interval, fullAt: make(map[string]time.Time)}
}

// Take uses one attempt. If none is left, it returns how long to wait.
func (l *Limiter) Take(key string) (wait time.Duration, allowed bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	now := time.Now()
	l.forgetRefilled(now)
	fullAt := l.fullAt[key]
	if fullAt.Before(now) {
		fullAt = now
	}
	next := fullAt.Add(l.interval)
	wait = next.Sub(now) - time.Duration(l.burst)*l.interval
	if wait > 0 {
		return wait, false
	}
	l.fullAt[key] = next
	return 0, true
}

// GiveBack returns an attempt that turned out to be legitimate.
func (l *Limiter) GiveBack(key string) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if fullAt, exists := l.fullAt[key]; exists {
		l.fullAt[key] = fullAt.Add(-l.interval)
	}
}

func (l *Limiter) forgetRefilled(now time.Time) {
	if len(l.fullAt) < maxKeys {
		return
	}
	for key, fullAt := range l.fullAt {
		if fullAt.Before(now) {
			delete(l.fullAt, key)
		}
	}
	// Only someone with a valid Access token can get here. Starting over is
	// better than refusing the user because of an attacker.
	if len(l.fullAt) >= maxKeys {
		clear(l.fullAt)
	}
}
