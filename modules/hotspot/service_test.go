// modules/hotspot/service_test.go
// Integration tests for the full hotspot Service refresh pipeline and DHCP reservations.
// Used by `go test ./modules/hotspot`; depends on fake_test.go and the public hotspot API.
package hotspot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestServiceInitializeApplyAndRefresh(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	clock := now
	clockFn := func() time.Time { return clock }

	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = readyCaps(now)
	osBackend.stations = []Station{{
		MAC: "aa:bb:cc:dd:ee:01", HasSignal: true, SignalDBM: -55, RxBytes: 1000, TxBytes: 200,
		ConnectedMS: 5000, InactiveMS: 100, IP: "192.168.50.20",
	}}
	counters := &fakeCounters{counters: map[string]domain.Counters{
		"wlan0": {RxBytes: 1000, TxBytes: 200},
	}}
	svc := NewService(repo, osBackend, counters, clockFn)
	if err := svc.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if saved, ok, _ := repo.LoadConfig(ctx); !ok || saved.SSID != "HostPOS" {
		t.Fatalf("initialized config = %+v, ok=%v", saved, ok)
	}
	caps, ok := svc.Caps.Get()
	if !ok || caps.Feature(FeatDHCP).State != StateAvailable || caps.Feature(FeatHostapd).State != StateAvailable {
		t.Fatalf("detected capabilities = %+v", caps)
	}

	cfg, err := svc.CurrentConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := svc.Hotspot.Apply(ctx, cfg); err != nil || !res.OK() {
		t.Fatalf("Apply: %v %v", res.Errors, err)
	}
	snap := svc.Refresh(ctx)
	if snap.Err != "" || !snap.Status.Running {
		t.Fatalf("snapshot status=%+v err=%q", snap.Status, snap.Err)
	}
	if len(snap.Devices) != 1 || snap.Devices[0].MAC != "aa:bb:cc:dd:ee:01" || !snap.Devices[0].Connected ||
		snap.Devices[0].SignalDBM != -55 || !snap.Devices[0].Authorized {
		t.Fatalf("devices = %+v", snap.Devices)
	}
	if len(repo.traffic) != 1 || repo.traffic[0].Connected != 1 || !repo.traffic[0].Running {
		t.Fatalf("traffic samples = %+v", repo.traffic)
	}
	// Second refresh after counters advance records a real rate and device delta.
	clock = now.Add(2 * time.Second)
	osBackend.stations[0].RxBytes = 3000
	osBackend.stations[0].TxBytes = 600
	counters.counters["wlan0"] = domain.Counters{RxBytes: 5000, TxBytes: 1000}
	snap = svc.Refresh(ctx)
	if len(snap.Devices) != 1 || snap.Devices[0].DownloadBytes != 3000 {
		t.Fatalf("second snapshot devices = %+v", snap.Devices)
	}
	if snap.Devices[0].DownloadBPS != 1000 || snap.Devices[0].UploadBPS != 200 {
		t.Fatalf("device rates = %v/%v, want 1000/200", snap.Devices[0].DownloadBPS, snap.Devices[0].UploadBPS)
	}
	if len(repo.traffic) != 2 || repo.traffic[1].DownloadBPS != 2000 {
		t.Fatalf("hotspot traffic rate = %+v", repo.traffic)
	}
	usage := repo.usage["aa:bb:cc:dd:ee:01"]
	if usage.TotalDown != 2000 || usage.TotalUp != 400 {
		t.Fatalf("device usage delta after two refreshes = %+v", usage)
	}
}

