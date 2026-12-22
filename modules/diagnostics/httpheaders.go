// modules/diagnostics/httpheaders.go
// HTTP header checker: status, protocol, headers, redirects and timing.
// Used by the GUI diagnostics page; depends on the standard library only.

package diagnostics

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultHTTPHeadersTimeout = 10 * time.Second
	maxHTTPRedirects          = 10
	maxHTTPBodyDrain          = 1 << 20
)

// HTTPHeaderResult holds the final response and redirect chain of a URL.
type HTTPHeaderResult struct {
	URL        string
	FinalURL   string
	Status     int
	StatusText string
	Proto      string
	Headers    http.Header
	Redirects  []string
	Duration   time.Duration
	TLS        bool
}

// HTTPHeaderChecker fetches a URL and reports its response headers.
type HTTPHeaderChecker struct {
	Client  *http.Client
	Timeout time.Duration
}

// NewHTTPHeaderChecker returns a checker with a 10s timeout.
func NewHTTPHeaderChecker() *HTTPHeaderChecker {
	return &HTTPHeaderChecker{Timeout: defaultHTTPHeadersTimeout}
}

// Check performs a GET request, following up to 10 redirects.
func (c *HTTPHeaderChecker) Check(ctx context.Context, rawURL string) (HTTPHeaderResult, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return HTTPHeaderResult{}, fmt.Errorf("http headers: empty URL")
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return HTTPHeaderResult{}, fmt.Errorf("http headers: invalid URL %q", rawURL)
	}
	timeout := defaultHTTPHeadersTimeout
	if c != nil && c.Timeout > 0 {
		timeout = c.Timeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := &http.Client{}
	if c != nil && c.Client != nil {
		cp := *c.Client
		client = &cp
	}
	if client.Timeout <= 0 {
		client.Timeout = timeout
	}
	var redirects []string
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxHTTPRedirects {
			return fmt.Errorf("stopped after %d redirects", maxHTTPRedirects)
		}
		redirects = append(redirects, req.URL.String())
		return nil
	}
	req, err := http.NewRequestWithContext(runCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return HTTPHeaderResult{}, fmt.Errorf("http headers: %w", err)
	}
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return HTTPHeaderResult{}, fmt.Errorf("http headers %s: %w", rawURL, ctxErr)
		}
		return HTTPHeaderResult{}, fmt.Errorf("http headers %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxHTTPBodyDrain))
	statusText := http.StatusText(resp.StatusCode)
	if statusText == "" {
		statusText = resp.Status
	}
	return HTTPHeaderResult{
		URL:        rawURL,
		FinalURL:   resp.Request.URL.String(),
		Status:     resp.StatusCode,
		StatusText: statusText,
		Proto:      resp.Proto,
		Headers:    resp.Header.Clone(),
		Redirects:  redirects,
		Duration:   elapsed,
		TLS:        resp.TLS != nil,
	}, nil
}
