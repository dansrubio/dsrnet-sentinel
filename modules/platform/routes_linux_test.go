// modules/platform/routes_linux_test.go
// Tests for the default gateway parsers against fixture files, never the real /proc.
// Run by developers and CI on Linux; depends on modules/platform and the standard library.

//go:build linux

package platform

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseProcNetRouteFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "proc_net_route"))
	if err != nil {
		t.Fatal(err)
	}
	got := parseProcNetRoute(string(data))
	// Ordered by metric; non-default routes and default routes without a
	// gateway are left out.
	want := []gatewayRoute{
		{iface: "tun0", gateway: "10.0.0.2", metric: 10},
		{iface: "enp1s0", gateway: "192.168.1.1", metric: 100},
		{iface: "wlan0", gateway: "192.168.2.1", metric: 600},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseProcNetIPv6RouteFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "proc_net_ipv6_route"))
	if err != nil {
		t.Fatal(err)
	}
	got := parseProcNetIPv6Route(string(data))
	want := []gatewayRoute{
		{iface: "wlan0", gateway: "fe80::2", metric: 0x400},
		{iface: "enp1s0", gateway: "fe80::1", metric: 0x400},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseRoutesSkipsMalformed(t *testing.T) {
	v4 := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n" +
		"eth0\t00000000\tzzzz\t0003\t0\t0\t100\t00000000\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\tbad\t00000000\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\n"
	if got := parseProcNetRoute(v4); len(got) != 1 || got[0].gateway != "192.168.1.1" {
		t.Errorf("v4 = %+v, want only 192.168.1.1", got)
	}
	v6 := "short line\n" +
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 " +
		"zz800000000000000000000000000001 00000400 00000001 00000000 00000003 eth0\n" +
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 " +
		"fe800000000000000000000000000001 zzzz 00000001 00000000 00000003 eth0\n"
	if got := parseProcNetIPv6Route(v6); len(got) != 0 {
		t.Errorf("v6 = %+v, want none", got)
	}
}

func TestParseHexAddresses(t *testing.T) {
	if got, ok := parseIPv4Hex("0101A8C0"); !ok || got != "192.168.1.1" {
		t.Errorf("parseIPv4Hex = %q, %v", got, ok)
	}
	if _, ok := parseIPv4Hex("00000000"); ok {
		t.Error("zero IPv4 address should be rejected")
	}
	if got, ok := parseIPv6Hex("fe800000000000000000000000000001"); !ok || got != "fe80::1" {
		t.Errorf("parseIPv6Hex = %q, %v", got, ok)
	}
}
