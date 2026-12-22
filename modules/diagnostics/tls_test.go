// modules/diagnostics/tls_test.go
// Fixture tests for the TLS certificate checker using a local TLS server.
// Run by developers and CI; depends on modules/diagnostics and the standard library.

package diagnostics

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTLSChecker(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	checker := &TLSChecker{Timeout: 2 * time.Second, RootCAs: pool}
	target := srv.Listener.Addr().String()
	res, err := checker.Check(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Verified {
		t.Errorf("Verified = false, VerifyError = %q", res.VerifyError)
	}
	if res.Version == "" || res.Cipher == "" || len(res.Certificates) == 0 {
		t.Errorf("result = %+v", res)
	}
	if res.Certificates[0].Subject == "" || res.Certificates[0].Issuer == "" {
		t.Errorf("cert = %+v", res.Certificates[0])
	}

	untrusted := &TLSChecker{Timeout: 2 * time.Second, RootCAs: x509.NewCertPool()}
	bad, err := untrusted.Check(context.Background(), "https://"+target+"/path")
	if err != nil {
		t.Fatal(err)
	}
	if bad.Verified || bad.VerifyError == "" || len(bad.Certificates) == 0 {
		t.Errorf("untrusted result = %+v", bad)
	}
}

func TestSplitTLSTarget(t *testing.T) {
	tests := []struct {
		in, host, addr string
		wantErr        bool
	}{
		{"example.com", "example.com", "example.com:443", false},
		{"example.com:8443", "example.com", "example.com:8443", false},
		{"https://example.com/path", "example.com", "example.com:443", false},
		{"http://example.com:8080", "example.com", "example.com:8080", false},
		{"", "", "", true},
		{"bad host", "", "", true},
	}
	for _, tt := range tests {
		host, addr, err := splitTLSTarget(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("splitTLSTarget(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && (host != tt.host || addr != tt.addr) {
			t.Errorf("splitTLSTarget(%q) = (%q, %q), want (%q, %q)", tt.in, host, addr, tt.host, tt.addr)
		}
	}
	if _, err := (&TLSChecker{}).Check(context.Background(), " "); err == nil || !strings.Contains(err.Error(), "tls") {
		t.Errorf("expected a tls error, got %v", err)
	}
}
