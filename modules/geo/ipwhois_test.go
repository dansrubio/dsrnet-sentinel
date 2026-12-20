// modules/geo/ipwhois_test.go
// Tests for the ipwho.is HTTP provider against a local test server.
// Dependencies: standard library only (same package).

package geo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const ipwhoisFixture = `{
  "ip": "8.8.8.8", "success": true, "type": "IPv4",
  "continent": "North America", "country": "United States", "country_code": "US",
  "region": "California", "region_code": "CA", "city": "Mountain View",
  "latitude": 37.3860517, "longitude": -122.0838511, "is_eu": false,
  "postal": "94035", "calling_code": "1", "capital": "Washington D.C.",
  "asn": "AS15169", "org": "Google LLC", "isp": "Google LLC",
  "timezone": {"id": "America/Los_Angeles", "abbr": "PDT", "is_dst": true,
               "offset": -25200, "utc_offset": "-07:00"},
  "connection": {"asn": 15169, "org": "Google LLC", "isp": "Google LLC", "domain": "google.com"}
}`

func TestIPWhoisLookupSelfAndIP(t *testing.T) {
	var lastPath, lastAgent atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath.Store(r.URL.Path)
		lastAgent.Store(r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(ipwhoisFixture))
	}))
	defer srv.Close()

	p := NewIPWhoisProvider(Options{BaseURL: srv.URL})
	info, err := p.Lookup(context.Background(), "")
	if err != nil {
		t.Fatalf("Lookup self: %v", err)
	}
	if info.IP != "8.8.8.8" || !info.Success || info.City != "Mountain View" ||
		info.CountryCode != "US" || info.Connection.ASN != 15169 || info.Timezone.ID != "America/Los_Angeles" {
		t.Errorf("unexpected info: %+v", info)
	}
	if got := lastPath.Load(); got != "/" {
		t.Errorf("self path = %v, want /", got)
	}
	if got := lastAgent.Load(); got != defaultUserAgent {
		t.Errorf("user agent = %v, want %q", got, defaultUserAgent)
	}

	if _, err := p.Lookup(context.Background(), "1.2.3.4"); err != nil {
		t.Fatalf("Lookup ip: %v", err)
	}
	if got := lastPath.Load(); got != "/1.2.3.4" {
		t.Errorf("ip path = %v, want /1.2.3.4", got)
	}

	custom := NewIPWhoisProvider(Options{BaseURL: srv.URL, UserAgent: "test-agent/1"})
	if _, err := custom.Lookup(context.Background(), ""); err != nil {
		t.Fatalf("Lookup custom UA: %v", err)
	}
	if got := lastAgent.Load(); got != "test-agent/1" {
		t.Errorf("custom user agent = %v", got)
	}
}

func TestIPWhoisRateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "42")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	p := NewIPWhoisProvider(Options{BaseURL: srv.URL})
	_, err := p.Lookup(context.Background(), "")
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if !strings.Contains(err.Error(), "42") {
		t.Errorf("err must carry Retry-After: %v", err)
	}
}

func TestIPWhoisErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"server error", http.StatusInternalServerError, "boom", "500"},
		{"unsuccessful", http.StatusOK, `{"success":false,"message":"Reserved IP"}`, "Reserved IP"},
		{"malformed", http.StatusOK, `{nope`, "decode"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			p := NewIPWhoisProvider(Options{BaseURL: srv.URL})
			_, err := p.Lookup(context.Background(), "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want containing %q", err, tc.want)
			}
		})
	}
}
