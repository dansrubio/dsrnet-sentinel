// modules/devices/sampler.go
// LAN sampler that turns ARP scans into device_present/device_count metrics and events.
// Used by the daemon; depends on modules/domain and modules/platform (interfaces only).

package devices

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// Source of every metric and event of this package, and the metric names.
const (
	sourceLAN        = "lan"
	metricPresent    = "device_present"
	metricCount      = "device_count"
	eventAppeared    = "device_appeared"
	eventDisappeared = "device_disappeared"
)

// hostnameTimeout bounds one reverse DNS lookup.
const hostnameTimeout = 500 * time.Millisecond

// modelRefreshScans is how often, in scans, LAN model metadata is refreshed.
const modelRefreshScans = 6

// Sampler scans the LAN and reports which devices are present.
//
// It keeps the previous scan, so it is stateful and not safe for concurrent
// calls to Sample; call it from one goroutine, such as the daemon loop. It
// does not log: the caller decides what to do with errors.
type Sampler struct {
	scanner        platform.ARPScanner
	deviceInfo     platform.DeviceInfoDiscoverer
	iface          string
	resolveHosts   bool
	resolveVendors bool
	now            func() time.Time
	prev           map[string]domain.Device
	prevOrder      []string
	models         map[string]string
	scanCount      uint64
	firstScan      bool
}

// Option configures a Sampler.
type Option func(*Sampler)

// WithIface restricts scans to one interface (all interfaces when empty).
func WithIface(iface string) Option {
	return func(s *Sampler) { s.iface = iface }
}

// WithResolveHostnames enables reverse DNS lookups for device hostnames.
func WithResolveHostnames(enabled bool) Option {
	return func(s *Sampler) { s.resolveHosts = enabled }
}

// WithResolveVendors keeps the vendor reported by the scanner. When false
// (the default), the vendor label is always empty.
func WithResolveVendors(enabled bool) Option {
	return func(s *Sampler) { s.resolveVendors = enabled }
}

// WithDeviceInfo enables looking up model metadata advertised on the LAN.
// Lookups are best-effort: errors and timeouts leave the model empty.
func WithDeviceInfo(discoverer platform.DeviceInfoDiscoverer) Option {
	return func(s *Sampler) { s.deviceInfo = discoverer }
}

// WithClock replaces time.Now, which makes scans deterministic in tests.
func WithClock(now func() time.Time) Option {
	return func(s *Sampler) {
		if now != nil {
			s.now = now
		}
	}
}

