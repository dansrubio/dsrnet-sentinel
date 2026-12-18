// modules/platform/dns_test.go
// Tests for SystemDNS using localhost and an address that never answers.
// Run by developers and CI; depends on modules/platform and modules/domain.

package platform

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestSystemDNSOptions(t *testing.T) {
	if got := NewSystemDNS().timeout; got != 3*time.Second {
		t.Errorf("default timeout = %v, want 3s", got)
	}
	if got := NewSystemDNS(WithDNSTimeout(time.Second)).timeout; got != time.Second {
		t.Errorf("timeout = %v, want 1s", got)
	}
}

func TestLookupLocalhost(t *testing.T) {
	res, err := NewSystemDNS().Lookup(context.Background(), "localhost", "")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || len(res.Answers) == 0 {
		t.Skipf("the environment cannot resolve localhost: %+v", res)
	}
	if res.Host != "localhost" || res.Resolver != "" || res.Err != "" || res.Duration <= 0 {
		t.Errorf("result = %+v", res)
	}
}

// blackhole returns the address of a local UDP socket that never answers. It
// does not depend on the network, which may intercept DNS traffic.
func blackhole(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot open a local UDP socket: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn.LocalAddr().String()
}

func TestLookupUnreachableResolver(t *testing.T) {
	addr := blackhole(t)
	r := NewSystemDNS(WithDNSTimeout(300 * time.Millisecond))
	res, err := r.Lookup(context.Background(), "example.com", addr)
	if err != nil {
		t.Fatalf("a failed lookup must not be a Go error: %v", err)
	}
	if res.OK || res.Err == "" {
		t.Errorf("result = %+v, want OK=false and Err set", res)
	}
	if res.Resolver != addr || res.Host != "example.com" {
		t.Errorf("result = %+v", res)
	}
}

func TestLookupCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, resolver := range []string{"", "192.0.2.1:53"} {
		res, err := NewSystemDNS().Lookup(ctx, "example.com", resolver)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("resolver %q: err = %v, want context.Canceled", resolver, err)
		}
		if res.OK || res.Err == "" {
			t.Errorf("resolver %q: result = %+v", resolver, res)
		}
	}
}

func TestLookupCanceledWhileWaiting(t *testing.T) {
	addr := blackhole(t)
	r := NewSystemDNS(WithDNSTimeout(5 * time.Second))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := r.Lookup(ctx, "example.com", addr)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("took %v, the cancel should return quickly", elapsed)
	}
}
// blackhole returns the address of a local UDP socket that never answers. It
// does not depend on the network, which may intercept DNS traffic.
func blackhole(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot open a local UDP socket: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn.LocalAddr().String()
}