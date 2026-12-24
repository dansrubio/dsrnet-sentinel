// modules/hotspot/core_test.go
// Unit tests for validation, security/access priority, capabilities and manager rollback.
// Used by `go test ./modules/hotspot`; depends on fake_test.go and the public hotspot API.
package hotspot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidationConfigAndApply(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	caps := readyCaps(now)
	cfg := DefaultConfig(caps.Adapters)

	if res := ValidateConfig(cfg, caps, false); !res.OK() {
		t.Fatalf("default config should be valid: %v", res.Errors)
	}
	if res := ValidateConfig(cfg, caps, true); !res.OK() {
		t.Fatalf("default config should be applicable with ready hostapd privileges: %v", res.Errors)
	}

	bad := cfg
	bad.SSID = ""
	if ValidateSSID(bad.SSID) == nil {
		t.Fatal("empty SSID must be rejected")
	}
	bad.SSID = strings.Repeat("x", 33)
	if ValidateSSID(bad.SSID) == nil {
		t.Fatal("SSID longer than 32 bytes must be rejected")
	}
	bad.SSID = "bad\x01ssid"
	if ValidateSSID(bad.SSID) == nil {
		t.Fatal("control characters in SSID must be rejected")
	}

	bad = cfg
	bad.Passphrase = "short"
	if res := ValidateConfig(bad, caps, false); res.OK() {
		t.Fatal("short WPA passphrase must be rejected")
	}
	bad.Security = SecOpen
	bad.Passphrase = "leftover"
	if res := ValidateConfig(bad, caps, false); res.OK() {
		t.Fatal("open network must not keep a passphrase")
	}
	bad.Passphrase = ""
	if res := ValidateConfig(bad, caps, false); !res.OK() || len(res.Warnings) == 0 {
		t.Fatalf("open network without passphrase should pass with warning: %v %v", res.Errors, res.Warnings)
	}

	bad = cfg
	bad.WPSOff = false
	if res := ValidateConfig(bad, caps, false); res.OK() {
		t.Fatal("WPS enabled must be rejected")
	}

	bad = cfg
	bad.Channel24 = 999
	if res := ValidateConfig(bad, caps, false); res.OK() {
		t.Fatal("unknown channel must be rejected")
	}

	noIR := readyCaps(now)
	noIR.Adapters[0].Bands[0].Channels[0].NoIR = true
	bad = cfg
	bad.Band = Band24
	bad.Channel24 = 1
	if res := ValidateConfig(bad, noIR, false); res.OK() {
		t.Fatal("No-IR channel must be rejected")
	}

	bad = cfg
	bad.MaxClients = MaxClientsLimit + 1
	if res := ValidateConfig(bad, caps, false); res.OK() {
		t.Fatal("excessive client limit must be rejected")
	}

	missingHostapd := readyCaps(now)
	missingHostapd.Tools["hostapd"] = ToolInfo{Found: false}
	missingHostapd = normalizeCapabilities(missingHostapd, "wlan0", now)
	if res := ValidateConfig(cfg, missingHostapd, false); !res.OK() {
		t.Fatalf("saving without hostapd should be allowed: %v", res.Errors)
	}
	if res := ValidateConfig(cfg, missingHostapd, true); res.OK() {
		t.Fatal("applying without hostapd must fail")
	}
	if res := ValidateConfig(cfg, missingHostapd, true); !strings.Contains(strings.Join(res.Errors, " "), "hostapd") &&
		!strings.Contains(strings.Join(res.Errors, " "), "WPA") {
		t.Fatalf("apply error should explain missing hostapd: %v", res.Errors)
	}
}

func TestSecurityOptionsMapsMixedMode(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	caps := readyCaps(now)
	options := NewSecurityManager().Options(context.Background(), caps, "wlan0")
	seen := map[string]bool{}
	for _, o := range options {
		seen[o.Mode] = true
		if o.Feature.State != StateAvailable {
			t.Errorf("security option %s should be available: %+v", o.Mode, o.Feature)
		}
	}
	for _, mode := range []string{SecWPA2, SecWPA3, SecMixed, SecOpen} {
		if !seen[mode] {
			t.Errorf("security option %s missing from %+v", mode, options)
		}
	}
	for _, o := range NewSecurityManager().Options(context.Background(), caps, "missing") {
		if o.Feature.State != StateUnavailable {
			t.Errorf("unknown adapter option %s = %+v, want unavailable", o.Mode, o.Feature)
		}
	}
}

