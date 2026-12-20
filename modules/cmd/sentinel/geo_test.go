// modules/cmd/sentinel/geo_test.go
// Tests for the sentinel geo command: cache reads, live lookups and privacy gating.
// Used by go test only; depends on net/http/httptest (fake provider), modules/geo and modules/store (seed helpers only).
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// geoFixtureJSON is one ipwho.is answer, in the shape the provider expects.
const geoFixtureJSON = `{"success":true,"ip":"8.8.8.8","type":"IPv4",` +
	`"continent":"North America","country":"United States","country_code":"US",` +
	`"region":"California","region_code":"CA","city":"Mountain View",` +
	`"latitude":37.386,"longitude":-122.0838,"is_eu":false,"postal":"94035",` +
	`"calling_code":"1","capital":"Washington D.C.","asn":"AS15169","org":"Google LLC",` +
	`"isp":"Google LLC","timezone":{"id":"America/Los_Angeles","abbr":"PDT",` +
	`"is_dst":true,"offset":-25200,"utc_offset":"-07:00"},` +
	`"connection":{"asn":15169,"org":"Google LLC","isp":"Google LLC","domain":"google.com"}}`

// geoTestServer records the requested paths; status selects the reply
// (200 fixture, anything else that status with a plain body).
func geoTestServer(t *testing.T, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var paths atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths.Add(1)
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("boom"))
			return
		}
		_, _ = w.Write([]byte(geoFixtureJSON))
	}))
	t.Cleanup(srv.Close)
	return srv, &paths
}

// writeGeoConfig rewrites env's config with storage, privacy and geo pointed
// at srvURL, like a user enabling geolocation against a test provider.
func writeGeoConfig(t *testing.T, env testEnv, srvURL string, geoEnabled, publicIP bool) {
	t.Helper()
	content := "[storage]\npath = '" + env.dbPath + "'\n\n" +
		"[privacy]\n"
	if geoEnabled {
		content += "geo = true\n"
	}
	if publicIP {
		content += "public_ip = true\n"
	}
	content += "\n[geo]\nbase_url = '" + srvURL + "'\n"
	if err := os.WriteFile(env.cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGeoDisabledByPrivacy(t *testing.T) {
	env := newTestEnv(t) // default config: privacy.geo and privacy.public_ip are off

	code, _, stderr := execCLI(t, env, "geo", "--format", "json")
	if code != exitGeneric {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, exitGeneric, stderr)
	}
	want := "geo lookup is disabled; enable privacy.public_ip or privacy.geo in config.toml"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
}

func TestGeoCachedLookupSkipsProvider(t *testing.T) {
	env := newTestEnv(t)
	srv, calls := geoTestServer(t, http.StatusOK)
	writeGeoConfig(t, env, srv.URL, false, true)

	// Seed what sentineld would have cached: the provider answer already
	// redacted down to public-IP-only fields.
	expiry := time.Now().UTC().Add(6 * time.Hour)
	seeded := geo.GeoInfo{Success: true, IP: "203.0.113.7", ASN: "AS64496", Org: "Example Org"}
	payload, err := seeded.Redact(false).JSON()
	if err != nil {
		t.Fatal(err)
	}
	env.seed(t, func(ctx context.Context, w *store.Writer) {
		if err := w.GeoCachePut(ctx, "self", payload, expiry); err != nil {
			t.Fatalf("seed cache: %v", err)
		}
	})

	code, stdout, stderr := execCLI(t, env, "geo", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	got := decodeJSON[geoPayload](t, stdout)
	if !got.Cached || got.IP != "203.0.113.7" || got.ASN != "AS64496" || got.Org != "Example Org" {
		t.Errorf("payload = %+v, want the seeded redacted entry as cached", got)
	}
	if got.City != "" || got.Country != "" || got.Latitude != 0 {
		t.Errorf("payload = %+v, want geo fields redacted away", got)
	}
	if got.ExpiresAt == nil || !got.ExpiresAt.Equal(expiry.Truncate(time.Millisecond)) {
		t.Errorf("expires_at = %v, want %v", got.ExpiresAt, expiry)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("provider calls = %d, want 0 (cache hit)", n)
	}
}

func TestGeoLiveLookup(t *testing.T) {
	env := newTestEnv(t)
	srv, calls := geoTestServer(t, http.StatusOK)
	writeGeoConfig(t, env, srv.URL, true, true)
	// No store seeding and no database file: --live must not need one.

	code, stdout, stderr := execCLI(t, env, "geo", "--live", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	got := decodeJSON[geoPayload](t, stdout)
	if got.Cached || got.IP != "8.8.8.8" || got.City != "Mountain View" ||
		got.CountryCode != "US" || got.Latitude != 37.386 || got.Timezone != "America/Los_Angeles" {
		t.Errorf("payload = %+v, want the live fixture uncached", got)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("provider calls = %d, want 1", n)
	}
}

func TestGeoLiveLookupForGivenIP(t *testing.T) {
	env := newTestEnv(t)
	var gotPath atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath.Store(r.URL.Path)
		_, _ = w.Write([]byte(geoFixtureJSON))
	}))
	t.Cleanup(srv.Close)
	writeGeoConfig(t, env, srv.URL, true, false)

	code, _, stderr := execCLI(t, env, "geo", "8.8.8.8", "--live", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	if p, _ := gotPath.Load().(string); p != "/8.8.8.8" {
		t.Errorf("provider path = %q, want /8.8.8.8", p)
	}
}

func TestGeoProviderErrorIsNetworkExit(t *testing.T) {
	env := newTestEnv(t)
	srv, _ := geoTestServer(t, http.StatusInternalServerError)
	writeGeoConfig(t, env, srv.URL, true, true)

	code, _, _ := execCLI(t, env, "geo", "--live", "--format", "json")
	if code != exitNetwork {
		t.Errorf("exit code = %d, want %d (provider HTTP 500)", code, exitNetwork)
	}
}

func TestGeoCachedWithoutStoreIsNoData(t *testing.T) {
	env := newTestEnv(t)
	srv, _ := geoTestServer(t, http.StatusOK)
	writeGeoConfig(t, env, srv.URL, true, true)
	// No database file: the cached read has nothing to answer from.

	code, _, _ := execCLI(t, env, "geo", "--format", "json")
	if code != exitNoData {
		t.Errorf("exit code = %d, want %d (missing store)", code, exitNoData)
	}
}
