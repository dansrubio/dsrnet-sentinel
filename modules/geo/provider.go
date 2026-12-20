// modules/geo/provider.go
// Provider abstracts an IP geolocation service.
// Dependencies: standard library only.

package geo

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// ErrRateLimited is returned (wrapped) when the provider throttles the
// request with HTTP 429.
var ErrRateLimited = errors.New("geo: rate limited")

// Provider resolves one IP address; an empty ip means "this machine".
type Provider interface {
	Lookup(ctx context.Context, ip string) (GeoInfo, error)
}

// Options configures an HTTP provider. The zero value is usable.
type Options struct {
	HTTPClient *http.Client  // nil means http.DefaultClient
	BaseURL    string        // "" means the provider default
	UserAgent  string        // "" means a dsrnet-sentinel default
	Timeout    time.Duration // per-request deadline; 0 means none
}

func (o Options) client() *http.Client {
	if o.HTTPClient != nil {
		return o.HTTPClient
	}
	return http.DefaultClient
}
