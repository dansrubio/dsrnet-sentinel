// modules/platform/dns.go
// SystemDNS, the DNSResolver that looks names up with the standard library.
// Used by Detect; depends on modules/domain and the standard library.

package platform

import (
	"context"
	"net"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const defaultDNSTimeout = 3 * time.Second

// SystemDNS implements DNSResolver with net.Resolver.
type SystemDNS struct {
	timeout time.Duration
}

// DNSOption configures a SystemDNS.
type DNSOption func(*SystemDNS)

// WithDNSTimeout sets how long a lookup, and the connection to a custom
// resolver, may take. The default is 3s.
func WithDNSTimeout(d time.Duration) DNSOption {
	return func(r *SystemDNS) { r.timeout = d }
}

// NewSystemDNS returns a resolver with a 3s timeout unless opts change it.
func NewSystemDNS(opts ...DNSOption) *SystemDNS {
	r := &SystemDNS{timeout: defaultDNSTimeout}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Lookup resolves host. With an empty resolver it uses the system resolver;
// otherwise it asks resolver, an address such as "1.1.1.1" or "10.0.0.1:53"
// (port 53 is assumed when missing).
//
// A failed lookup, including a timeout, is reported in the result (OK false,
// Err set) with a nil error. Only the cancellation of ctx is returned as an error.
func (r *SystemDNS) Lookup(ctx context.Context, host, resolver string) (domain.DNSResult, error) {
	res := net.DefaultResolver
	if resolver != "" {
		res = r.customResolver(resolver)
	}

	lookupCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	start := time.Now()
	ips, err := res.LookupHost(lookupCtx, host)
	result := domain.DNSResult{
		Host:     host,
		Resolver: resolver,
		Answers:  ips,
		Duration: time.Since(start),
		OK:       err == nil,
	}
	if err == nil {
		return result, nil
	}
	result.Err = err.Error()
	// Look at the parent context: our own timeout is a failed lookup, not a cancel.
	// A parent deadline can fire on the socket slightly before the context timer
	// marks it done, so also check the wall clock against the deadline.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return result, ctxErr
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return result, context.DeadlineExceeded
	}
	return result, nil
}

// customResolver returns a pure Go resolver that sends every query to server.
func (r *SystemDNS) customResolver(server string) *net.Resolver {
	if _, _, err := net.SplitHostPort(server); err != nil {
		server = net.JoinHostPort(server, "53")
	}
	dialer := net.Dialer{Timeout: r.timeout}
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, server)
		},
	}
}