func TestAccessPriorityBlacklistWhitelistNormal(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	logger := NewEventLogger(repo, func() time.Time { return now })
	access := NewAccessControlManager(repo, logger)
	white := NewWhitelistManager(repo, logger)
	black := NewBlacklistManager(repo, logger)

	trusted := "AA:BB:CC:00:00:01"
	blocked := "AA:BB:CC:00:00:02"
	stranger := "AA:BB:CC:00:00:03"

	if err := white.Add(ctx, WhitelistEntry{MAC: trusted, Name: "Portátil", Label: "trabajo"}); err != nil {
		t.Fatalf("add whitelist: %v", err)
	}
	if err := black.Block(ctx, BlacklistEntry{MAC: blocked, Name: "Móvil", Reason: "prueba"}); err != nil {
		t.Fatalf("block device: %v", err)
	}
	if err := white.Add(ctx, WhitelistEntry{MAC: blocked, Name: "Bloqueado"}); err != nil {
		t.Fatalf("add blocked to whitelist: %v", err)
	}

	// Whitelist off: trusted and stranger allowed, blocked denied.
	dec, err := access.Decide(ctx, false, trusted)
	if err != nil || !dec.Allowed || dec.Reason != ReasonOpenPolicy {
		t.Fatalf("trusted with whitelist off = %+v, %v", dec, err)
	}
	dec, err = access.Decide(ctx, false, stranger)
	if err != nil || !dec.Allowed || dec.Reason != ReasonOpenPolicy {
		t.Fatalf("stranger with whitelist off = %+v, %v", dec, err)
	}
	dec, err = access.Decide(ctx, false, blocked)
	if err != nil || dec.Allowed || dec.Reason != ReasonBlacklisted {
		t.Fatalf("blacklisted must always be denied = %+v, %v", dec, err)
	}

	// Whitelist on: trusted allowed, unregistered denied, blacklist beats whitelist.
	dec, err = access.Decide(ctx, true, trusted)
	if err != nil || !dec.Allowed || dec.Reason != ReasonWhitelisted {
		t.Fatalf("trusted with whitelist on = %+v, %v", dec, err)
	}
	dec, err = access.Decide(ctx, true, stranger)
	if err != nil || dec.Allowed || dec.Reason != ReasonNotWhitelisted {
		t.Fatalf("stranger with whitelist on = %+v, %v", dec, err)
	}
	dec, err = access.Decide(ctx, true, blocked)
	if err != nil || dec.Allowed || dec.Reason != ReasonBlacklisted {
		t.Fatalf("blacklist must win over whitelist = %+v, %v", dec, err)
	}

	allow, deny, err := access.Policy(ctx, true)
	if err != nil {
		t.Fatalf("policy: %v", err)
	}
	if len(allow) != 1 || allow[0] != "aa:bb:cc:00:00:01" {
		t.Fatalf("allow list should be normalized and exclude blacklisted MAC: %v", allow)
	}
	if len(deny) != 1 || deny[0] != "aa:bb:cc:00:00:02" {
		t.Fatalf("deny list should use normalized MAC: %v", deny)
	}

	if _, err := access.Decide(ctx, false, "not-a-mac"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid MAC error = %v", err)
	}

	// Unblocking keeps history and restores normal authorization.
	if err := black.Unblock(ctx, blocked); err != nil {
		t.Fatalf("unblock: %v", err)
	}
	dec, _ = access.Decide(ctx, true, blocked)
	if !dec.Allowed || dec.Reason != ReasonWhitelisted {
		t.Fatalf("unblocked whitelisted device = %+v", dec)
	}
	all, err := black.List(ctx, true)
	if err != nil || len(all) != 1 || all[0].Active || all[0].UnblockedAt.IsZero() {
		t.Fatalf("blacklist history = %+v, %v", all, err)
	}
}

