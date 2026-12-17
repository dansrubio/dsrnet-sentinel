// modules/platform/capabilities_test.go
// Tests for Capabilities.
// Run by developers and CI; depends on modules/platform.

package platform

import "testing"

func TestBestICMPMethod(t *testing.T) {
	tests := []struct {
		caps Capabilities
		want string
	}{
		{Capabilities{ICMPRaw: true, ICMPUDP: true, ICMPTCP: true}, "icmp-raw"},
		{Capabilities{ICMPUDP: true, ICMPTCP: true}, "icmp-udp"},
		{Capabilities{ICMPTCP: true}, "tcp"},
		{Capabilities{}, ""},
	}
	for _, tt := range tests {
		if got := tt.caps.BestICMPMethod(); got != tt.want {
			t.Errorf("BestICMPMethod(%+v) = %q, want %q", tt.caps, got, tt.want)
		}
	}
}

func TestSummary(t *testing.T) {
	tests := []struct {
		caps Capabilities
		want string
	}{
		{Capabilities{}, "platform=none ping=none features=none"},
		{Capabilities{Platform: "linux", ICMPTCP: true, DNS: true, HTTP: true}, "platform=linux ping=tcp features=dns,http"},
	}
	for _, tt := range tests {
		if got := tt.caps.Summary(); got != tt.want {
			t.Errorf("Summary = %q, want %q", got, tt.want)
		}
	}
}
