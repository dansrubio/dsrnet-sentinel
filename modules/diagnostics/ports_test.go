// modules/diagnostics/ports_test.go
// Fixture tests for port parsing and the TCP connect scanner.
// Run by developers and CI; depends on modules/diagnostics and the standard library.

package diagnostics

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"
)

func TestParsePorts(t *testing.T) {
	got, err := ParsePorts("443, 22,80-82,22")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{22, 80, 81, 82, 443}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ports = %v, want %v", got, want)
	}
	for _, spec := range []string{"", "0", "65536", "80-70", "abc", "80,,443", "1-5000"} {
		if _, err := ParsePorts(spec); err == nil {
			t.Errorf("ParsePorts(%q) expected an error", spec)
		}
	}
}

func TestPortScanner(t *testing.T) {
	open := map[int]bool{22: true, 80: true}
	scanner := &PortScanner{
		Timeout:     time.Second,
		Concurrency: 2,
		Banner:      true,
		Dial: func(_ context.Context, _, address string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			p := map[string]int{"22": 22, "80": 80, "443": 443}[port]
			if !open[p] {
				return nil, errors.New("connection refused")
			}
			client, server := net.Pipe()
			go func() {
				if p == 22 {
					_, _ = server.Write([]byte("SSH-2.0-Test\r\n"))
				}
				_ = server.Close()
			}()
			return client, nil
		},
	}
	res, err := scanner.Scan(context.Background(), "192.0.2.10", "22,80,443")
	if err != nil {
		t.Fatal(err)
	}
	if res.Open != 2 || len(res.Ports) != 3 {
		t.Fatalf("result = %+v", res)
	}
	if !res.Ports[0].Open || res.Ports[0].Service != "ssh" || res.Ports[0].Banner != "SSH-2.0-Test" {
		t.Errorf("port 22 = %+v", res.Ports[0])
	}
	if !res.Ports[1].Open || res.Ports[1].Service != "http" {
		t.Errorf("port 80 = %+v", res.Ports[1])
	}
	if res.Ports[2].Open {
		t.Errorf("port 443 = %+v, want closed", res.Ports[2])
	}
}

func TestPortScannerCancel(t *testing.T) {
	called := false
	scanner := &PortScanner{Dial: func(context.Context, string, string) (net.Conn, error) {
		called = true
		return nil, errors.New("should not be called")
	}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := scanner.Scan(ctx, "192.0.2.10", "80"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if called {
		t.Error("dial should not be called after cancellation")
	}
}
