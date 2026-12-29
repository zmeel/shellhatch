//go:build containers

package browser

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/zmeel/shellhatch/internal/access"
	"github.com/zmeel/shellhatch/internal/access/accesstest"
	"github.com/zmeel/shellhatch/internal/admin"
)

// cloudflare plays Access and the tunnel. It adds a signed token to every
// request, as the real one does. Paths under /test/ let a test steer it.
type cloudflare struct {
	t      *testing.T
	team   *accesstest.Team
	socket string

	mutex sync.Mutex
	// lifetime of the next tokens, or zero to demand a new sign-in.
	lifetime time.Duration
	offline  bool
	// cut breaks the connections that are open now.
	cut chan struct{}
}

func (c *cloudflare) routes() http.Handler {
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(&url.URL{Scheme: "http", Host: serverAddress})
		request.Out.Host = request.In.Host
		request.Out.Header.Set(access.Header, c.token())
		// Each test counts as another client, with its own rate limit.
		request.Out.Header.Set("Cf-Connecting-Ip", request.In.Header.Get("Test-Client"))
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /test/setup-code", c.issueCode)
	mux.HandleFunc("POST /test/access", c.setAccess)
	mux.Handle("/", c.gate(proxy))
	return mux
}

func startCloudflare(t *testing.T, stub *cloudflare, certificate tls.Certificate) {
	t.Helper()
	server := &http.Server{
		Addr: "127.0.0.1:18443", Handler: stub.routes(), ReadHeaderTimeout: 5 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13},
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServeTLS("", "") }()
	t.Cleanup(func() {
		if err := errors.Join(server.Close(), <-stopped); !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
}

func (c *cloudflare) state() (lifetime time.Duration, offline bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.lifetime, c.offline
}

func (c *cloudflare) token() string {
	lifetime, _ := c.state()
	claims := accesstest.Claims()
	claims["exp"] = time.Now().Add(lifetime).Unix()
	return c.team.Token(c.t, claims)
}

// gate redirects to another site when Access wants a new sign-in.
func (c *cloudflare) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		lifetime, offline := c.state()
		switch {
		case offline:
			panic(http.ErrAbortHandler)
		case lifetime == 0:
			http.Redirect(response, request, "https://team.cloudflareaccess.com/login", http.StatusFound)
		default:
			c.serveUntilCut(next, response, request)
		}
	})
}

func (c *cloudflare) serveUntilCut(next http.Handler, response http.ResponseWriter, request *http.Request) {
	c.mutex.Lock()
	cut := c.cut
	c.mutex.Unlock()
	ctx, stop := context.WithCancel(request.Context())
	defer stop()
	go func() {
		select {
		case <-cut:
			stop()
		case <-ctx.Done():
		}
	}()
	next.ServeHTTP(response, request.WithContext(ctx))
}

func (c *cloudflare) setAccess(response http.ResponseWriter, request *http.Request) {
	lifetime, err := time.ParseDuration(request.FormValue("lifetime"))
	if err != nil {
		http.Error(response, err.Error(), http.StatusBadRequest)
		return
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.lifetime, c.offline = lifetime, request.FormValue("offline") == "yes"
	close(c.cut)
	c.cut = make(chan struct{})
}

func (c *cloudflare) issueCode(response http.ResponseWriter, request *http.Request) {
	code, err := admin.RequestSetupCode(request.Context(), c.socket)
	if err != nil {
		http.Error(response, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := io.WriteString(response, code); err != nil {
		c.t.Error(err)
	}
}

// newCertificate also returns the hash of its key. Browsers offer passkeys only
// on trusted sites, and the tests tell them to trust just this key.
func newCertificate(t *testing.T) (certificate tls.Certificate, keyHash []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
	}
	der, certificateErr := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	encodedKey, keyErr := x509.MarshalPKIXPublicKey(key.Public())
	if err := errors.Join(certificateErr, keyErr); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(encodedKey)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, hash[:]
}
