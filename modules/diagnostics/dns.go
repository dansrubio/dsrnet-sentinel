// modules/diagnostics/dns.go
// Interactive DNS lookup of A, AAAA, CNAME, MX, NS, TXT and PTR records.
// Used by the GUI diagnostics page; depends on the standard library only.

package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// DNSClient is the subset of *net.Resolver used by DNSLookup.
type DNSClient interface {
	LookupIP(ctx context.Context, network, host string) ([]net.IP, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupMX(ctx context.Context, host string) ([]*net.MX, error)
	LookupNS(ctx context.Context, host string) ([]*net.NS, error)
	LookupTXT(ctx context.Context, host string) ([]string, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// DNSRecord is one answer of a lookup.
type DNSRecord struct {
	Type  string
	Value string
}

// DNSResult holds every record found for a host and how long it took.
type DNSResult struct {
	Host     string
	Server   string
	Records  []DNSRecord
	Duration time.Duration
}

// DNSLookup queries all common record types for a host.
type DNSLookup struct {
	client DNSClient
}

// NewDNSLookup builds a lookup using client.
func NewDNSLookup(client DNSClient) *DNSLookup { return &DNSLookup{client: client} }

// ResolverForServer returns the system resolver when server is empty, or a
// pure-Go resolver that sends its queries to server (port 53 is assumed).
func ResolverForServer(server string) *net.Resolver {
	server = strings.TrimSpace(server)
	if server == "" {
		return net.DefaultResolver
	}
	if _, _, err := net.SplitHostPort(server); err != nil {
		server = net.JoinHostPort(server, "53")
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, server)
		},
	}
}

// Lookup collects the records of host. When host is an IP address it performs
// a reverse PTR lookup; otherwise it queries A, AAAA, CNAME, MX, NS and TXT.
func (d *DNSLookup) Lookup(ctx context.Context, host, server string) (DNSResult, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return DNSResult{}, fmt.Errorf("dns: empty host")
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return DNSResult{}, fmt.Errorf("dns: invalid host %q", host)
	}
	if d == nil || d.client == nil {
		return DNSResult{}, fmt.Errorf("dns %s: no resolver", host)
	}
	start := time.Now()
	res := DNSResult{Host: host, Server: server}
	var errs []error
	seen := make(map[string]struct{})
	add := func(typ, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		key := typ + "\x00" + value
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		res.Records = append(res.Records, DNSRecord{Type: typ, Value: value})
	}
	checkCtx := func() error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("dns %s: %w", host, err)
		}
		return nil
	}
	noteErr := func(err error) {
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			errs = append(errs, err)
		}
	}

	if ip := net.ParseIP(host); ip != nil {
		names, err := d.client.LookupAddr(ctx, host)
		if err != nil {
			noteErr(err)
		}
		for _, name := range names {
			add("PTR", strings.TrimSuffix(name, "."))
		}
	} else {
		if err := checkCtx(); err != nil {
			return res, err
		}
		ips4, err := d.client.LookupIP(ctx, "ip4", host)
		if err != nil {
			noteErr(err)
		}
		for _, ip := range ips4 {
			add("A", ip.String())
		}
		if err := checkCtx(); err != nil {
			return res, err
		}
		ips6, err := d.client.LookupIP(ctx, "ip6", host)
		if err != nil {
			noteErr(err)
		}
		for _, ip := range ips6 {
			add("AAAA", ip.String())
		}
		if err := checkCtx(); err != nil {
			return res, err
		}
		cname, err := d.client.LookupCNAME(ctx, host)
		if err != nil {
			noteErr(err)
		} else if strings.TrimSuffix(cname, ".") != strings.TrimSuffix(host, ".") {
			add("CNAME", strings.TrimSuffix(cname, "."))
		}
		if err := checkCtx(); err != nil {
			return res, err
		}
		mxs, err := d.client.LookupMX(ctx, host)
		if err != nil {
			noteErr(err)
		}
		for _, mx := range mxs {
			add("MX", fmt.Sprintf("%d %s", mx.Pref, strings.TrimSuffix(mx.Host, ".")))
		}
		if err := checkCtx(); err != nil {
			return res, err
		}
		nss, err := d.client.LookupNS(ctx, host)
		if err != nil {
			noteErr(err)
		}
		for _, ns := range nss {
			add("NS", strings.TrimSuffix(ns.Host, "."))
		}
		if err := checkCtx(); err != nil {
			return res, err
		}
		txts, err := d.client.LookupTXT(ctx, host)
		if err != nil {
			noteErr(err)
		}
		for _, txt := range txts {
			add("TXT", txt)
		}
	}
	res.Duration = time.Since(start)
	if len(res.Records) == 0 && len(errs) > 0 {
		return res, fmt.Errorf("dns %s: %w", host, errors.Join(errs...))
	}
	return res, nil
}