// NewSampler returns a Sampler that scans through scanner.
func NewSampler(scanner platform.ARPScanner, opts ...Option) *Sampler {
	s := &Sampler{
		scanner:   scanner,
		now:       time.Now,
		prev:      make(map[string]domain.Device),
		models:    make(map[string]string),
		firstScan: true,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Sample scans once and returns the metrics and events of this scan.
//
// Every present device yields device_present=1 and one device_count metric
// follows (label "iface", or "all" when no interface was chosen), all with
// Source "lan". From the second scan on, new devices also yield a
// device_appeared event and vanished ones a device_disappeared event plus
// device_present=0. The first scan never emits events: there is nothing to
// compare with, and a restart must not alert for every known device.
//
// If the scanner fails, Sample returns the error unwrapped and keeps the
// previous scan. The same happens, wrapped, if an event cannot be built.
func (s *Sampler) Sample(ctx context.Context) ([]domain.Metric, []domain.Event, error) {
	if s.scanner == nil {
		return nil, nil, errors.New("devices: nil ARPScanner")
	}
	scanned, err := s.scanner.Scan(ctx, s.iface)
	if err != nil {
		return nil, nil, err
	}
	now := s.now().UTC()
	s.scanCount++
	if s.deviceInfo != nil && (s.scanCount == 1 || s.scanCount%modelRefreshScans == 0) {
		s.refreshModels(ctx, scanned)
	}
	current := s.prepare(ctx, scanned, now)

	var metrics []domain.Metric
	var events []domain.Event
	for _, d := range current {
		metrics = append(metrics, presentMetric(now, d, 1))
	}
	countIface := s.iface
	if countIface == "" {
		countIface = "all"
	}
	metrics = append(metrics, domain.Metric{
		Timestamp: now,
		Source:    sourceLAN,
		Metric:    metricCount,
		Labels:    domain.Labels{"iface": countIface},
		Value:     float64(len(current)),
	})

	if s.firstScan {
		s.remember(current)
		s.firstScan = false
		return metrics, nil, nil
	}

	prevSlice := make([]domain.Device, 0, len(s.prevOrder))
	for _, key := range s.prevOrder {
		prevSlice = append(prevSlice, s.prev[key])
	}
	diff := DiffDevices(prevSlice, current)
	for _, d := range diff.Appeared {
		ev, err := domain.NewEvent(eventAppeared, domain.SeverityInfo, now,
			labelsOf(d),
			map[string]any{"mac": d.MAC, "ip": d.IP, "iface": d.Iface})
		if err != nil {
			return nil, nil, fmt.Errorf("devices: build appeared event: %w", err)
		}
		events = append(events, ev)
	}
	for _, d := range diff.Disappeared {
		ev, err := domain.NewEvent(eventDisappeared, domain.SeverityInfo, now,
			domain.Labels{"mac": d.MAC, "ip": d.IP, "iface": d.Iface},
			map[string]any{"mac": d.MAC, "ip": d.IP})
		if err != nil {
			return nil, nil, fmt.Errorf("devices: build disappeared event: %w", err)
		}
		events = append(events, ev)
		metrics = append(metrics, presentMetric(now, d, 0))
	}

	s.remember(current)
	return metrics, events, nil
}

// prepare normalizes one scan: canonical MACs, presence timestamps and, only
// when enabled, vendors and reverse DNS hostnames. The order is preserved.
func (s *Sampler) prepare(ctx context.Context, scanned []domain.Device, now time.Time) []domain.Device {
	out := make([]domain.Device, 0, len(scanned))
	for _, d := range scanned {
		if hw, err := ParseMAC(d.MAC); err == nil {
			d.MAC = hw.String()
		}
		key := macKey(d.MAC)
		if prev, ok := s.prev[key]; ok {
			d.FirstSeen = prev.FirstSeen
		}
		if d.FirstSeen.IsZero() {
			d.FirstSeen = now
		}
		d.LastSeen = now
		d.Present = true
		if d.Iface == "" {
			d.Iface = s.iface
		}
		if !s.resolveVendors {
			d.Vendor = ""
		}
		if s.resolveHosts && d.Hostname == "" {
			d.Hostname = lookupHostname(ctx, d.IP)
		}
		if model := s.models[macKey(d.MAC)]; model != "" {
			d.Model = model
		}
		out = append(out, d)
	}
	return dedupByMAC(out)
}

// refreshModels asks the discoverer about the scanned IPs and caches each
// model by MAC. Failures are ignored: model data is optional metadata.
func (s *Sampler) refreshModels(ctx context.Context, scanned []domain.Device) {
	ips := make([]string, 0, len(scanned))
	for _, d := range scanned {
		if d.IP != "" {
			ips = append(ips, d.IP)
		}
	}
	if len(ips) == 0 {
		return
	}
	discovered, err := s.deviceInfo.Discover(ctx, ips)
	if err != nil {
		return
	}
	for _, d := range scanned {
		info, ok := discovered[d.IP]
		if !ok || info.Model == "" || d.MAC == "" {
			continue
		}
		mac := d.MAC
		if hw, err := ParseMAC(mac); err == nil {
			mac = hw.String()
		}
		s.models[macKey(mac)] = info.Model
	}
}

// lookupHostname resolves one IP with a short timeout; failures give "".
func lookupHostname(ctx context.Context, ip string) string {
	lookupCtx, cancel := context.WithTimeout(ctx, hostnameTimeout)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(lookupCtx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}

// remember replaces the previous scan with current, keyed by MAC.
func (s *Sampler) remember(current []domain.Device) {
	next := make(map[string]domain.Device, len(current))
	order := make([]string, 0, len(current))
	for _, d := range current {
		key := macKey(d.MAC)
		if _, seen := next[key]; !seen {
			order = append(order, key)
		}
		next[key] = d
	}
	s.prev, s.prevOrder = next, order
}

// labelsOf returns every device label, empty strings included.
func labelsOf(d domain.Device) domain.Labels {
	return domain.Labels{
		"mac": d.MAC, "ip": d.IP, "iface": d.Iface,
		"hostname": d.Hostname, "vendor": d.Vendor, "model": d.Model,
	}
}

// presentMetric builds one device_present metric of a device.
func presentMetric(now time.Time, d domain.Device, value float64) domain.Metric {
	return domain.Metric{
		Timestamp: now,
		Source:    sourceLAN,
		Metric:    metricPresent,
		Labels:    labelsOf(d),
		Value:     value,
	}
}
