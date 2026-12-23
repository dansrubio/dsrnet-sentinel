// modules/platform/process_network_linux_test.go
// Tests for the ss output parser of per-process TCP byte counters.
// Run by make test on Linux; depends on the standard library only.

//go:build linux

package platform

import "testing"

func TestParseSSProcessBytes(t *testing.T) {
	out := `State  Recv-Q Send-Q Local Address:Port Peer Address:Port Process
ESTAB 0 0 10.0.0.2:443 10.0.0.9:51000 users:(("browser",pid=120,fd=41))
	 cubic wscale:7,7 bytes_sent:1500 bytes_received:900 segs_out:12
ESTAB 0 0 10.0.0.2:8080 10.0.0.9:51001 users:(("tool",pid=220,fd=9),("helper",pid=120,fd=10))
	 cubic bytes_sent:200 bytes_received:50
ESTAB 0 0 10.0.0.2:22 10.0.0.9:51002 users:(("sshd",pid=330,fd=3))
	 cubic bytes_sent:42 bytes_received:8
LISTEN 0 128 0.0.0.0:80 0.0.0.0:*
`
	got := parseSSProcessBytes(out)
	if got[120] != 2400 {
		t.Errorf("PID 120 bytes = %d, want 2400", got[120])
	}
	if got[220] != 250 {
		t.Errorf("PID 220 bytes = %d, want 250", got[220])
	}
	if got[330] != 50 {
		t.Errorf("PID 330 bytes = %d, want 50", got[330])
	}
	if len(got) != 3 {
		t.Errorf("got %d entries, want 3: %v", len(got), got)
	}
	if none := parseSSProcessBytes(""); len(none) != 0 {
		t.Errorf("empty output = %v, want empty", none)
	}
}
