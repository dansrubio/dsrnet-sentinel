// modules/platform/registry_test.go
// Tests for Detect, Provider.Validate and the stubs.
// Run by developers and CI; depends on modules/platform and modules/domain.

package platform

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestDetect(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("Detect only returns stubs on this system")
	}
	p, err := Detect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
	if p.Caps.Platform != runtime.GOOS {
		t.Errorf("Platform = %q, want %q", p.Caps.Platform, runtime.GOOS)
	}
}

func TestDetectCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Detect(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestValidate(t *testing.T) {
	full := stubProvider(ErrNotImplemented, staticPaths{}, Capabilities{})
	if err := full.Validate(); err != nil {
		t.Errorf("full provider: %v", err)
	}

	noCounters, noPaths := full, full
	noCounters.NetCounters = nil
	noPaths.Paths = nil
	for name, p := range map[string]Provider{"NetCounters": noCounters, "Paths": noPaths, "empty": {}} {
		if p.Validate() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestStubsReturnTheirError(t *testing.T) {
	ctx := context.Background()
	p := stubProvider(ErrNotSupported, staticPaths{}, Capabilities{})

	_, read := p.NetCounters.Read(ctx)
	_, ping := p.ICMP.Ping(ctx, "host", 1)
	_, lookup := p.DNS.Lookup(ctx, "host", "")
	_, probe := p.HTTP.Probe(ctx, "http://host")
	_, trace := p.Tracer.Trace(ctx, "host", 5)
	_, scan := p.ARP.Scan(ctx, "eth0")
	_, wifiIfaces := p.Wifi.Interfaces(ctx)
	_, wifiScan := p.Wifi.Scan(ctx, "wlan0")
	_, status := p.ServiceMgr.Status(ctx)
	errs := []error{
		read, ping, lookup, probe, trace, scan, wifiIfaces, wifiScan, status,
		p.Notifier.Send(ctx, domain.Event{}),
		p.ServiceMgr.Install(ctx, ServiceSpec{}),
		p.ServiceMgr.Uninstall(ctx),
	}
	for _, err := range errs {
		if !errors.Is(err, ErrNotSupported) {
			t.Errorf("err = %v, want ErrNotSupported", err)
		}
	}
}
