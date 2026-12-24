// modules/store/hotspot_test.go
// Tests for the SQLite HotspotRepository implementation.
// Used by go test only; depends on modules/store, modules/hotspot and the shared test store helper.
package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

func newHotspotRepo(t *testing.T) (*HotspotRepository, *Store) {
	t.Helper()
	s := newTestStore(t)
	repo, err := NewHotspotRepository(s)
	if err != nil {
		t.Fatalf("NewHotspotRepository: %v", err)
	}
	return repo, s
}

func TestHotspotRepositoryReadOnlyRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hotspot.db")
	rw, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := NewHotspotRepository(rw); err != nil {
		t.Fatalf("writable store should be accepted: %v", err)
	}
	if _, err := NewHotspotRepository(nil); err == nil {
		t.Fatal("nil store must be rejected")
	}
	_ = rw.Close()
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()
	if _, err := NewHotspotRepository(ro); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only store error = %v, want ErrReadOnly", err)
	}
}

func TestHotspotRepositoryConfigLabelsListsReservations(t *testing.T) {
	ctx := context.Background()
	repo, _ := newHotspotRepo(t)

	cfg := hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0", SupportsAP: true}})
	cfg.SSID = "Aula 3"
	if _, ok, err := repo.LoadConfig(ctx); err != nil || ok {
		t.Fatalf("empty config: ok=%v err=%v", ok, err)
	}
	if err := repo.SaveConfig(ctx, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	cfg.SSID = "Aula 4"
	cfg.MaxClients = 12
	if err := repo.SaveConfig(ctx, cfg); err != nil {
		t.Fatalf("SaveConfig upsert: %v", err)
	}
	got, ok, err := repo.LoadConfig(ctx)
	if err != nil || !ok || got.SSID != "Aula 4" || got.MaxClients != 12 || got.DHCP.Gateway != cfg.DHCP.Gateway {
		t.Fatalf("LoadConfig = %+v, ok=%v, err=%v", got, ok, err)
	}

	if err := repo.SetLabel(ctx, "aa:bb:cc:dd:ee:01", "TV salón"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}
	if err := repo.SetLabel(ctx, "aa:bb:cc:dd:ee:02", "Tablet"); err != nil {
		t.Fatalf("SetLabel 2: %v", err)
	}
	if err := repo.SetLabel(ctx, "aa:bb:cc:dd:ee:02", ""); err != nil {
		t.Fatalf("SetLabel delete: %v", err)
	}
	labels, err := repo.ListLabels(ctx)
	if err != nil || len(labels) != 1 || labels["aa:bb:cc:dd:ee:01"] != "TV salón" {
		t.Fatalf("labels = %v, %v", labels, err)
	}

	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	if err := repo.PutWhitelist(ctx, hotspot.WhitelistEntry{MAC: "aa:bb:cc:dd:ee:01", Name: "Portátil", Label: "clase", CreatedAt: now}); err != nil {
		t.Fatalf("PutWhitelist: %v", err)
	}
	if err := repo.PutWhitelist(ctx, hotspot.WhitelistEntry{MAC: "aa:bb:cc:dd:ee:01", Name: "Portátil 2", Label: "clase", CreatedAt: now.Add(time.Hour)}); err != nil {
		t.Fatalf("PutWhitelist update: %v", err)
	}
	white, err := repo.ListWhitelist(ctx)
	if err != nil || len(white) != 1 || white[0].Name != "Portátil 2" || !white[0].CreatedAt.Equal(now) {
		t.Fatalf("whitelist = %+v, %v", white, err)
	}
	if err := repo.DeleteWhitelist(ctx, "aa:bb:cc:dd:ee:01"); err != nil {
		t.Fatalf("DeleteWhitelist: %v", err)
	}
	if white, _ = repo.ListWhitelist(ctx); len(white) != 0 {
		t.Fatalf("whitelist after delete = %+v", white)
	}

	active := hotspot.BlacklistEntry{MAC: "aa:bb:cc:dd:ee:02", Name: "Intruso", Reason: "manual", BlockedAt: now, Active: true}
	inactive := hotspot.BlacklistEntry{MAC: "aa:bb:cc:dd:ee:03", Reason: "antiguo", BlockedAt: now.Add(-time.Hour), Active: false, UnblockedAt: now}
	if err := repo.PutBlacklist(ctx, active); err != nil {
		t.Fatalf("PutBlacklist: %v", err)
	}
	if err := repo.PutBlacklist(ctx, inactive); err != nil {
		t.Fatalf("PutBlacklist inactive: %v", err)
	}
	onlyActive, err := repo.ListBlacklist(ctx, false)
	if err != nil || len(onlyActive) != 1 || onlyActive[0].MAC != active.MAC || !onlyActive[0].Active {
		t.Fatalf("active blacklist = %+v, %v", onlyActive, err)
	}
	all, err := repo.ListBlacklist(ctx, true)
	if err != nil || len(all) != 2 {
		t.Fatalf("full blacklist = %+v, %v", all, err)
	}
	// Unblocking updates the same row and preserves history.
	active.Active = false
	active.UnblockedAt = now.Add(time.Minute)
	if err := repo.PutBlacklist(ctx, active); err != nil {
		t.Fatalf("PutBlacklist unblock: %v", err)
	}
	if onlyActive, _ = repo.ListBlacklist(ctx, false); len(onlyActive) != 0 {
		t.Fatalf("unblocked entries must leave active list: %+v", onlyActive)
	}
	if all, _ = repo.ListBlacklist(ctx, true); len(all) != 2 {
		t.Fatalf("history rows should remain: %+v", all)
	}
	if err := repo.DeleteBlacklist(ctx, inactive.MAC); err != nil {
		t.Fatalf("DeleteBlacklist: %v", err)
	}

	res := hotspot.Reservation{MAC: "aa:bb:cc:dd:ee:01", IP: "192.168.50.20", Name: "Impresora", CreatedAt: now}
	if err := repo.PutReservation(ctx, res); err != nil {
		t.Fatalf("PutReservation: %v", err)
	}
	res.IP = "192.168.50.21"
	if err := repo.PutReservation(ctx, res); err != nil {
		t.Fatalf("PutReservation update: %v", err)
	}
	list, err := repo.ListReservations(ctx)
	if err != nil || len(list) != 1 || list[0].IP != "192.168.50.21" || !list[0].CreatedAt.Equal(now) {
		t.Fatalf("reservations = %+v, %v", list, err)
	}
	if err := repo.DeleteReservation(ctx, res.MAC); err != nil {
		t.Fatalf("DeleteReservation: %v", err)
	}
	if list, _ = repo.ListReservations(ctx); len(list) != 0 {
		t.Fatalf("reservations after delete = %+v", list)
	}
}

func TestHotspotRepositoryTrafficAndUsage(t *testing.T) {
	ctx := context.Background()
	repo, _ := newHotspotRepo(t)
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

	for i := 0; i < 5; i++ {
		s := hotspot.TrafficSample{
			TS: base.Add(time.Duration(i) * time.Second), DownloadBPS: float64(100 * i), UploadBPS: float64(10 * i),
			Connected: i, Running: i%2 == 0, RxTotal: uint64(1000 * i),
		}
		if err := repo.AddTrafficSample(ctx, s); err != nil {
			t.Fatalf("AddTrafficSample: %v", err)
		}
	}
	// Out-of-range samples are excluded.
	if err := repo.AddTrafficSample(ctx, hotspot.TrafficSample{TS: base.Add(-time.Hour), DownloadBPS: 9, Connected: 99}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.QueryTrafficSamples(ctx, hotspot.TimeRange{From: base, To: base.Add(4 * time.Second)}, 0)
	if err != nil || len(got) != 5 {
		t.Fatalf("traffic range = %+v, %v", got, err)
	}
	if !got[0].TS.Equal(base) || got[4].Connected != 4 || got[4].RxTotal != 4000 || !got[0].Running || got[1].Running {
		t.Fatalf("traffic ordering/flags = %+v", got)
	}
	got, err = repo.QueryTrafficSamples(ctx, hotspot.TimeRange{From: base, To: base.Add(4 * time.Second)}, 2)
	if err != nil || len(got) != 2 || got[0].Connected != 3 || got[1].Connected != 4 {
		t.Fatalf("limited traffic should return latest N ascending: %+v, %v", got, err)
	}
	if max, err := repo.MaxConnectedSince(ctx, base); err != nil || max != 4 {
		t.Fatalf("MaxConnectedSince = %d, %v", max, err)
	}

	samples := []hotspot.DeviceTrafficSample{
		{TS: base, MAC: "aa:bb:cc:dd:ee:01", DownBytes: 100, UpBytes: 10},
		{TS: base.Add(time.Second), MAC: "aa:bb:cc:dd:ee:01", DownBytes: 50, UpBytes: 5},
		{TS: base, MAC: "aa:bb:cc:dd:ee:02", DownBytes: 300, UpBytes: 30},
		{TS: base.Add(-time.Hour), MAC: "aa:bb:cc:dd:ee:03", DownBytes: 999, UpBytes: 999},
	}
	if err := repo.AddDeviceTraffic(ctx, samples); err != nil {
		t.Fatalf("AddDeviceTraffic: %v", err)
	}
	if err := repo.AddDeviceTraffic(ctx, nil); err != nil {
		t.Fatalf("empty device traffic: %v", err)
	}
	cons, err := repo.QueryDeviceConsumption(ctx, hotspot.TimeRange{From: base, To: base.Add(time.Second)})
	if err != nil || len(cons) != 2 {
		t.Fatalf("consumption = %+v, %v", cons, err)
	}
	byMAC := map[string]hotspot.DeviceConsumption{}
	for _, c := range cons {
		byMAC[c.MAC] = c
	}
	if c := byMAC["aa:bb:cc:dd:ee:01"]; c.Download != 150 || c.Upload != 15 || c.Total != 165 {
		t.Fatalf("device 1 consumption = %+v", c)
	}
	if c := byMAC["aa:bb:cc:dd:ee:02"]; c.Total != 330 {
		t.Fatalf("device 2 consumption = %+v", c)
	}

	u := hotspot.DeviceUsage{
		MAC: "aa:bb:cc:dd:ee:01", TotalDown: 1000, TotalUp: 100, DayKey: "2026-01-02", DayDown: 500, DayUp: 50,
		MonthKey: "2026-01", MonthDown: 800, MonthUp: 80, UpdatedAt: base,
	}
	if err := repo.UpsertDeviceUsage(ctx, u); err != nil {
		t.Fatalf("UpsertDeviceUsage: %v", err)
	}
	u.TotalDown, u.DayDown = 2000, 1500
	if err := repo.UpsertDeviceUsage(ctx, u); err != nil {
		t.Fatalf("UpsertDeviceUsage update: %v", err)
	}
	usage, err := repo.ListDeviceUsage(ctx)
	if err != nil || len(usage) != 1 {
		t.Fatalf("usage = %+v, %v", usage, err)
	}
	if got := usage[u.MAC]; got.TotalDown != 2000 || got.DayDown != 1500 || got.MonthKey != "2026-01" || !got.UpdatedAt.Equal(base) {
		t.Fatalf("stored usage = %+v", got)
	}
}

func TestHotspotRepositoryEventsAndPrune(t *testing.T) {
	ctx := context.Background()
	repo, _ := newHotspotRepo(t)
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

	mk := func(ts time.Time, typ, sev, mac, name, msg, details string) int64 {
		id, err := repo.AddEvent(ctx, hotspot.Event{TS: ts, Type: typ, Severity: sev, DeviceMAC: mac, DeviceName: name, Message: msg, Details: details})
		if err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
		return id
	}
	id1 := mk(base, hotspot.EvHotspotStarted, "info", "", "", "Hotspot activado", "ssid=HostPOS")
	id2 := mk(base.Add(time.Minute), hotspot.EvDeviceBlocked, "warning", "aa:bb:cc:dd:ee:01", "Móvil", "Dispositivo bloqueado", "motivo=prueba")
	id3 := mk(base.Add(2*time.Minute), hotspot.EvDeviceKicked, "info", "aa:bb:cc:dd:ee:02", "Tablet", "Dispositivo expulsado", "")
	if id1 == 0 || id2 == 0 || id3 == 0 {
		t.Fatalf("event ids = %d %d %d", id1, id2, id3)
	}

	all, err := repo.QueryEvents(ctx, hotspot.EventFilter{})
	if err != nil || len(all) != 3 {
		t.Fatalf("all events = %+v, %v", all, err)
	}
	if all[0].ID != id3 || all[1].ID != id2 || all[2].ID != id1 {
		t.Fatalf("events should be newest first: %+v", all)
	}
	typed, err := repo.QueryEvents(ctx, hotspot.EventFilter{Types: []string{hotspot.EvDeviceBlocked}})
	if err != nil || len(typed) != 1 || typed[0].ID != id2 {
		t.Fatalf("typed events = %+v, %v", typed, err)
	}
	ranged, err := repo.QueryEvents(ctx, hotspot.EventFilter{From: base.Add(30 * time.Second), To: base.Add(90 * time.Second)})
	if err != nil || len(ranged) != 1 || ranged[0].ID != id2 {
		t.Fatalf("ranged events = %+v, %v", ranged, err)
	}
	searched, err := repo.QueryEvents(ctx, hotspot.EventFilter{Query: "PRUEBA"})
	if err != nil || len(searched) != 1 || searched[0].ID != id2 {
		t.Fatalf("search details = %+v, %v", searched, err)
	}
	searched, err = repo.QueryEvents(ctx, hotspot.EventFilter{Query: "tablet"})
	if err != nil || len(searched) != 1 || searched[0].ID != id3 {
		t.Fatalf("search device name = %+v, %v", searched, err)
	}
	searched, err = repo.QueryEvents(ctx, hotspot.EventFilter{Query: "ee:02"})
	if err != nil || len(searched) != 1 || searched[0].ID != id3 {
		t.Fatalf("search MAC = %+v, %v", searched, err)
	}
	limited, err := repo.QueryEvents(ctx, hotspot.EventFilter{Limit: 2})
	if err != nil || len(limited) != 2 || limited[0].ID != id3 || limited[1].ID != id2 {
		t.Fatalf("limited events = %+v, %v", limited, err)
	}

	// Prune drops old samples and only events older than the extra 180 days.
	old := base.AddDate(0, 0, -200)
	recent := base.AddDate(0, 0, -20)
	if err := repo.AddTrafficSample(ctx, hotspot.TrafficSample{TS: old, Connected: 1}); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddTrafficSample(ctx, hotspot.TrafficSample{TS: recent, Connected: 2}); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddDeviceTraffic(ctx, []hotspot.DeviceTrafficSample{
		{TS: old, MAC: "aa:bb:cc:dd:ee:09", DownBytes: 1},
		{TS: recent, MAC: "aa:bb:cc:dd:ee:09", DownBytes: 2},
	}); err != nil {
		t.Fatal(err)
	}
	oldEvent := mk(base.AddDate(0, 0, -250), hotspot.EvHotspotStopped, "info", "", "", "muy antiguo", "")
	recentEvent := mk(base.AddDate(0, 0, -20), hotspot.EvHotspotStopped, "info", "", "", "reciente", "")
	if err := repo.PruneHotspot(ctx, base.Add(-30*24*time.Hour)); err != nil {
		t.Fatalf("PruneHotspot: %v", err)
	}
	traffic, err := repo.QueryTrafficSamples(ctx, hotspot.TimeRange{From: base.AddDate(-1, 0, 0), To: base}, 0)
	if err != nil || len(traffic) != 1 || traffic[0].Connected != 2 {
		t.Fatalf("traffic after prune = %+v, %v", traffic, err)
	}
	cons, err := repo.QueryDeviceConsumption(ctx, hotspot.TimeRange{From: base.AddDate(-1, 0, 0), To: base})
	if err != nil || len(cons) != 1 || cons[0].Total != 2 {
		t.Fatalf("device traffic after prune = %+v, %v", cons, err)
	}
	events, err := repo.QueryEvents(ctx, hotspot.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, e := range events {
		seen[e.ID] = true
	}
	if seen[oldEvent] || !seen[recentEvent] {
		t.Fatalf("event pruning kept wrong rows: seen=%v old=%d recent=%d", seen, oldEvent, recentEvent)
	}
}
