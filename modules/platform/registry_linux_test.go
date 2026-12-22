// modules/platform/registry_linux_test.go
// Tests that Detect on Linux wires the real probe implementations.
// Run by developers and CI on Linux; depends on modules/platform.

//go:build linux

package platform

import (
	"context"
	"testing"
)

func TestDetectWiresRealImplementations(t *testing.T) {
	p, err := Detect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.NetCounters.(*ProcNetDevReader); !ok {
		t.Errorf("NetCounters = %T, want *ProcNetDevReader", p.NetCounters)
	}
	pinger, ok := p.ICMP.(*ICMPPinger)
	if !ok {
		t.Fatalf("ICMP = %T, want *ICMPPinger", p.ICMP)
	}
	if pinger.privileged != p.Caps.ICMPRaw {
		t.Errorf("privileged = %v, want %v from the capabilities", pinger.privileged, p.Caps.ICMPRaw)
	}
	if _, ok := p.DNS.(*SystemDNS); !ok {
		t.Errorf("DNS = %T, want *SystemDNS", p.DNS)
	}
	if _, ok := p.HTTP.(*HTTPClientProber); !ok {
		t.Errorf("HTTP = %T, want *HTTPClientProber", p.HTTP)
	}
	// Phases 8 and 11 are wired; the Notifier is still a stub.
	if _, ok := p.ARP.(*LinuxARPScanner); !ok {
		t.Errorf("ARP = %T, want *LinuxARPScanner", p.ARP)
	}
	if _, ok := p.ServiceMgr.(*LinuxServiceMgr); !ok {
		t.Errorf("ServiceMgr = %T, want *LinuxServiceMgr", p.ServiceMgr)
	}
	if _, ok := p.Wifi.(*linuxWifiInspector); !ok {
		t.Errorf("Wifi = %T, want *linuxWifiInspector", p.Wifi)
	}
}