func TestDHCPReservationValidationAndConflicts(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = readyCaps(now)
	caps := NewHardwareCapabilityManager(osBackend, func() time.Time { return now })
	logger := NewEventLogger(repo, func() time.Time { return now })
	cfg := DefaultConfig(osBackend.caps.Adapters)
	if _, err := caps.Detect(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	dhcp := NewDHCPManager(repo, osBackend, caps, logger)

	if f := dhcp.Feature(); f.State != StateAvailable {
		t.Fatalf("DHCP feature = %+v", f)
	}
	res := Reservation{MAC: "AA:BB:CC:DD:EE:01", IP: "192.168.50.20", Name: "Portátil"}
	vr, err := dhcp.SaveReservation(ctx, cfg, res)
	if err != nil || !vr.OK() {
		t.Fatalf("save reservation: %v %v", vr.Errors, err)
	}
	list, _ := dhcp.Reservations(ctx)
	if len(list) != 1 || list[0].MAC != "aa:bb:cc:dd:ee:01" || list[0].IP != "192.168.50.20" {
		t.Fatalf("reservations = %+v", list)
	}

	// Same IP with another MAC is rejected.
	if _, err := dhcp.SaveReservation(ctx, cfg, Reservation{MAC: "aa:bb:cc:dd:ee:02", IP: "192.168.50.20"}); err == nil {
		t.Fatal("reservation IP conflict must fail")
	}
	// Reservation must belong to the hotspot subnet and must not collide with the gateway.
	if _, err := dhcp.SaveReservation(ctx, cfg, Reservation{MAC: "aa:bb:cc:dd:ee:02", IP: "192.168.51.20"}); err == nil {
		t.Fatal("reservation outside the hotspot subnet must fail")
	}
	if _, err := dhcp.SaveReservation(ctx, cfg, Reservation{MAC: "aa:bb:cc:dd:ee:02", IP: "192.168.50.1"}); err == nil {
		t.Fatal("reservation equal to gateway must fail")
	}
	if _, err := dhcp.SaveReservation(ctx, cfg, Reservation{MAC: "bad-mac", IP: "192.168.50.22"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid MAC error = %v", err)
	}

	// Updating the same reservation (same MAC) is allowed.
	cfg2 := cfg
	vr, err = dhcp.SaveReservation(ctx, cfg2, Reservation{MAC: res.MAC, IP: "192.168.50.21", Name: "Portátil 2"})
	if err != nil || !vr.OK() {
		t.Fatalf("update reservation: %v %v", vr.Errors, err)
	}
	if err := dhcp.DeleteReservation(ctx, res.MAC); err != nil {
		t.Fatalf("delete reservation: %v", err)
	}
	if list, _ = dhcp.Reservations(ctx); len(list) != 0 {
		t.Fatalf("reservations after delete = %+v", list)
	}
	if err := dhcp.DeleteReservation(ctx, res.MAC); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting missing reservation error = %v", err)
	}

	// Invalid DHCP configuration is rejected before saving.
	badDHCP := cfg.DHCP
	badDHCP.Gateway = "not-an-ip"
	cfgCopy := cfg
	if res, err := dhcp.Save(ctx, &cfgCopy, badDHCP); err == nil || res.OK() {
		t.Fatal("invalid DHCP config must fail")
	}
	if _, ok, _ := repo.LoadConfig(ctx); ok {
		if saved, _, _ := repo.LoadConfig(ctx); saved.DHCP.Gateway == "not-an-ip" {
			t.Fatal("invalid DHCP config must not be persisted")
		}
	}

	// Apply writes the dnsmasq configuration through the backend and logs an event.
	cfgCopy = cfg
	if res, err := dhcp.Save(ctx, &cfgCopy, cfg.DHCP); err != nil || !res.OK() {
		t.Fatalf("save DHCP: %v %v", res.Errors, err)
	}
	if err := dhcp.Apply(ctx, cfgCopy); err != nil {
		t.Fatalf("apply DHCP: %v", err)
	}
	if len(osBackend.dhcpApplied) != 1 {
		t.Fatalf("ApplyDHCP calls = %d, want 1", len(osBackend.dhcpApplied))
	}
}

func TestBandwidthSaveAndApply(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = readyCaps(now)
	caps := NewHardwareCapabilityManager(osBackend, func() time.Time { return now })
	logger := NewEventLogger(repo, func() time.Time { return now })
	cfg := DefaultConfig(osBackend.caps.Adapters)
	if _, err := caps.Detect(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	bw := NewBandwidthManager(repo, osBackend, caps, logger, func() time.Time { return now })
	if f := bw.Feature(); f.State != StateAvailable {
		t.Fatalf("bandwidth feature = %+v", f)
	}
	next := cfg.Bandwidth
	next.Enabled = true
	next.GlobalDownKbps = 5000
	next.GlobalUpKbps = 1000
	if res, err := bw.Save(ctx, &cfg, next); err != nil || !res.OK() {
		t.Fatalf("save bandwidth: %v %v", res.Errors, err)
	}
	if res, err := bw.SaveLimit(ctx, &cfg, DeviceLimit{MAC: "AA:BB:CC:DD:EE:01", Profile: ProfileCustom, DownKbps: 2048, UpKbps: 1024}); err != nil || !res.OK() {
		t.Fatalf("save limit: %v %v", res.Errors, err)
	}
	saved, _, _ := repo.LoadConfig(ctx)
	if limit, ok := saved.Bandwidth.Limits["aa:bb:cc:dd:ee:01"]; !ok || limit.DownKbps != 2048 || limit.UpKbps != 1024 {
		t.Fatalf("stored limits = %+v", saved.Bandwidth.Limits)
	}
	if err := bw.Apply(ctx, saved); err != nil {
		t.Fatalf("apply bandwidth: %v", err)
	}
	if len(osBackend.bwCalls) != 1 || osBackend.bwCalls[0].GlobalDownKbps != 5000 {
		t.Fatalf("ApplyBandwidth calls = %+v", osBackend.bwCalls)
	}
	if err := bw.DeleteLimit(ctx, &saved, "aa:bb:cc:dd:ee:01"); err != nil {
		t.Fatalf("delete limit: %v", err)
	}
	if _, ok := saved.Bandwidth.Limits["aa:bb:cc:dd:ee:01"]; ok {
		t.Fatalf("limit was not removed: %+v", saved.Bandwidth.Limits)
	}
	if _, err := bw.SaveLimit(ctx, &cfg, DeviceLimit{MAC: "bad", DownKbps: 1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid limit MAC error = %v", err)
	}
}

func TestDeviceActionsAndWhitelistToggle(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = readyCaps(now)
	caps := NewHardwareCapabilityManager(osBackend, func() time.Time { return now })
	logger := NewEventLogger(repo, func() time.Time { return now })
	cfg := DefaultConfig(osBackend.caps.Adapters)
	if _, err := caps.Detect(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	mgr := NewHotspotManager(repo, osBackend, caps, logger, NewSecurityManager(), func() time.Time { return now })
	white := NewWhitelistManager(repo, logger)
	black := NewBlacklistManager(repo, logger)

	if err := white.SetEnabled(ctx, true); err != nil {
		t.Fatalf("enable whitelist: %v", err)
	}
	saved, _, _ := repo.LoadConfig(ctx)
	if !saved.WhitelistOn {
		t.Fatal("whitelist flag not persisted")
	}
	if err := white.Add(ctx, WhitelistEntry{MAC: "aa:bb:cc:dd:ee:01", Name: "Autorizado"}); err != nil {
		t.Fatal(err)
	}
	osBackend.status.Running = true
	if err := mgr.BlockDevice(ctx, saved, Device{MAC: "AA:BB:CC:DD:EE:02", Name: "Intruso", Connected: true}, "Motivo de prueba"); err != nil {
		t.Fatalf("BlockDevice: %v", err)
	}
	blackList, _ := black.List(ctx, false)
	if len(blackList) != 1 || blackList[0].MAC != "aa:bb:cc:dd:ee:02" || !strings.Contains(blackList[0].Reason, "Motivo") {
		t.Fatalf("blacklist after block = %+v", blackList)
	}
	if len(osBackend.accessCalls) == 0 {
		t.Fatal("blocking a device must refresh the access policy")
	}
	lastAccess := osBackend.accessCalls[len(osBackend.accessCalls)-1]
	if !strings.Contains(lastAccess, "aa:bb:cc:dd:ee:01") || !strings.Contains(lastAccess, "aa:bb:cc:dd:ee:02") {
		t.Fatalf("policy call = %q", lastAccess)
	}
	if err := mgr.UnblockDevice(ctx, saved, "aa:bb:cc:dd:ee:02"); err != nil {
		t.Fatalf("UnblockDevice: %v", err)
	}
	blackList, _ = black.List(ctx, true)
	if len(blackList) != 1 || blackList[0].Active {
		t.Fatalf("blacklist after unblock = %+v", blackList)
	}
}
