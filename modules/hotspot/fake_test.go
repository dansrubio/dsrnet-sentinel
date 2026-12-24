// modules/hotspot/fake_test.go
// In-memory repository, OS backend and counter fakes shared by the hotspot tests.
// Used only by hotspot tests; depends on the Repository/OS contracts and domain counters.
package hotspot

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

type fakeRepo struct {
	mu           sync.Mutex
	cfg          Config
	hasCfg       bool
	labels       map[string]string
	whitelist    map[string]WhitelistEntry
	blacklist    []BlacklistEntry
	reservations []Reservation
	traffic      []TrafficSample
	devTraffic   []DeviceTrafficSample
	usage        map[string]DeviceUsage
	events       []Event
	nextEventID  int64
	saveErr      error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		labels:      map[string]string{},
		whitelist:   map[string]WhitelistEntry{},
		usage:       map[string]DeviceUsage{},
		nextEventID: 1,
	}
}

func (r *fakeRepo) LoadConfig(ctx context.Context) (Config, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg, r.hasCfg, nil
}

func (r *fakeRepo) SaveConfig(ctx context.Context, cfg Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.cfg = cfg
	r.hasCfg = true
	return nil
}

func (r *fakeRepo) ListLabels(ctx context.Context) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]string{}
	for k, v := range r.labels {
		out[k] = v
	}
	return out, nil
}

func (r *fakeRepo) SetLabel(ctx context.Context, mac, label string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if label == "" {
		delete(r.labels, mac)
		return nil
	}
	r.labels[mac] = label
	return nil
}

func (r *fakeRepo) ListWhitelist(ctx context.Context) ([]WhitelistEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]WhitelistEntry, 0, len(r.whitelist))
	for _, e := range r.whitelist {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MAC < out[j].MAC })
	return out, nil
}

func (r *fakeRepo) PutWhitelist(ctx context.Context, entry WhitelistEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.whitelist[entry.MAC] = entry
	return nil
}

func (r *fakeRepo) DeleteWhitelist(ctx context.Context, mac string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.whitelist[mac]; !ok {
		return ErrNotFound
	}
	delete(r.whitelist, mac)
	return nil
}

func (r *fakeRepo) ListBlacklist(ctx context.Context, includeInactive bool) ([]BlacklistEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]BlacklistEntry, 0, len(r.blacklist))
	for _, e := range r.blacklist {
		if !includeInactive && !e.Active {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BlockedAt.After(out[j].BlockedAt) })
	return out, nil
}

func (r *fakeRepo) PutBlacklist(ctx context.Context, entry BlacklistEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.blacklist {
		if r.blacklist[i].MAC == entry.MAC {
			r.blacklist[i] = entry
			return nil
		}
	}
	r.blacklist = append(r.blacklist, entry)
	return nil
}

