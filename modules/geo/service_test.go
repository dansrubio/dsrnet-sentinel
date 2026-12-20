// modules/geo/service_test.go
// Tests for the cache-aware lookup service.
// Dependencies: standard library only (same package).

package geo

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeProvider struct {
	info  GeoInfo
	err   error
	calls int
}

func (f *fakeProvider) Lookup(_ context.Context, _ string) (GeoInfo, error) {
	f.calls++
	return f.info, f.err
}

type cacheEntry struct {
	payload string
	expires time.Time
}

type fakeCache struct {
	entries map[string]cacheEntry
	putErr  error
	puts    int
}

func newFakeCache() *fakeCache { return &fakeCache{entries: map[string]cacheEntry{}} }

func (c *fakeCache) GeoCacheGet(_ context.Context, key string, now time.Time) (string, time.Time, bool, error) {
	e, ok := c.entries[key]
	if !ok || !e.expires.After(now) {
		return "", time.Time{}, false, nil
	}
	return e.payload, e.expires, true, nil
}

func (c *fakeCache) GeoCachePut(_ context.Context, key, payload string, expiresAt time.Time) error {
	c.puts++
	if c.putErr != nil {
		return c.putErr
	}
	c.entries[key] = cacheEntry{payload: payload, expires: expiresAt}
	return nil
}

func TestServiceCachesRedactedResult(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	prov := &fakeProvider{info: fullInfo()}
	cache := newFakeCache()
	svc := NewService(prov,
		WithReader(cache), WithWriter(cache),
		WithAllowGeo(false), WithCacheTTL(time.Hour),
		WithClock(func() time.Time { return now }))

	info, cached, exp, err := svc.LookupWithExpiry(context.Background(), "")
	if err != nil {
		t.Fatalf("LookupWithExpiry: %v", err)
	}
	if cached || info.City != "" || info.Country != "" {
		t.Errorf("first lookup must be live and redacted: cached=%v info=%+v", cached, info)
	}
	if exp == nil || exp.Sub(now) != time.Hour {
		t.Errorf("expiry = %v, want now+1h", exp)
	}
	stored, ok := cache.entries["self"]
	if !ok {
		t.Fatal("nothing cached under the self key")
	}
	if strings.Contains(stored.payload, "Mountain View") || strings.Contains(stored.payload, "United States") {
		t.Errorf("precise fields reached the cache: %s", stored.payload)
	}
	if !strings.Contains(stored.payload, "8.8.8.8") || !strings.Contains(stored.payload, "Google LLC") {
		t.Errorf("ip/org must be cached: %s", stored.payload)
	}

	// Second lookup: cache hit, provider untouched.
	info, cached, exp, err = svc.LookupWithExpiry(context.Background(), "")
	if err != nil || !cached {
		t.Fatalf("second lookup: cached=%v err=%v", cached, err)
	}
	if prov.calls != 1 {
		t.Errorf("provider calls = %d, want 1", prov.calls)
	}
	if exp == nil || !exp.Equal(now.Add(time.Hour)) {
		t.Errorf("hit expiry = %v", exp)
	}
	if info.IP != "8.8.8.8" {
		t.Errorf("hit ip = %q", info.IP)
	}
}

func TestServiceExpiredAndCorruptEntriesRefetch(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	prov := &fakeProvider{info: fullInfo()}
	cache := newFakeCache()
	svc := NewService(prov, WithReader(cache), WithWriter(cache),
		WithAllowGeo(true), WithClock(func() time.Time { return now }))

	// Expired entry for an explicit IP.
	cache.entries["1.2.3.4"] = cacheEntry{payload: `{"success":true,"ip":"1.2.3.4"}`, expires: now.Add(-time.Minute)}
	info, cached, err := svc.Lookup(context.Background(), "1.2.3.4")
	if err != nil || cached || info.IP != "8.8.8.8" {
		t.Errorf("expired entry: cached=%v info.IP=%q err=%v", cached, info.IP, err)
	}

	// Corrupt (undecodable) entry falls through to the provider.
	cache.entries["self"] = cacheEntry{payload: `{broken`, expires: now.Add(time.Hour)}
	if _, cached, err := svc.Lookup(context.Background(), ""); err != nil || cached {
		t.Errorf("corrupt entry: cached=%v err=%v", cached, err)
	}
	if prov.calls != 2 {
		t.Errorf("provider calls = %d, want 2", prov.calls)
	}
}

func TestServiceReRedactsCachedFullInfo(t *testing.T) {
	now := time.Now().UTC()
	payload, err := fullInfo().JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	cache := newFakeCache()
	cache.entries["self"] = cacheEntry{payload: payload, expires: now.Add(time.Hour)}
	prov := &fakeProvider{err: errors.New("must not be called")}
	svc := NewService(prov, WithReader(cache), WithAllowGeo(false),
		WithClock(func() time.Time { return now }))

	info, cached, err := svc.Lookup(context.Background(), "")
	if err != nil || !cached {
		t.Fatalf("Lookup: cached=%v err=%v", cached, err)
	}
	if info.City != "" || info.Latitude != 0 {
		t.Errorf("cached full info must be re-redacted: %+v", info)
	}
	if info.IP != "8.8.8.8" || prov.calls != 0 {
		t.Errorf("ip=%q provider calls=%d", info.IP, prov.calls)
	}
	// The stored payload itself is not rewritten by a read.
	if cache.entries["self"].payload != payload {
		t.Error("cache payload was modified by a read")
	}
}

func TestServiceProviderErrorAndNoCache(t *testing.T) {
	boom := errors.New("boom")
	prov := &fakeProvider{err: boom}
	svc := NewService(prov)
	if _, _, err := svc.Lookup(context.Background(), ""); !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}

	// No reader/writer: a live lookup still works and reports no expiry.
	prov.err = nil
	prov.info = fullInfo()
	info, cached, exp, err := svc.LookupWithExpiry(context.Background(), "")
	if err != nil || cached || exp != nil || info.IP != "8.8.8.8" || info.City != "" {
		t.Errorf("cacheless (redacted by default): info=%+v cached=%v exp=%v err=%v", info, cached, exp, err)
	}
}

func TestServiceWriterFailureStillReturnsInfo(t *testing.T) {
	cache := newFakeCache()
	cache.putErr = errors.New("disk full")
	prov := &fakeProvider{info: fullInfo()}
	svc := NewService(prov, WithReader(cache), WithWriter(cache))
	info, cached, exp, err := svc.LookupWithExpiry(context.Background(), "")
	if err != nil || cached || exp != nil || info.IP != "8.8.8.8" {
		t.Errorf("writer failure: info=%+v cached=%v exp=%v err=%v", info, cached, exp, err)
	}
}

func TestKeyFor(t *testing.T) {
	if KeyFor("") != "self" || KeyFor("1.2.3.4") != "1.2.3.4" {
		t.Errorf("KeyFor(\"\")=%q KeyFor(ip)=%q", KeyFor(""), KeyFor("1.2.3.4"))
	}
}
