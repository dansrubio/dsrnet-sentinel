// modules/platform/http_test.go
// Tests for HTTPClientProber against local httptest servers.
// Run by developers and CI; depends on modules/platform and the standard library.

package platform

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestHTTPOptions(t *testing.T) {
	p := NewHTTPClientProber()
	if p.timeout != 5*time.Second || !p.verifyTLS || p.maxRedirects != 5 {
		t.Errorf("defaults = %v %v %v", p.timeout, p.verifyTLS, p.maxRedirects)
	}
	p = NewHTTPClientProber(WithHTTPTimeout(time.Second), WithHTTPTLSVerify(false), WithHTTPMaxRedirects(1))
	if p.timeout != time.Second || p.verifyTLS || p.maxRedirects != 1 {
		t.Errorf("options = %v %v %v", p.timeout, p.verifyTLS, p.maxRedirects)
	}
	if p.client.Timeout != time.Second {
		t.Errorf("client timeout = %v", p.client.Timeout)
	}
}

func TestProbeStatuses(t *testing.T) {
	srv := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			fmt.Fprint(w, "fine")
		case "/fail":
			http.Error(w, "broken", http.StatusInternalServerError)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		}
	}))

	tests := []struct {
		path   string
		status int
		ok     bool
	}{
		{"/ok", 200, true},
		{"/fail", 500, false},
		{"/redirect", 200, true}, // followed to /ok
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			res, err := NewHTTPClientProber().Probe(context.Background(), srv.URL+tt.path)
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != tt.status || res.OK != tt.ok || res.URL != srv.URL+tt.path {
				t.Errorf("result = %+v", res)
			}
			if !res.TLSValid {
				t.Error("TLSValid must be true for http:// URLs")
			}
			if res.Duration <= 0 {
				t.Errorf("Duration = %v", res.Duration)
			}
			if res.Err != "" {
				t.Errorf("Err = %q", res.Err)
			}
		})
	}
}

func TestProbeRedirectWithoutFollowingIsOK(t *testing.T) {
	// A 3xx that is final (no limit hit) still counts as OK: 200 <= status < 400.
	srv := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	}))
	res, err := NewHTTPClientProber().Probe(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusNotModified || !res.OK {
		t.Errorf("result = %+v", res)
	}
}

func TestProbeMaxRedirects(t *testing.T) {
	var hits int
	srv := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, fmt.Sprintf("/next%d", hits), http.StatusFound) // never ends
	}))

	res, err := NewHTTPClientProber(WithHTTPMaxRedirects(2)).Probe(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 { // the first request plus 2 redirects
		t.Errorf("server saw %d requests, want 3", hits)
	}
	if res.Status != http.StatusFound || res.OK || !strings.Contains(res.Err, "2 redirects") {
		t.Errorf("result = %+v", res)
	}
}

func TestProbeTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "secure")
	}))
	t.Cleanup(srv.Close)

	t.Run("self-signed certificate is rejected by default", func(t *testing.T) {
		res, err := NewHTTPClientProber().Probe(context.Background(), srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if res.OK || res.TLSValid || res.Err == "" {
			t.Errorf("result = %+v, want a failed, invalid TLS probe", res)
		}
	})

	t.Run("verification off accepts it but does not claim validity", func(t *testing.T) {
		res, err := NewHTTPClientProber(WithHTTPTLSVerify(false)).Probe(context.Background(), srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK || res.Status != 200 || res.TLSValid {
			t.Errorf("result = %+v, want OK with TLSValid=false", res)
		}
	})

	t.Run("a trusted certificate is valid", func(t *testing.T) {
		p := NewHTTPClientProber()
		pool := x509.NewCertPool()
		pool.AddCert(srv.Certificate())
		p.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			RootCAs:    pool,
		}
		res, err := p.Probe(context.Background(), srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK || !res.TLSValid {
			t.Errorf("result = %+v, want OK and TLSValid", res)
		}
	})
}

func TestProbeTransportFailureIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens any more

	res, err := NewHTTPClientProber().Probe(context.Background(), url)
	if err != nil {
		t.Fatalf("a transport failure must be reported in the result: %v", err)
	}
	if res.OK || res.Err == "" || res.Status != 0 {
		t.Errorf("result = %+v", res)
	}
}

func TestProbeTimeoutIsNotAnError(t *testing.T) {
	release := make(chan struct{})
	srv := newServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release) }) // runs before srv.Close, which waits for handlers

	res, err := NewHTTPClientProber(WithHTTPTimeout(100*time.Millisecond)).Probe(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("a timeout must be reported in the result: %v", err)
	}
	if res.OK || res.Err == "" {
		t.Errorf("result = %+v", res)
	}
}

func TestProbeCanceledContext(t *testing.T) {
	release := make(chan struct{})
	srv := newServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := NewHTTPClientProber().Probe(ctx, srv.URL)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if _, err := NewHTTPClientProber().Probe(ctx, srv.URL); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestProbeInvalidURL(t *testing.T) {
	res, err := NewHTTPClientProber().Probe(context.Background(), "://bad")
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Err == "" {
		t.Errorf("result = %+v", res)
	}
}