func (r *fakeRepo) DeleteBlacklist(ctx context.Context, mac string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.blacklist {
		if r.blacklist[i].MAC == mac {
			r.blacklist = append(r.blacklist[:i], r.blacklist[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (r *fakeRepo) ListReservations(ctx context.Context) ([]Reservation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Reservation(nil), r.reservations...), nil
}

func (r *fakeRepo) PutReservation(ctx context.Context, res Reservation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.reservations {
		if r.reservations[i].MAC == res.MAC {
			r.reservations[i] = res
			return nil
		}
	}
	r.reservations = append(r.reservations, res)
	return nil
}

func (r *fakeRepo) DeleteReservation(ctx context.Context, mac string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.reservations {
		if r.reservations[i].MAC == mac {
			r.reservations = append(r.reservations[:i], r.reservations[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (r *fakeRepo) AddTrafficSample(ctx context.Context, s TrafficSample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.traffic = append(r.traffic, s)
	return nil
}

func (r *fakeRepo) QueryTrafficSamples(ctx context.Context, tr TimeRange, limit int) ([]TrafficSample, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []TrafficSample
	for _, s := range r.traffic {
		if s.TS.Before(tr.From) || s.TS.After(tr.To) {
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TS.Before(out[j].TS) })
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (r *fakeRepo) AddDeviceTraffic(ctx context.Context, samples []DeviceTrafficSample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.devTraffic = append(r.devTraffic, samples...)
	return nil
}

func (r *fakeRepo) QueryDeviceConsumption(ctx context.Context, tr TimeRange) ([]DeviceConsumption, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	agg := map[string]*DeviceConsumption{}
	for _, s := range r.devTraffic {
		if s.TS.Before(tr.From) || s.TS.After(tr.To) {
			continue
		}
		c := agg[s.MAC]
		if c == nil {
			c = &DeviceConsumption{MAC: s.MAC}
			agg[s.MAC] = c
		}
		c.Download += s.DownBytes
		c.Upload += s.UpBytes
		c.Total += s.DownBytes + s.UpBytes
	}
	out := make([]DeviceConsumption, 0, len(agg))
	for _, c := range agg {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Total > out[j].Total })
	return out, nil
}

func (r *fakeRepo) ListDeviceUsage(ctx context.Context) (map[string]DeviceUsage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]DeviceUsage{}
	for k, v := range r.usage {
		out[k] = v
	}
	return out, nil
}

func (r *fakeRepo) UpsertDeviceUsage(ctx context.Context, u DeviceUsage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usage[u.MAC] = u
	return nil
}

func (r *fakeRepo) AddEvent(ctx context.Context, e Event) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e.ID == 0 {
		e.ID = r.nextEventID
		r.nextEventID++
	}
	r.events = append(r.events, e)
	return e.ID, nil
}

func (r *fakeRepo) QueryEvents(ctx context.Context, f EventFilter) ([]Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Event
	for _, e := range r.events {
		if len(f.Types) > 0 && !contains(f.Types, e.Type) {
			continue
		}
		if !f.From.IsZero() && e.TS.Before(f.From) {
			continue
		}
		if !f.To.IsZero() && e.TS.After(f.To) {
			continue
		}
		if f.Query != "" && !MatchEventQuery(e, f.Query) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TS.Equal(out[j].TS) {
			return out[i].ID > out[j].ID
		}
		return out[i].TS.After(out[j].TS)
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (r *fakeRepo) MaxConnectedSince(ctx context.Context, from time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	max := 0
	for _, s := range r.traffic {
		if s.TS.Before(from) {
			continue
		}
		if s.Connected > max {
			max = s.Connected
		}
	}
	return max, nil
}

func (r *fakeRepo) PruneHotspot(ctx context.Context, before time.Time) error { return nil }

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

type fakeOS struct {
	mu             sync.Mutex
	caps           Capabilities
	capsErr        error
	status         RuntimeStatus
	stations       []Station
	hints          []Station
	startErr       error
	stopErr        error
	statusErr      error
	applyDHCPErr   error
	applyBWErr     error
	applyAccessErr error
	started        []Config
	stopped        []Config
	dhcpApplied    []Config
	bwCalls        []BandwidthConfig
	accessCalls    []string
	internetCalls  []string
	vendor         map[string]string
	failStartFor   string
}

func newFakeOS() *fakeOS {
	return &fakeOS{
		status: RuntimeStatus{},
		vendor: map[string]string{},
	}
}

func (o *fakeOS) DetectCapabilities(ctx context.Context, cfg Config) (Capabilities, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.capsErr != nil {
		return Capabilities{}, o.capsErr
	}
	return o.caps, nil
}

func (o *fakeOS) Status(ctx context.Context, cfg Config) (RuntimeStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.statusErr != nil {
		return RuntimeStatus{}, o.statusErr
	}
	return o.status, nil
}

func (o *fakeOS) Start(ctx context.Context, cfg Config) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.startErr != nil {
		return o.startErr
	}
	if o.failStartFor != "" && cfg.SSID == o.failStartFor {
		return &StateError{State: StateUnavailable, Detail: "simulated start failure"}
	}
	o.started = append(o.started, cfg)
	o.status.Running = true
	o.status.Adapter = cfg.Adapter
	o.status.LastError = ""
	return nil
}

func (o *fakeOS) Stop(ctx context.Context, cfg Config) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stopped = append(o.stopped, cfg)
	if o.stopErr != nil {
		return o.stopErr
	}
	o.status.Running = false
	return nil
}

func (o *fakeOS) Kick(ctx context.Context, adapter, mac string) error { return nil }

func (o *fakeOS) DisconnectAll(ctx context.Context, adapter string) error { return nil }

func (o *fakeOS) Stations(ctx context.Context, adapter string, cfg Config) ([]Station, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]Station(nil), o.stations...), nil
}

func (o *fakeOS) DeviceHints(ctx context.Context, adapter string, cfg Config) ([]Station, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]Station(nil), o.hints...), nil
}

func (o *fakeOS) ApplyBandwidth(ctx context.Context, adapter string, cfg BandwidthConfig) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.applyBWErr != nil {
		return o.applyBWErr
	}
	o.bwCalls = append(o.bwCalls, cfg)
	return nil
}

func (o *fakeOS) ClearBandwidth(ctx context.Context, adapter string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return nil
}

func (o *fakeOS) ApplyDHCP(ctx context.Context, cfg Config, reservations []Reservation) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.applyDHCPErr != nil {
		return o.applyDHCPErr
	}
	o.dhcpApplied = append(o.dhcpApplied, cfg)
	return nil
}

func (o *fakeOS) ApplyAccessPolicy(ctx context.Context, cfg Config, allow, deny []string, whitelistOn bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.applyAccessErr != nil {
		return o.applyAccessErr
	}
	o.accessCalls = append(o.accessCalls, strings.Join(allow, ",")+"|"+strings.Join(deny, ","))
	return nil
}

func (o *fakeOS) ApplyInternetAccess(ctx context.Context, adapter string, allowInternet, localOnly bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.internetCalls = append(o.internetCalls, adapter)
	return nil
}

func (o *fakeOS) Vendor(ctx context.Context, mac string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.vendor[mac]
}

type fakeCounters struct {
	counters map[string]domain.Counters
}

func (f *fakeCounters) Read(ctx context.Context) (map[string]domain.Counters, error) {
	return f.counters, nil
}

// readyCaps returns a fully capable single-adapter capability set.
func readyCaps(now time.Time) Capabilities {
	adAPTER := Adapter{
		Name: "wlan0", PHY: "phy0", SupportsAP: true, State: "up", InterfaceType: "wifi",
		Bands: []BandCapability{
			{
				Band: Band24, Frequency: "2.4 GHz", WidthsMHz: []int{20, 40}, Standards: []string{StandardN},
				Channels: []ChannelInfo{{Number: 1, FrequencyMHz: 2412, MaxWidthMHz: 40}, {Number: 6, FrequencyMHz: 2437, MaxWidthMHz: 40}, {Number: 11, FrequencyMHz: 2462, MaxWidthMHz: 40}},
			},
			{
				Band: Band5, Frequency: "5 GHz", WidthsMHz: []int{20, 40, 80}, Standards: []string{StandardAC},
				Channels: []ChannelInfo{{Number: 36, FrequencyMHz: 5180, MaxWidthMHz: 80}, {Number: 40, FrequencyMHz: 5200, MaxWidthMHz: 80}},
			},
		},
		Features: map[string]Feature{
			FeatAP: {State: StateAvailable}, FeatWPA2: {State: StateAvailable}, FeatWPA3: {State: StateAvailable},
			FeatMixed: {State: StateAvailable}, FeatOpen: {State: StateAvailable},
			FeatBand24: {State: StateAvailable}, FeatBand5: {State: StateAvailable}, FeatDualBand: {State: StateAvailable},
			FeatClientIsolation: {State: StateAvailable}, FeatAccessControl: {State: StateAvailable}, FeatRSSI: {State: StateAvailable},
			FeatTxPower: {State: StateAvailable},
		},
	}
	caps := Capabilities{
		OS: "TestOS", Kernel: "6.0", IsRoot: true, CanPrivilege: true, DetectedAt: now,
		Adapters: []Adapter{adAPTER}, SelectedAdapter: "wlan0",
		Tools: map[string]ToolInfo{
			"hostapd": {Found: true, Path: "/usr/sbin/hostapd"}, "hostapd_cli": {Found: true, Path: "/usr/sbin/hostapd_cli"},
			"dnsmasq": {Found: true, Path: "/usr/sbin/dnsmasq"}, "tc": {Found: true, Path: "/usr/sbin/tc"},
			"nft": {Found: true, Path: "/usr/sbin/nft"}, "iw": {Found: true, Path: "/usr/sbin/iw"},
			"ip": {Found: true, Path: "/usr/sbin/ip"}, "nmcli": {Found: true, Path: "/usr/bin/nmcli"},
		},
		Services: map[string]string{"hostapd": "inactive", "dnsmasq": "inactive", "NetworkManager": "active"},
		Features: map[string]Feature{},
	}
	return normalizeCapabilities(caps, "wlan0", now)
}
