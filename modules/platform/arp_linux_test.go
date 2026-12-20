// modules/platform/arp_linux_test.go
// Tests for the Linux ARP scanner parsers, taken from captured fixtures only.
// Run by developers and CI on Linux; depends on modules/platform and modules/domain.

//go:build linux

package platform

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func readFixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestParseArpScan(t *testing.T) {
	devices, err := parseArpScan(readFixture(t, "arp_scan.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(devices), devices)
	}
	if devices[0].MAC != "aa:bb:cc:dd:ee:01" || devices[0].Vendor != "Router Vendor" {
		t.Errorf("devices[0] = %+v", devices[0])
	}
	if devices[1].MAC != "aa:bb:cc:dd:ee:02" {
		t.Errorf("devices[1].MAC = %q, want lowercase normalized", devices[1].MAC)
	}
}

func TestParseIPNeigh(t *testing.T) {
	devices, err := parseIPNeigh(readFixture(t, "ip_neigh.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("len = %d, want 2 (missing lladdr and FAILED skipped): %+v", len(devices), devices)
	}
	if devices[1].MAC != "aa:bb:cc:dd:ee:03" || devices[1].Iface != "eth0" {
		t.Errorf("devices[1] = %+v", devices[1])
	}
}

func TestParseProcNetArp(t *testing.T) {
	devices, err := parseProcNetArp(readFixture(t, "proc_net_arp.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("len = %d, want 2 (incomplete flag 0x0 skipped): %+v", len(devices), devices)
	}
	if devices[1].MAC != "aa:bb:cc:dd:ee:06" || devices[1].Iface != "wlan0" {
		t.Errorf("devices[1] = %+v", devices[1])
	}
}

func TestDedupDevicesLastWins(t *testing.T) {
	in := []domain.Device{
		{IP: "192.168.1.1", MAC: "aa:bb:cc:dd:ee:01"},
		{IP: "192.168.1.2", MAC: "aa:bb:cc:dd:ee:02"},
		{IP: "192.168.1.9", MAC: "AA:BB:CC:DD:EE:01"},
	}
	out := dedupDevices(append([]domain.Device(nil), in...))
	if len(out) != 2 {
		t.Fatalf("len = %d, want 2", len(out))
	}
	if out[0].IP != "192.168.1.9" {
		t.Errorf("out[0].IP = %q, want last entry wins at first position", out[0].IP)
	}
}

func TestScanAllReportsFirstError(t *testing.T) {
	boom := errors.New("boom")
	attempts := []arpAttempt{
		func(context.Context, string) ([]domain.Device, error) { return nil, boom },
		func(context.Context, string) ([]domain.Device, error) { return nil, errors.New("later") },
	}
	_, err := scanAll(context.Background(), attempts, "")
	if err == nil || !strings.HasPrefix(err.Error(), "arp scan:") {
		t.Fatalf("err = %v, want prefix arp scan:", err)
	}
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want wrapping first error boom", err)
	}
}

func TestNormalizeMAC(t *testing.T) {
	for in, want := range map[string]string{
		"AA:BB:CC:DD:EE:FF": "aa:bb:cc:dd:ee:ff",
		"aa-bb-cc-dd-ee-ff": "aa:bb:cc:dd:ee:ff",
	} {
		got, ok := normalizeMAC(in)
		if !ok || got != want {
			t.Errorf("normalizeMAC(%q) = %q,%v want %q,true", in, got, ok, want)
		}
	}
	if _, ok := normalizeMAC("not-a-mac"); ok {
		t.Error("normalizeMAC(not-a-mac) ok = true, want false")
	}
}
