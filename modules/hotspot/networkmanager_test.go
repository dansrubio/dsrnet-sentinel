// modules/hotspot/networkmanager_test.go
// Tests for the NetworkManager fallback capabilities, validation and manager path.
// Used by `go test ./modules/hotspot`; depends on fake_test.go and the public hotspot API.
package hotspot

import (
	"context"
	"strings"
	"testing"
	"time"
)

func nmCaps(now time.Time) Capabilities {
	c := readyCaps(now)
	c.IsRoot = false
	c.CanPrivilege = false
	c.PasswordlessSudo = false
	c.Backend = BackendNetworkManager
	c.Features[FeatNetworkManager] = Feature{State: StateAvailable}
	return normalizeCapabilities(c, "wlan0", now)
}

func TestNormalizeNetworkManagerCapabilities(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	raw := readyCaps(now)
	raw.IsRoot, raw.CanPrivilege, raw.PasswordlessSudo = false, false, false
	raw.Backend = BackendNetworkManager
	raw.Tools["hostapd"] = ToolInfo{Found: false}
	raw.Tools["nmcli"] = ToolInfo{Found: true, Path: "/usr/bin/nmcli"}
	raw.Features[FeatNetworkManager] = Feature{State: StateAvailable}
	caps := normalizeCapabilities(raw, "wlan0", now)
	if caps.Feature(FeatDHCP).State != StateAvailable {
		t.Fatalf("NM DHCP feature = %+v", caps.Feature(FeatDHCP))
	}
	if caps.Feature(FeatBandwidthLimit).State != StateNeedsConfig {
		t.Fatalf("NM bandwidth feature = %+v", caps.Feature(FeatBandwidthLimit))
	}
	a := caps.Adapters[0]
	for key, want := range map[string]CapabilityState{
		FeatAP: StateAvailable, FeatWPA2: StateAvailable, FeatWPA3: StateNeedsConfig,
		FeatMixed: StateNeedsConfig, FeatOpen: StateNeedsConfig, FeatDHCP: StateAvailable,
		FeatBandwidthLimit: StateNeedsConfig, FeatClientIsolation: StateNeedsPermissions,
		FeatAccessControl: StateNeedsPermissions,
	} {
		if got := AdapterFeature(caps, a, key); got.State != want {
			t.Errorf("adapter %s = %+v, want %s", key, got, want)
		}
	}
	if caps.Compatibility != "available" {
		t.Errorf("NM compatibility = %q", caps.Compatibility)
	}
	if len(caps.Suggestions) == 0 || !strings.Contains(strings.Join(caps.Suggestions, " "), "NetworkManager") {
		t.Errorf("NM suggestions missing backend explanation: %v", caps.Suggestions)
	}
}

func TestNetworkManagerValidation(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	caps := nmCaps(now)
	cfg := DefaultConfig(caps.Adapters)
	res := ValidateConfig(cfg, caps, true)
	if !res.OK() {
		t.Fatalf("default config should apply with NetworkManager fallback: %v", res.Errors)
	}
	if len(res.Warnings) == 0 || !strings.Contains(strings.Join(res.Warnings, " "), "DNS") {
		t.Fatalf("expected NetworkManager DNS warning, got %v", res.Warnings)
	}
	cases := []struct {
		name string
		edit func(*Config)
		want string
	}{
		{"wpa3", func(c *Config) { c.Security = SecWPA3 }, "hostapd"},
		{"hidden", func(c *Config) { c.Hidden = true }, "oculto"},
		{"dual", func(c *Config) { c.Band = BandDual }, "Dual Band"},
		{"width", func(c *Config) { c.Band = Band5; c.Width5 = 80 }, "20 MHz"},
		{"standard", func(c *Config) { c.Standard = StandardAC }, "NetworkManager"},
		{"txpower", func(c *Config) { c.TxPower = TxHigh }, "potencia"},
		{"max clients", func(c *Config) { c.MaxClients = 8 }, "límite"},
		{"timeout", func(c *Config) { c.MaxConnectionMinutes = 30 }, "tiempo"},
	}
	for _, tc := range cases {
		bad := cfg
		tc.edit(&bad)
		r := ValidateConfig(bad, caps, true)
		if r.OK() || !strings.Contains(strings.Join(r.Errors, " "), tc.want) {
			t.Errorf("%s: errors = %v, want substring %q", tc.name, r.Errors, tc.want)
		}
	}
}

func TestNetworkManagerManagerApplyAndRestrictions(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	clock := now
	nowFn := func() time.Time { return clock }
	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = nmCaps(now)
	caps := NewHardwareCapabilityManager(osBackend, nowFn)
	logger := NewEventLogger(repo, nowFn)
	mgr := NewHotspotManager(repo, osBackend, caps, logger, NewSecurityManager(), nowFn)
	if _, err := caps.Detect(ctx, Config{}); err != nil {
		t.Fatalf("detect: %v", err)
	}
	cfg := DefaultConfig(osBackend.caps.Adapters)
	res, err := mgr.Apply(ctx, cfg)
	if err != nil || !res.OK() {
		t.Fatalf("NM apply failed: %v %v", res.Errors, err)
	}
	if len(osBackend.started) != 1 || len(osBackend.dhcpApplied) != 0 {
		// The fake OS receives ApplyDHCP from the manager because FeatDHCP is available.
		if len(osBackend.started) != 1 || len(osBackend.dhcpApplied) != 1 {
			t.Fatalf("start/dhcp calls: started=%d dhcp=%d", len(osBackend.started), len(osBackend.dhcpApplied))
		}
	}
	if len(osBackend.internetCalls) != 1 {
		t.Fatalf("internet access calls = %v", osBackend.internetCalls)
	}

	repo.reservations = []Reservation{{MAC: "aa:bb:cc:00:00:01", IP: "192.168.50.50"}}
	bad := cfg
	bad.SSID = "HostPOS-Res"
	if r := mgr.ValidateForApply(ctx, bad); r.OK() || !strings.Contains(strings.Join(r.Errors, " "), "reservas DHCP") {
		t.Fatalf("reservation validation = %v", r.Errors)
	}
	if _, err := mgr.Apply(ctx, bad); err == nil {
		t.Fatal("apply with reservations must fail under NetworkManager")
	}
	repo.reservations = nil

	policy := cfg
	policy.SSID = "HostPOS-Policy"
	policy.WhitelistOn = true
	if r := mgr.ValidateForApply(ctx, policy); r.OK() || !strings.Contains(strings.Join(r.Errors, " "), "nftables") {
		t.Fatalf("policy validation = %v", r.Errors)
	}
	bw := cfg
	bw.SSID = "HostPOS-BW"
	bw.Bandwidth.Enabled = true
	bw.Bandwidth.GlobalDownKbps = 1000
	if r := mgr.ValidateForApply(ctx, bw); r.OK() || !strings.Contains(strings.Join(r.Errors, " "), "ancho de banda") {
		t.Fatalf("bandwidth validation = %v", r.Errors)
	}
}
