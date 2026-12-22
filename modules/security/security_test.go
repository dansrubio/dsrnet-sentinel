// modules/security/security_test.go
// Tests for socket classification and the explicit security observations.
// Run by developers and CI; depends on modules/security, modules/domain and the standard library.

package security

import (
	"strconv"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestAnalyzeClassifiesAndCounts(t *testing.T) {
	conns := []domain.Connection{
		{Protocol: "tcp", LocalIP: "0.0.0.0", LocalPort: 22, State: "LISTEN", PID: 100, Process: "sshd"},
		{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 22, RemoteIP: "192.168.1.50",
			RemotePort: 51000, State: "ESTABLISHED", PID: 100, Process: "sshd"},
		{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 51000, RemoteIP: "93.184.216.34",
			RemotePort: 443, State: "ESTABLISHED", PID: 200, Process: "curl"},
		{Protocol: "tcp", LocalIP: "127.0.0.1", LocalPort: 40000, RemoteIP: "127.0.0.1",
			RemotePort: 8080, State: "ESTABLISHED", PID: 200, Process: "curl"},
		{Protocol: "udp", LocalIP: "0.0.0.0", LocalPort: 5353, State: "UNCONN", PID: 300, Process: "avahi"},
	}
	rep := Analyze(conns)
	if rep.Total != 5 {
		t.Fatalf("Total = %d, want 5", rep.Total)
	}
	if rep.Listening != 2 || rep.Inbound != 1 || rep.Outbound != 1 || rep.Local != 1 {
		t.Fatalf("counts = %+v", rep)
	}
	wantDirs := []Direction{
		DirectionListen, DirectionInbound, DirectionOutbound, DirectionLocal, DirectionListen,
	}
	for i, want := range wantDirs {
		if got := rep.Connections[i].Direction; got != want {
			t.Errorf("direction[%d] = %q, want %q", i, got, want)
		}
	}
	if len(rep.Findings) != 1 || rep.Findings[0].Code != "wildcard_listener" {
		t.Fatalf("findings = %+v, want only wildcard_listener", rep.Findings)
	}
	if rep.Findings[0].Count != 1 || len(rep.Findings[0].Endpoints) != 1 ||
		rep.Findings[0].Endpoints[0] != "tcp 0.0.0.0:22" {
		t.Errorf("wildcard finding = %+v", rep.Findings[0])
	}
}

func TestAnalyzeInboundPublicAndSensitivePorts(t *testing.T) {
	conns := []domain.Connection{
		{Protocol: "tcp", LocalIP: "0.0.0.0", LocalPort: 443, State: "LISTEN", PID: 1, Process: "web"},
		{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 443, RemoteIP: "203.0.113.9",
			RemotePort: 52000, State: "ESTABLISHED", PID: 1, Process: "web"},
		{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 50000, RemoteIP: "198.51.100.7",
			RemotePort: 23, State: "ESTABLISHED", PID: 2, Process: "telnet"},
		{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 50001, RemoteIP: "198.51.100.8",
			RemotePort: 3389, State: "ESTABLISHED", PID: 2, Process: "telnet"},
		{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 50002, RemoteIP: "198.51.100.9",
			RemotePort: 443, State: "ESTABLISHED", PID: 2, Process: "telnet"},
	}
	rep := Analyze(conns)
	codes := map[string]Finding{}
	for _, f := range rep.Findings {
		codes[f.Code] = f
	}
	inbound, ok := codes["inbound_public"]
	if !ok || inbound.Count != 1 || len(inbound.Endpoints) != 1 ||
		inbound.Endpoints[0] != "tcp 203.0.113.9:52000" {
		t.Errorf("inbound_public = %+v, ok=%v", inbound, ok)
	}
	sensitive, ok := codes["sensitive_port"]
	if !ok || sensitive.Count != 2 || len(sensitive.Ports) != 2 ||
		sensitive.Ports[0] != 23 || sensitive.Ports[1] != 3389 {
		t.Errorf("sensitive_port = %+v, ok=%v", sensitive, ok)
	}
	if _, ok := codes["unknown_owner"]; ok {
		t.Errorf("unexpected unknown_owner finding: %+v", codes["unknown_owner"])
	}
}

func TestAnalyzeManyDestinationsAndUnknownOwner(t *testing.T) {
	var conns []domain.Connection
	for i := 0; i < manyDestinationsThreshold; i++ {
		conns = append(conns, domain.Connection{
			Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 50000 + i,
			RemoteIP: "198.51.100." + strconv.Itoa(i+1), RemotePort: 443,
			State: "ESTABLISHED", PID: 42, Process: "browser",
		})
	}
	conns = append(conns, domain.Connection{
		Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 22, RemoteIP: "192.168.1.20",
		RemotePort: 51000, State: "ESTABLISHED", PID: 0, Process: "",
	})
	rep := Analyze(conns)
	var many, unknown *Finding
	for i := range rep.Findings {
		switch rep.Findings[i].Code {
		case "many_destinations":
			many = &rep.Findings[i]
		case "unknown_owner":
			unknown = &rep.Findings[i]
		}
	}
	if many == nil || many.Process != "browser" || many.Destinations != manyDestinationsThreshold ||
		many.Count != manyDestinationsThreshold {
		t.Errorf("many_destinations = %+v", many)
	}
	if unknown == nil || unknown.Count != 1 || unknown.Severity != "info" {
		t.Errorf("unknown_owner = %+v", unknown)
	}
}

func TestAnalyzeCleanLocalOnly(t *testing.T) {
	rep := Analyze([]domain.Connection{
		{Protocol: "tcp", LocalIP: "127.0.0.1", LocalPort: 8080, State: "LISTEN", PID: 10, Process: "app"},
		{Protocol: "tcp", LocalIP: "127.0.0.1", LocalPort: 40000, RemoteIP: "127.0.0.1",
			RemotePort: 8080, State: "ESTABLISHED", PID: 11, Process: "app"},
	})
	if len(rep.Findings) != 0 {
		t.Errorf("findings = %+v, want none", rep.Findings)
	}
	if rep.Listening != 1 || rep.Local != 1 {
		t.Errorf("counts = %+v", rep)
	}
}

func TestIsPublicIP(t *testing.T) {
	cases := map[string]bool{
		"8.8.8.8":     true,
		"203.0.113.5": true,
		"192.168.1.1": false,
		"10.0.0.1":    false,
		"127.0.0.1":   false,
		"169.254.1.1": false,
		"100.64.0.1":  false,
		"::1":         false,
		"fe80::1":     false,
		"fd00::1":     false,
		"2001:db8::1": true,
		"0.0.0.0":     false,
		"not-an-ip":   false,
	}
	for ip, want := range cases {
		if got := isPublicIP(ip); got != want {
			t.Errorf("isPublicIP(%q) = %v, want %v", ip, got, want)
		}
	}
}