func TestCapabilityNormalizationPropagatesServices(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	raw := Capabilities{
		OS: "Linux", DetectedAt: now, IsRoot: false, CanPrivilege: false,
		Adapters: []Adapter{{
			Name: "wlan0", SupportsAP: true,
			Features: map[string]Feature{
				FeatAP: {State: StateAvailable}, FeatWPA2: {State: StateAvailable}, FeatWPA3: {State: StateAvailable},
				FeatMixed: {State: StateAvailable}, FeatDHCP: {State: StateAvailable}, FeatBandwidthLimit: {State: StateAvailable},
				FeatAccessControl: {State: StateAvailable}, FeatBand24: {State: StateAvailable},
			},
		}},
		Tools: map[string]ToolInfo{
			"hostapd": {Found: true, Path: "/usr/sbin/hostapd"},
			"dnsmasq": {Found: true, Path: "/usr/sbin/dnsmasq"},
			"tc":      {Found: true, Path: "/usr/bin/tc"},
			"nft":     {Found: true, Path: "/usr/sbin/nft"},
			"iw":      {Found: true, Path: "/usr/sbin/iw"},
		},
	}
	caps := normalizeCapabilities(raw, "wlan0", now)
	if caps.Feature(FeatPrivileges).State != StateNeedsPermissions {
		t.Fatalf("privileges = %+v", caps.Feature(FeatPrivileges))
	}
	if caps.Feature(FeatHostapd).State != StateNeedsPermissions {
		t.Fatalf("hostapd should need permissions = %+v", caps.Feature(FeatHostapd))
	}
	if caps.Feature(FeatDHCP).State != StateNeedsPermissions || caps.Feature(FeatBandwidthLimit).State != StateNeedsPermissions {
		t.Fatalf("global DHCP/bandwidth should reflect permissions: dhcp=%+v bw=%+v",
			caps.Feature(FeatDHCP), caps.Feature(FeatBandwidthLimit))
	}
	if f := AdapterFeature(caps, caps.Adapters[0], FeatWPA2); f.State != StateNeedsPermissions {
		t.Fatalf("adapter WPA2 should inherit hostapd permission state: %+v", f)
	}
	if caps.Compatibility != "partial" {
		t.Fatalf("compatibility = %q, want partial", caps.Compatibility)
	}
	if len(caps.Suggestions) == 0 {
		t.Fatal("expected suggestions for missing privileges")
	}

	// Unsupported local feature is never upgraded by globally available service.
	raw.Adapters[0].Features[FeatWPA3] = Feature{State: StateUnsupported, Detail: "driver sin SAE"}
	caps = normalizeCapabilities(raw, "wlan0", now)
	if f := AdapterFeature(caps, caps.Adapters[0], FeatWPA3); f.State != StateUnsupported {
		t.Fatalf("unsupported adapter feature must be preserved: %+v", f)
	}
	// Client isolation comes from hostapd ap_isolate and must not depend on nft.
	if f := AdapterFeature(caps, caps.Adapters[0], FeatClientIsolation); f.State == StateNeedsConfig {
		t.Fatalf("client isolation must not require nftables: %+v", f)
	}
	if caps.Feature(FeatNftables).State != StateNeedsPermissions {
		t.Fatalf("nft feature = %+v", caps.Feature(FeatNftables))
	}
}

