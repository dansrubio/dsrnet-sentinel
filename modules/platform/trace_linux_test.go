// modules/platform/trace_linux_test.go
// Fixture tests for the traceroute and tracepath output parsers.
// Run by developers and CI; depends on modules/platform and modules/domain.

//go:build linux

package platform

import (
	"context"
	"testing"
	"time"
)

func TestParseTraceroute(t *testing.T) {
	data := []byte(`traceroute to example.com (93.184.216.34), 30 hops max, 60 byte packets
 1  192.168.1.1  1.234 ms
 2  * * *
 3  93.184.216.34  18.500 ms
 4  93.184.216.35  20.000 ms
`)
	res := parseTraceroute(data, "example.com", 30)
	if len(res.Hops) != 3 {
		t.Fatalf("hops = %d, want 3", len(res.Hops))
	}
	if !res.Reached {
		t.Error("Reached = false, want true")
	}
	if res.Hops[0].Address != "192.168.1.1" || res.Hops[0].RTT != 1234*time.Microsecond {
		t.Errorf("hop 0 = %+v", res.Hops[0])
	}
	if !res.Hops[1].Timeout || res.Hops[1].Address != "" {
		t.Errorf("hop 1 = %+v, want timeout", res.Hops[1])
	}
	if res.Hops[2].Address != "93.184.216.34" || res.Hops[2].RTT != 18500*time.Microsecond {
		t.Errorf("hop 2 = %+v", res.Hops[2])
	}
}

func TestParseTracepath(t *testing.T) {
	data := []byte(` 1?: [LOCALHOST]                      pmtu 1500
 1:  192.168.1.1                                       1.200ms
 1:  192.168.1.1                                       1.400ms
 2:  10.0.0.1                                          12.345ms asymm  3
 3:  no reply
 4:  93.184.216.34                                     25.000ms reached
`)
	res := parseTracepath(data, "93.184.216.34", 30)
	if len(res.Hops) != 4 {
		t.Fatalf("hops = %d, want 4", len(res.Hops))
	}
	if !res.Reached {
		t.Error("Reached = false, want true")
	}
	if res.Hops[0].Address != "192.168.1.1" || res.Hops[0].RTT != 1200*time.Microsecond {
		t.Errorf("hop 0 = %+v", res.Hops[0])
	}
	if !res.Hops[2].Timeout {
		t.Errorf("hop 2 = %+v, want timeout", res.Hops[2])
	}
	if res.Hops[3].Address != "93.184.216.34" || res.Hops[3].RTT != 25*time.Millisecond {
		t.Errorf("hop 3 = %+v", res.Hops[3])
	}
}

func TestLinuxTracerRejectsEmptyHost(t *testing.T) {
	if _, err := NewTracer().Trace(context.Background(), "  ", 5); err == nil {
		t.Fatal("expected an error for an empty host")
	}
}
