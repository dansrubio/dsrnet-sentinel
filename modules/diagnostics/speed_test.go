// modules/diagnostics/speed_test.go
// Fixture tests for the HTTP speed test using a local test server.
// Run by developers and CI; depends on modules/diagnostics and the standard library.

package diagnostics

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSpeedTesterRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__down":
			n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
			if n > 0 {
				_, _ = w.Write(make([]byte, n))
			}
		case "/__up":
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tester := &SpeedTester{
		Client:   srv.Client(),
		BaseURL:  srv.URL,
		Duration: 2 * time.Second,
		Samples:  3,
		MaxBytes: 64 << 10,
	}
	res, err := tester.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.DownloadBytes != 64<<10 {
		t.Errorf("DownloadBytes = %d, want %d", res.DownloadBytes, 64<<10)
	}
	if res.UploadBytes != 64<<10 {
		t.Errorf("UploadBytes = %d, want %d", res.UploadBytes, 64<<10)
	}
	if res.DownloadMbps <= 0 || res.UploadMbps <= 0 || res.Latency <= 0 {
		t.Errorf("result = %+v, want positive measurements", res)
	}
}

func TestSpeedTesterStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, strings.Repeat("x", 10), http.StatusInternalServerError)
	}))
	defer srv.Close()
	tester := &SpeedTester{Client: srv.Client(), BaseURL: srv.URL, Duration: time.Second, Samples: 1, MaxBytes: 1024}
	if _, err := tester.Run(context.Background()); err == nil {
		t.Fatal("expected an error for HTTP 500 responses")
	}
}
