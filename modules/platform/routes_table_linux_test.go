// modules/platform/routes_table_linux_test.go
// Tests for the IPv4/IPv6 routing table parsers and the /proc tree reader.
// Run by make test on Linux; depends on modules/domain, modules/platform and the standard library.

//go:build linux

package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestParseRouteTableV4Fixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "proc_net_route"))
	if err != nil {
		t.Fatal(err)
	}
	got := parseRouteTableV4(string(data))
	sortRouteTable(got)
	want := []domain.Route{
		{Family: "IPv4", Destination: "0.0.0.0/0", Gateway: "10.0.0.2", Interface: "tun0", Metric: 10},
		{Family: "IPv4", Destination: "0.0.0.0/0", Interface: "wg0", Metric: 50},
		{Family: "IPv4", Destination: "0.0.0.0/0", Gateway: "192.168.1.1", Interface: "enp1s0", Metric: 100},
		{Family: "IPv4", Destination: "0.0.0.0/0", Gateway: "192.168.2.1", Interface: "wlan0", Metric: 600},
		{Family: "IPv4", Destination: "192.168.1.0/24", Interface: "enp1s0", Metric: 100},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseRouteTableV6Fixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "proc_net_ipv6_route"))
	if err != nil {
		t.Fatal(err)
	}
	got := parseRouteTableV6(string(data))
	sortRouteTable(got)
	want := []domain.Route{
		{Family: "IPv6", Destination: "::/0", Gateway: "fe80::1", Interface: "enp1s0", Metric: 0x400},
		{Family: "IPv6", Destination: "::/0", Gateway: "fe80::2", Interface: "wlan0", Metric: 0x400},
		{Family: "IPv6", Destination: "::/0", Interface: "lo", Metric: 0xffffffff, Reject: true},
		{Family: "IPv6", Destination: "2001:db8::/64", Interface: "enp1s0", Metric: 0x400, Reject: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseRouteTablesSkipMalformed(t *testing.T) {
	v4 := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n" +
		"eth0\t00000000\tzzzz\t0003\t0\t0\t100\t00000000\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\n" +
		"eth0\tzzzz\t00000000\t0001\t0\t0\t100\t00000000\n" +
		"eth0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FF00FF\n" +
		"eth0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\n"
	got := parseRouteTableV4(v4)
	want := []domain.Route{
		{Family: "IPv4", Destination: "0.0.0.0/0", Gateway: "192.168.1.1", Interface: "eth0", Metric: 100},
		{Family: "IPv4", Destination: "192.168.1.0/24", Interface: "eth0", Metric: 100},
	}
	if !slices.Equal(got, want) {
		t.Errorf("v4 = %+v, want %+v", got, want)
	}
	v6 := "short line\n" +
		"zz000000000000000000000000000000 00 00000000000000000000000000000000 00 " +
		"00000000000000000000000000000000 00000000 00000001 00000000 00000003 eth0\n" +
		"00000000000000000000000000000000 81 00000000000000000000000000000000 00 " +
		"00000000000000000000000000000000 00000000 00000001 00000000 00000003 eth0\n"
	if got := parseRouteTableV6(v6); len(got) != 0 {
		t.Errorf("v6 = %+v, want none", got)
	}
}

func TestListRoutesFakeProc(t *testing.T) {
	root := t.TempDir()
	netDir := filepath.Join(root, "net")
	if err := os.MkdirAll(netDir, 0o755); err != nil {
		t.Fatal(err)
	}
	v4 := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\n" +
		"eth0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\n"
	if err := os.WriteFile(filepath.Join(netDir, "route"), []byte(v4), 0o600); err != nil {
		t.Fatal(err)
	}
	// IPv6 table missing: the IPv4 routes are still returned.
	got, err := listRoutes(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Destination != "0.0.0.0/0" || got[1].Destination != "192.168.1.0/24" {
		t.Errorf("got %+v, want two IPv4 routes", got)
	}
	// Duplicate IPv6 entries are collapsed.
	v6 := "00000000000000000000000000000000 00 00000000000000000000000000000000 00 " +
		"00000000000000000000000000000000 ffffffff 00000001 00000000 00200200 lo\n"
	if err := os.WriteFile(filepath.Join(netDir, "ipv6_route"), []byte(v6+v6), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = listRoutes(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].Family != "IPv6" || got[2].Destination != "::/0" || !got[2].Reject {
		t.Errorf("got %+v, want two IPv4 routes and one deduplicated IPv6 route", got)
	}
}

func TestListRoutesMissingProc(t *testing.T) {
	if _, err := listRoutes(context.Background(), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected an error when neither table can be read")
	}
}

func TestListRoutesCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ListRoutes(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