func TestManagerApplyRestartAndRollback(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	clock := now
	nowFn := func() time.Time { return clock }

	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = readyCaps(now)
	caps := NewHardwareCapabilityManager(osBackend, nowFn)
	logger := NewEventLogger(repo, nowFn)
	mgr := NewHotspotManager(repo, osBackend, caps, logger, NewSecurityManager(), nowFn)

	cfg := DefaultConfig(osBackend.caps.Adapters)
	cfg.ClientIsolation = true
	if _, err := caps.Detect(ctx, cfg); err != nil {
		t.Fatalf("detect: %v", err)
	}
	res, err := mgr.Apply(ctx, cfg)
	if err != nil || !res.OK() {
		t.Fatalf("first apply failed: %v %v", res.Errors, err)
	}
	if len(osBackend.started) != 1 || len(osBackend.dhcpApplied) != 1 {
		t.Fatalf("start/dhcp calls: start=%d dhcp=%d", len(osBackend.started), len(osBackend.dhcpApplied))
	}
	if osBackend.accessCalls == nil {
		t.Fatal("access policy was not applied")
	}
	if len(osBackend.internetCalls) != 1 || osBackend.internetCalls[0] != "wlan0" {
		t.Fatalf("internet access policy calls = %v", osBackend.internetCalls)
	}
	if n := countEvents(repo, EvHotspotStarted); n != 1 {
		t.Fatalf("expected exactly one started event, got %d", n)
	}

	// Second apply while running: restart, single restarted event.
	clock = now.Add(time.Minute)
	cfg.SSID = "HostPOS-New"
	res, err = mgr.Apply(ctx, cfg)
	if err != nil || !res.OK() {
		t.Fatalf("second apply failed: %v %v", res.Errors, err)
	}
	if len(osBackend.stopped) != 1 || len(osBackend.started) != 2 {
		t.Fatalf("restart calls: stopped=%d started=%d", len(osBackend.stopped), len(osBackend.started))
	}
	if n := countEvents(repo, EvHotspotStarted); n != 1 {
		t.Fatalf("restart must not duplicate started event: %d", n)
	}
	if n := countEvents(repo, EvHotspotRestarted); n != 1 {
		t.Fatalf("expected one restarted event, got %d", n)
	}

	// Failure while applying bad config rolls back to the previous saved config.
	old := cfg
	osBackend.failStartFor = "Broken"
	broken := cfg
	broken.SSID = "Broken"
	clock = now.Add(2 * time.Minute)
	res, err = mgr.Apply(ctx, broken)
	if err == nil {
		t.Fatal("broken apply must fail")
	}
	var rb *RollbackError
	if !errors.As(err, &rb) || !rb.Restored {
		t.Fatalf("expected restored RollbackError, got %v", err)
	}
	saved, ok, _ := repo.LoadConfig(ctx)
	if !ok || saved.SSID != old.SSID {
		t.Fatalf("saved config after rollback = %q, want %q", saved.SSID, old.SSID)
	}
	if len(osBackend.started) != 3 || osBackend.started[2].SSID != old.SSID {
		t.Fatalf("rollback should restart previous config: %+v", osBackend.started)
	}
	if !osBackend.status.Running {
		t.Fatal("hotspot should be running again after rollback")
	}
	if n := countEvents(repo, EvConfigRollback); n != 1 {
		t.Fatalf("rollback warning events = %d", n)
	}
	if n := countEvents(repo, EvHotspotStarted); n != 1 {
		t.Fatalf("rollback start must not log another started event: %d", n)
	}
}

func TestManagerApplyRollbackWithNoPriorConfigRestoresDefaults(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = readyCaps(now)
	osBackend.failStartFor = "Broken"
	caps := NewHardwareCapabilityManager(osBackend, func() time.Time { return now })
	logger := NewEventLogger(repo, func() time.Time { return now })
	mgr := NewHotspotManager(repo, osBackend, caps, logger, NewSecurityManager(), func() time.Time { return now })

	cfg := DefaultConfig(osBackend.caps.Adapters)
	cfg.SSID = "Broken"
	if _, err := caps.Detect(ctx, cfg); err != nil {
		t.Fatalf("detect: %v", err)
	}
	_, err := mgr.Apply(ctx, cfg)
	if err == nil {
		t.Fatal("apply must fail")
	}
	saved, ok, _ := repo.LoadConfig(ctx)
	if !ok {
		t.Fatal("rollback must persist the default config when no prior config existed")
	}
	if saved.SSID != DefaultConfig(osBackend.caps.Adapters).SSID {
		t.Fatalf("restored SSID = %q, want default", saved.SSID)
	}
}

func TestManagerApplyRejectsWithoutHostapd(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	noAP := readyCaps(now)
	noAP.Tools["hostapd"] = ToolInfo{Found: false}
	noAP = normalizeCapabilities(noAP, "wlan0", now)
	repo := newFakeRepo()
	osBackend := newFakeOS()
	osBackend.caps = noAP
	caps := NewHardwareCapabilityManager(osBackend, func() time.Time { return now })
	logger := NewEventLogger(repo, func() time.Time { return now })
	mgr := NewHotspotManager(repo, osBackend, caps, logger, NewSecurityManager(), func() time.Time { return now })
	cfg := DefaultConfig(noAP.Adapters)
	res, err := mgr.Apply(ctx, cfg)
	if err == nil || res.OK() {
		t.Fatal("apply without hostapd must be rejected")
	}
	if len(osBackend.started) != 0 {
		t.Fatal("OS start must not be called when prerequisites are missing")
	}
	if _, ok, _ := repo.LoadConfig(ctx); ok {
		t.Fatal("invalid config must not be persisted")
	}
}

func countEvents(repo *fakeRepo, typ string) int {
	repo.mu.Lock()
	defer repo.mu.Unlock()
	n := 0
	for _, e := range repo.events {
		if e.Type == typ {
			n++
		}
	}
	return n
}
