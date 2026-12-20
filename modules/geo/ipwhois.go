// modules/geo/ipwhois.go
// Provider implementation backed by the ipwho.is HTTP API.
// Dependencies: standard library only.

package geo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL    = "https://ipwho.is"
	defaultUserAgent  = "dsrnet-sentinel/dev"
	maxResponseBytes  = 64 << 10
	defaultRetryAfter = 60
)

// IPWhoisProvider queries https://ipwho.is (or ipwho.is/<ip>).
type IPWhoisProvider struct {
	client    *http.Client
	baseURL   string
	userAgent string
	timeout   time.Duration
}

var _ Provider = (*IPWhoisProvider)(nil)

// NewIPWhoisProvider builds a provider from opts; empty fields get defaults.
func NewIPWhoisProvider(opts Options) *IPWhoisProvider {
	base := strings.TrimRight(opts.BaseURL, "/")
	if base == "" {
		base = defaultBaseURL
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = defaultUserAgent
	}
	return &IPWhoisProvider{
		client:    opts.client(),
		baseURL:   base,
		userAgent: ua,
		timeout:   opts.Timeout,
	}
}

// Lookup fetches the geolocation of ip, or of the caller when ip is empty.
func (p *IPWhoisProvider) Lookup(ctx context.Context, ip string) (GeoInfo, error) {
	if p.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.timeout)
		defer cancel()
	}
	u := p.baseURL
	if ip != "" {
		u += "/" + url.PathEscape(ip)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return GeoInfo{}, fmt.Errorf("geo: build request: %w", err)
	}
	req.Header.Set("User-Agent", p.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return GeoInfo{}, fmt.Errorf("geo: ipwho.is request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests {
		secs := parseRetryAfter(resp.Header.Get("Retry-After"))
		return GeoInfo{}, fmt.Errorf("geo: rate limited, retry after %ds: %w", secs, ErrRateLimited)
	}
	if resp.StatusCode != http.StatusOK {
		return GeoInfo{}, fmt.Errorf("geo: ipwho.is: unexpected status %s", resp.Status)
	}
	var info GeoInfo
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes))
	if err := dec.Decode(&info); err != nil {
		return GeoInfo{}, fmt.Errorf("geo: decode response: %w", err)
	}
	if !info.Success {
		return info, fmt.Errorf("geo: ipwho.is: %s", info.Message)
	}
	return info, nil
}

// parseRetryAfter reads a Retry-After header (delta-seconds or HTTP date)
// and returns whole seconds, clamped to a sane positive default.
func parseRetryAfter(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return defaultRetryAfter
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs < 0 {
			return defaultRetryAfter
		}
		return secs
	}
	if t, err := http.ParseTime(v); err == nil {
		secs := int(time.Until(t).Seconds())
		if secs < 0 {
			return 0
		}
		return secs
	}
	return defaultRetryAfter
}
