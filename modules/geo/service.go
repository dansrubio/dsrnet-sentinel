// modules/geo/service.go
// Cache-aware lookup service shared by the daemon and the CLI.
// Dependencies: standard library and modules/store (interfaces only).

package geo

import (
	"context"
	"fmt"
	"time"
)

// defaultCacheTTL is how long a cached answer stays fresh.
const defaultCacheTTL = 12 * time.Hour

// selfKey is the cache key for a lookup of the caller's own public IP.
const selfKey = "self"

// Reader is the cache read side (satisfied by the store Reader).
type Reader interface {
	GeoCacheGet(ctx context.Context, key string, now time.Time) (string, time.Time, bool, error)
}

// Writer is the cache write side (satisfied by the store Writer).
type Writer interface {
	GeoCachePut(ctx context.Context, key, payload string, expiresAt time.Time) error
}

// Service resolves IPs through the cache first and the provider second.
// Redaction is applied before caching, so precise-location fields never
// reach the store unless the user opted in. Not safe for concurrent use
// is not required: Service holds no mutable state after construction.
type Service struct {
	provider Provider
	reader   Reader
	writer   Writer
	allowGeo bool
	ttl      time.Duration
	now      func() time.Time
}

// Option configures a Service.
type Option func(*Service)

// WithReader sets the cache reader; nil keeps the service cache-less.
func WithReader(r Reader) Option {
	return func(s *Service) {
		if r != nil {
			s.reader = r
		}
	}
}

// WithWriter sets the cache writer; nil means lookups never write.
func WithWriter(w Writer) Option {
	return func(s *Service) {
		if w != nil {
			s.writer = w
		}
	}
}

// WithAllowGeo controls whether precise-location fields survive redaction.
func WithAllowGeo(allow bool) Option {
	return func(s *Service) { s.allowGeo = allow }
}

// WithCacheTTL sets how long fresh answers are cached; <= 0 means 12h.
func WithCacheTTL(ttl time.Duration) Option {
	return func(s *Service) {
		if ttl > 0 {
			s.ttl = ttl
		}
	}
}

// WithClock overrides the current-time function (tests).
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// NewService builds a Service around provider (may be nil only when every
// lookup hits the cache).
func NewService(provider Provider, opts ...Option) *Service {
	s := &Service{
		provider: provider,
		ttl:      defaultCacheTTL,
		now:      func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// KeyFor returns the cache key for ip: "self" for the caller's own IP.
func KeyFor(ip string) string {
	if ip == "" {
		return selfKey
	}
	return ip
}

// Lookup resolves ip ("" means self), consulting the cache first. The
// boolean reports whether the answer came from the cache.
func (s *Service) Lookup(ctx context.Context, ip string) (GeoInfo, bool, error) {
	info, cached, _, err := s.lookup(ctx, ip)
	return info, cached, err
}

// LookupWithExpiry is Lookup plus the cache expiry, when known: on a cache
// hit, or after a successful cache write. Otherwise the pointer is nil.
func (s *Service) LookupWithExpiry(ctx context.Context, ip string) (GeoInfo, bool, *time.Time, error) {
	return s.lookup(ctx, ip)
}

func (s *Service) lookup(ctx context.Context, ip string) (GeoInfo, bool, *time.Time, error) {
	key := KeyFor(ip)
	if s.reader != nil {
		payload, expiresAt, ok, err := s.reader.GeoCacheGet(ctx, key, s.now())
		if err != nil {
			return GeoInfo{}, false, nil, fmt.Errorf("geo: read cache: %w", err)
		}
		if ok {
			if info, decErr := UnmarshalGeoInfo([]byte(payload)); decErr == nil {
				exp := expiresAt
				return info.Redact(s.allowGeo), true, &exp, nil
			}
			// Corrupt entry: fall through and ask the provider again.
		}
	}
	if s.provider == nil {
		return GeoInfo{}, false, nil, fmt.Errorf("geo: no provider configured")
	}
	info, err := s.provider.Lookup(ctx, ip)
	if err != nil {
		return GeoInfo{}, false, nil, err
	}
	if err := info.Validate(); err != nil {
		return GeoInfo{}, false, nil, err
	}
	redacted := info.Redact(s.allowGeo)
	if s.writer == nil {
		return redacted, false, nil, nil
	}
	payload, err := redacted.JSON()
	if err != nil {
		return GeoInfo{}, false, nil, err
	}
	expiresAt := s.now().Add(s.ttl)
	if err := s.writer.GeoCachePut(ctx, key, payload, expiresAt); err != nil {
		// The cache is best-effort: the lookup itself succeeded.
		return redacted, false, nil, nil
	}
	exp := expiresAt
	return redacted, false, &exp, nil
}
