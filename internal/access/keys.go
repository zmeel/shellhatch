package access

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	// go-oidc fetches the keys again for every token it cannot verify. Without
	// a limit, junk tokens could make the server send endless requests.
	keyFetchInterval = 30 * time.Second
	keyFetchTimeout  = 10 * time.Second
)

var errFetchedRecently = errors.New("signing keys were fetched less than 30 seconds ago")

type limitedKeys struct {
	*oidc.RemoteKeySet
	limiter *fetchLimiter
}

func newLimitedKeys(address string, transport http.RoundTripper) *limitedKeys {
	limiter := &fetchLimiter{next: transport}
	client := &http.Client{Transport: limiter, Timeout: keyFetchTimeout}
	ctx := oidc.ClientContext(context.Background(), client)
	return &limitedKeys{RemoteKeySet: oidc.NewRemoteKeySet(ctx, address), limiter: limiter}
}

// unavailable reports whether the last real attempt to fetch the keys failed.
func (k *limitedKeys) unavailable() bool {
	k.limiter.mutex.Lock()
	defer k.limiter.mutex.Unlock()
	return k.limiter.lastFailed
}

type fetchLimiter struct {
	next http.RoundTripper

	mutex      sync.Mutex
	lastFetch  time.Time
	lastFailed bool
}

func (l *fetchLimiter) RoundTrip(request *http.Request) (*http.Response, error) {
	if !l.start() {
		return nil, errFetchedRecently
	}
	response, err := l.next.RoundTrip(request)
	l.finish(err == nil && response.StatusCode == http.StatusOK)
	return response, err
}

func (l *fetchLimiter) start() bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if !l.lastFetch.IsZero() && time.Since(l.lastFetch) < keyFetchInterval {
		return false
	}
	l.lastFetch = time.Now()
	return true
}

func (l *fetchLimiter) finish(succeeded bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.lastFailed = !succeeded
}
