// modules/platform/neighbors_linux_test.go
// Tests for the netlink neighbour dump parser and the /proc/net/arp fallback.
// Run by make test on Linux; depends on modules/domain, modules/platform and the standard library.

//go:build linux

package platform

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func nlMessage(typ uint16, seq uint32, body []byte) []byte {
	length := 16 + len(body)
	out := make([]byte, (length+3)&^3)
	binary.LittleEndian.PutUint32(out[0:4], uint32(length))
	binary.LittleEndian.PutUint16(out[4:6], typ)
	binary.LittleEndian.PutUint32(out[8:12], seq)
	copy(out[16:], body)
	return out
}

func nlAttr(typ uint16, payload []byte) []byte {
	length := 4 + len(payload)
	out := make([]byte, (length+3)&^3)
	binary.LittleEndian.PutUint16(out[0:2], uint16(length))
	binary.LittleEndian.PutUint16(out[2:4], typ)
	copy(out[4:], payload)
	return out
}

func nlNeighbor(family byte, ifindex int, state uint16, attrs ...[]byte) []byte {
	body := make([]byte, 12)
	body[0] = family
	binary.LittleEndian.PutUint32(body[4:8], uint32(ifindex))
	binary.LittleEndian.PutUint16(body[8:10], state)
	for _, a := range attrs {
		body = append(body, a...)
	}
	return body
}

func TestParseNetlinkNeighbors(t *testing.T) {
	const seq = uint32(7)
	macA := []byte{0x34, 0xe8, 0x94, 0xf9, 0x53, 0x90}
	macB := []byte{0x34, 0xe8, 0x94, 0xf9, 0x53, 0x91}
	ipv6 := []byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	var data []byte
	data = append(data, nlMessage(rtmNewNeigh, seq, nlNeighbor(syscall.AF_INET, 2, nudReachable,
		nlAttr(ndaDst, []byte{192, 168, 1, 1}), nlAttr(ndaLLAddr, macA)))...)
	data = append(data, nlMessage(rtmNewNeigh, seq, nlNeighbor(syscall.AF_INET6, 3, nudStale,
		nlAttr(ndaDst, ipv6), nlAttr(ndaLLAddr, macB)))...)
	data = append(data, nlMessage(rtmNewNeigh, seq, nlNeighbor(syscall.AF_INET, 2, nudIncomplete,
		nlAttr(ndaDst, []byte{192, 168, 1, 50})))...)
	// NOARP-only multicast mappings are skipped.
	data = append(data, nlMessage(rtmNewNeigh, seq, nlNeighbor(syscall.AF_INET, 2, nudNoARP,
		nlAttr(ndaDst, []byte{224, 0, 0, 251}), nlAttr(ndaLLAddr, macA)))...)
	// Other sequence numbers are ignored.
	data = append(data, nlMessage(rtmNewNeigh, seq+1, nlNeighbor(syscall.AF_INET, 2, nudReachable,
		nlAttr(ndaDst, []byte{192, 168, 1, 99})))...)
	data = append(data, nlMessage(nlmsgDone, seq, nil)...)

	names := map[int]string{2: "enp1s0", 3: "wlan0"}
	got, done, err := parseNetlinkNeighbors(data, seq, func(i int) string { return names[i] })
	if err != nil {
		t.Fatal(err)
	}
	if !done {
		t.Error("done = false, want true")
	}
	want := []domain.Neighbor{
		{Family: "IPv4", IP: "192.168.1.1", MAC: "34:e8:94:f9:53:90", Interface: "enp1s0", State: "REACHABLE"},
		{Family: "IPv6", IP: "fe80::1", MAC: "34:e8:94:f9:53:91", Interface: "wlan0", State: "STALE"},
		{Family: "IPv4", IP: "192.168.1.50", Interface: "enp1s0", State: "INCOMPLETE"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseNetlinkNeighborsErrors(t *testing.T) {
	code := int32(-int(syscall.EPERM))
	body := make([]byte, 4)
	binary.LittleEndian.PutUint32(body, uint32(code))
	msg := nlMessage(nlmsgError, 1, body)
	if _, _, err := parseNetlinkNeighbors(msg, 1, nil); !errors.Is(err, syscall.EPERM) {
		t.Errorf("err = %v, want EPERM", err)
	}
	if _, _, err := parseNetlinkNeighbors([]byte{1, 2, 3}, 1, nil); err == nil {
		t.Error("short message should fail")
	}
	bad := make([]byte, 16)
	binary.LittleEndian.PutUint32(bad[0:4], 4)
	if _, _, err := parseNetlinkNeighbors(bad, 1, nil); err == nil {
		t.Error("invalid length should fail")
	}
}

func TestNeighborState(t *testing.T) {
	for state, want := range map[uint16]string{
		nudPermanent:            "PERMANENT",
		nudPermanent | nudNoARP: "PERMANENT",
		nudReachable:            "REACHABLE",
		nudDelay:                "DELAY",
		nudProbe:                "PROBE",
		nudStale:                "STALE",
		nudIncomplete:           "INCOMPLETE",
		nudFailed:               "FAILED",
		nudNoARP:                "NOARP",
		0:                       "NONE",
	} {
		if got := neighborState(state); got != want {
			t.Errorf("neighborState(%#x) = %q, want %q", state, got, want)
		}
	}
}

func TestParseProcNeighborsFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "proc_net_arp.txt"))
	if err != nil {
		t.Fatal(err)
	}
	got := parseProcNeighbors(string(data))
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(got), got)
	}
	if got[0].IP != "192.168.1.1" || got[0].State != "REACHABLE" || got[0].Interface != "eth0" {
		t.Errorf("got[0] = %+v", got[0])
	}
	if got[1].IP != "192.168.1.5" || got[1].State != "INCOMPLETE" || got[1].MAC != "aa:bb:cc:dd:ee:05" {
		t.Errorf("got[1] = %+v", got[1])
	}
	if got[2].MAC != "aa:bb:cc:dd:ee:06" || got[2].Interface != "wlan0" {
		t.Errorf("got[2] = %+v", got[2])
	}
}

func TestListNeighborsFallbackAndSort(t *testing.T) {
	fixture := filepath.Join("testdata", "proc_net_arp.txt")
	boom := errors.New("netlink down")
	got, err := listNeighbors(context.Background(),
		func(context.Context) ([]domain.Neighbor, error) { return nil, boom }, fixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].IP != "192.168.1.1" || got[2].IP != "192.168.1.6" {
		t.Errorf("fallback got %+v, want 3 sorted entries", got)
	}

	// A successful dump wins over /proc/net/arp and is sorted IPv4 first.
	dump := func(context.Context) ([]domain.Neighbor, error) {
		return []domain.Neighbor{
			{Family: "IPv6", IP: "fe80::2", Interface: "wlan0", State: "STALE"},
			{Family: "IPv4", IP: "192.168.1.10", Interface: "eth0", State: "REACHABLE"},
			{Family: "IPv4", IP: "192.168.1.2", Interface: "eth0", State: "REACHABLE"},
		}, nil
	}
	got, err = listNeighbors(context.Background(), dump, filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	wantIPs := []string{"192.168.1.2", "192.168.1.10", "fe80::2"}
	var gotIPs []string
	for _, n := range got {
		gotIPs = append(gotIPs, n.IP)
	}
	if !slices.Equal(gotIPs, wantIPs) {
		t.Errorf("IPs = %v, want %v", gotIPs, wantIPs)
	}
}

func TestListNeighborsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ListNeighbors(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
