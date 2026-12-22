// modules/diagnostics/dns_test.go
// Fixture tests for the DNS lookup aggregator.
// Run by developers and CI; depends on modules/diagnostics and the standard library.

package diagnostics

import (
	"context"
	"errors"
	"net"
	"testing"
)

type fakeDNS struct {
	ips4   []net.IP
	ips6   []net.IP
	cname  string
	mx     []*net.MX
	ns     []*net.NS
	txt    []string
	ptr    []string
	err    error
	cancel bool
}

func (f *fakeDNS) lookupErr(ctx context.Context) error {
	if f.cancel {
		return context.Canceled
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return f.err
}

func (f *fakeDNS) LookupIP(ctx context.Context, network, _ string) ([]net.IP, error) {
	if err := f.lookupErr(ctx); err != nil {
		return nil, err
	}
	if network == "ip4" {
		return f.ips4, nil
	}
	return f.ips6, nil
}

func (f *fakeDNS) LookupCNAME(ctx context.Context, host string) (string, error) {
	if err := f.lookupErr(ctx); err != nil {
		return "", err
	}
	if f.cname == "" {
		return host, nil
	}
	return f.cname, nil
}

func (f *fakeDNS) LookupMX(ctx context.Context, _ string) ([]*net.MX, error) {
	return f.mx, f.lookupErr(ctx)
}

func (f *fakeDNS) LookupNS(ctx context.Context, _ string) ([]*net.NS, error) {
	return f.ns, f.lookupErr(ctx)
}

func (f *fakeDNS) LookupTXT(ctx context.Context, _ string) ([]string, error) {
	return f.txt, f.lookupErr(ctx)
}

func (f *fakeDNS) LookupAddr(ctx context.Context, _ string) ([]string, error) {
	return f.ptr, f.lookupErr(ctx)
}

func TestDNSLookupDomain(t *testing.T) {
	fake := &fakeDNS{
		ips4:  []net.IP{net.ParseIP("93.184.216.34")},
		ips6:  []net.IP{net.ParseIP("2606:2800:220:1:248:1893:25c8:1946")},
		cname: "example.com.",
		mx:    []*net.MX{{Host: "mail.example.com.", Pref: 10}},
		ns:    []*net.NS{{Host: "a.iana-servers.net."}},
		txt:   []string{"v=spf1 -all"},
	}
	res, err := NewDNSLookup(fake).Lookup(context.Background(), "example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Records) != 5 {
		t.Fatalf("records = %d (%+v), want 5", len(res.Records), res.Records)
	}
	got := make(map[string]string)
	for _, r := range res.Records {
		got[r.Type] = r.Value
	}
	if got["A"] != "93.184.216.34" || got["AAAA"] == "" || got["MX"] != "10 mail.example.com" ||
		got["NS"] != "a.iana-servers.net" || got["TXT"] != "v=spf1 -all" {
		t.Errorf("records = %+v", got)
	}
	if _, ok := got["CNAME"]; ok {
		t.Error("CNAME should be omitted when it equals the queried host")
	}
}

func TestDNSLookupPTR(t *testing.T) {
	fake := &fakeDNS{ptr: []string{"dns.google."}}
	res, err := NewDNSLookup(fake).Lookup(context.Background(), "8.8.8.8", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Records) != 1 || res.Records[0].Type != "PTR" || res.Records[0].Value != "dns.google" {
		t.Fatalf("records = %+v", res.Records)
	}
}

func TestDNSLookupErrorsAndCancel(t *testing.T) {
	if _, err := NewDNSLookup(&fakeDNS{err: errors.New("no such host")}).Lookup(
		context.Background(), "missing.invalid", ""); err == nil {
		t.Fatal("expected an error when every query fails")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewDNSLookup(&fakeDNS{}).Lookup(ctx, "example.com", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if _, err := NewDNSLookup(&fakeDNS{}).Lookup(context.Background(), "", ""); err == nil {
		t.Fatal("expected an error for an empty host")
	}
}
