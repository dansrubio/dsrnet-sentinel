// modules/platform/http.go
// HTTPClientProber, the HTTPProber that checks a URL with a GET request.
// Used by Detect; depends on modules/domain and the standard library.

package platform

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	defaultHTTPTimeout      = 5 * time.Second
	defaultHTTPMaxRedirects = 5
)

// HTTPClientProber implements HTTPProber with net/http.
type HTTPClientProber struct {
	timeout      time.Duration
	client       *http.Client
	verifyTLS    bool
	maxRedirects int
}

// HTTPOption configures an HTTPClientProber.
type HTTPOption func(*HTTPClientProber)

// WithHTTPTimeout sets the time limit of a whole probe. The default is 5s.
func WithHTTPTimeout(d time.Duration) HTTPOption {
	return func(p *HTTPClientProber) { p.timeout = d }
}

// WithHTTPTLSVerify sets whether the certificate of the server is verified.
// The default is true.
func WithHTTPTLSVerify(v bool) HTTPOption {
	return func(p *HTTPClientProber) { p.verifyTLS = v }
}

// WithHTTPMaxRedirects sets how many redirects are followed. The default is 5.
func WithHTTPMaxRedirects(n int) HTTPOption {
	return func(p *HTTPClientProber) { p.maxRedirects = n }
}

// NewHTTPClientProber returns a prober with a 5s timeout, certificate
// verification and at most 5 redirects unless opts change them.
func NewHTTPClientProber(opts ...HTTPOption) *HTTPClientProber {
	p := &HTTPClientProber{
		timeout:      defaultHTTPTimeout,
		verifyTLS:    true,
		maxRedirects: defaultHTTPMaxRedirects,
	}
	for _, opt := range opts {
		opt(p)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: !p.verifyTLS, //nolint:gosec // only when the caller turns verification off
	}
	p.client = &http.Client{Transport: transport, Timeout: p.timeout}
	return p
}

// Probe sends a GET request to url and follows redirects up to the limit.
//
// OK is true for statuses from 200 to 399. TLSValid is true when the answer
// came over TLS with a verified certificate, and for plain http:// URLs, where
// it does not apply; it is false when verification is turned off.
//
// If the redirect limit is reached while the answer is still a redirect, the
// result keeps that last status but has OK false and Err set.
//
// Transport failures, including timeouts, are reported in the result with a
// nil error. Only the cancellation of ctx is returned as an error.
func (p *HTTPClientProber) Probe(ctx context.Context, url string) (domain.HTTPResult, error) {
	result := domain.HTTPResult{URL: url}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		result.Err = err.Error()
		return result, nil
	}

	// CheckRedirect lives on a per-call copy so the limit hit is local to this probe.
	limited := false
	client := *p.client
	client.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
		if len(via) > p.maxRedirects {
			limited = true
			return http.ErrUseLastResponse
		}
		return nil
	}

	start := time.Now()
	resp, err := client.Do(req)
	result.Duration = time.Since(start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return result, ctxErr
		}
		result.Err = err.Error()
		return result, nil
	}
	defer resp.Body.Close()

	result.Status = resp.StatusCode
	result.TLSValid = resp.Request.URL.Scheme != "https" || (resp.TLS != nil && p.verifyTLS)
	result.OK = resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusBadRequest
	if limited {
		result.OK = false
		result.Err = fmt.Sprintf("stopped after %d redirects", p.maxRedirects)
	}
	return result, nil
}
