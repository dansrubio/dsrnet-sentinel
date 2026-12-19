// modules/alerts/notifier_webhook_test.go
// Tests for the webhook notifier against httptest servers.
// Used by go test; depends on modules/domain.

package alerts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func testEvent() domain.Event {
	return domain.Event{
		Type:     "dns_failure",
		Severity: domain.SeverityError,
		Labels:   domain.Labels{"rule": "dns", "host": "example.com"},
		Payload:  map[string]any{"rule": "dns", "threshold": 2},
	}
}

func TestWebhookNotifierPostsJSON(t *testing.T) {
	var (
		method, contentType string
		body                []byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, contentType = r.Method, r.Header.Get("Content-Type")
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	n := NewWebhookNotifier(srv.URL, time.Second)
	n.clock = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	if err := n.Notify(context.Background(), testEvent()); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if method != http.MethodPost || contentType != "application/json" {
		t.Errorf("request = %s %q, want POST application/json", method, contentType)
	}
	var got decoded
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body %q is not JSON: %v", body, err)
	}
	if got.TS != "2026-01-02T03:04:05Z" || got.Type != "dns_failure" || got.Severity != "error" ||
		got.Labels["host"] != "example.com" || got.Payload["threshold"] != float64(2) {
		t.Errorf("body = %+v", got)
	}
}

func TestWebhookNotifierStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()

	err := NewWebhookNotifier(srv.URL, time.Second).Notify(context.Background(), testEvent())
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("Notify = %v, want an error with the status 500", err)
	}
	if strings.Contains(err.Error(), srv.URL) {
		t.Errorf("error %q leaks the URL", err)
	}
}

func TestWebhookNotifierTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	err := NewWebhookNotifier(srv.URL, 50*time.Millisecond).Notify(context.Background(), testEvent())
	if err == nil {
		t.Fatal("Notify succeeded, want a timeout error")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Notify took %s, want about the 50ms timeout", elapsed)
	}
	if strings.Contains(err.Error(), srv.URL) {
		t.Errorf("error %q leaks the URL", err)
	}
}

func TestWebhookNotifierHonorsContext(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := NewWebhookNotifier(srv.URL, time.Minute).Notify(ctx, testEvent()); err == nil {
		t.Fatal("Notify succeeded, want the context deadline to apply")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Notify took %s, want about the 50ms deadline", elapsed)
	}
}

func TestWebhookNotifierNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens any more

	err := NewWebhookNotifier(url, time.Second).Notify(context.Background(), testEvent())
	if err == nil || !strings.Contains(err.Error(), "alerts: webhook: send") {
		t.Fatalf("Notify = %v, want a wrapped send error", err)
	}
}
