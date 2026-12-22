// modules/diagnostics/httpheaders_test.go
// Fixture tests for the HTTP header checker using a local test server.
// Run by developers and CI; depends on modules/diagnostics and the standard library.

package diagnostics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPHeaderChecker(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusFound)
	})
	mux.HandleFunc("/final", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Test", "yes")
		w.Header().Set("Server", "fixture")
		w.WriteHeader(http.StatusCreated)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	checker := &HTTPHeaderChecker{Client: srv.Client(), Timeout: 2 * time.Second}
	res, err := checker.Check(context.Background(), srv.URL+"/start")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusCreated || res.StatusText != "Created" {
		t.Errorf("status = %d %q", res.Status, res.StatusText)
	}
	if res.Headers.Get("X-Test") != "yes" || res.Headers.Get("Server") != "fixture" {
		t.Errorf("headers = %v", res.Headers)
	}
	if len(res.Redirects) != 1 || res.Redirects[0] != srv.URL+"/final" {
		t.Errorf("redirects = %v", res.Redirects)
	}
	if res.FinalURL != srv.URL+"/final" || res.Proto == "" || res.TLS {
		t.Errorf("result = %+v", res)
	}
	if _, err := checker.Check(context.Background(), "not a url"); err == nil {
		t.Fatal("expected an error for an invalid URL")
	}
}
