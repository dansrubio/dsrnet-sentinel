// modules/hotspot/monitor.go
// ConnectionMonitor: traffic sampling, per-device accounting, connection enforcement and event tracking.
// Used by HotspotService; depends on types.go, repo.go, repo interfaces, events and the standard library.
package hotspot

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// ConnectionMonitor observes counters/stations and enforces connection policies.
type ConnectionMonitor struct {
	repo     Repository
	os       OS
	counters CounterReader
	logger   *EventLogger
	now      NowFunc

	mu        sync.Mutex
	rates     map[string]rateReading
	connected map[string]bool
	rejected  map[string]bool
	lastUsage map[string]DeviceUsage
	raw       map[string]rawCounter
}

type rawCounter struct {
	rx, tx uint64
}

type rateReading struct {
	rx, tx uint64
	at     time.Time
	valid  bool
}

// NewConnectionMonitor creates a connection monitor.
func NewConnectionMonitor(repo Repository, osBackend OS, counters CounterReader, logger *EventLogger, now NowFunc) *ConnectionMonitor {
	if now == nil {
		now = time.Now
	}
	return &ConnectionMonitor{
		repo: repo, os: osBackend, counters: counters, logger: logger, now: now,
		rates: map[string]rateReading{}, connected: map[string]bool{},
		rejected: map[string]bool{}, lastUsage: map[string]DeviceUsage{},
		raw: map[string]rawCounter{},
	}
}

// Traffic reads interface counters and returns current download/upload bytes per second.
func (m *ConnectionMonitor) Traffic(ctx context.Context, adapter string) (TrafficSample, error) {
	s := TrafficSample{TS: m.now()}
	if m.counters == nil {
		return s, fmt.Errorf("%w: network counters unavailable", ErrNotSupported)
	}
	if adapter == "" {
		return s, fmt.Errorf("%w: no adapter selected", ErrUnavailable)
	}
	all, err := m.counters.Read(ctx)
	if err != nil {
		return s, err
	}
	c, ok := all[adapter]
	if !ok {
		return s, fmt.Errorf("%w: no counters for interface %s", ErrNotFound, adapter)
	}
	now := m.now()
	m.mu.Lock()
	prev := m.rates[adapter]
	cur := rateReading{rx: c.RxBytes, tx: c.TxBytes, at: now, valid: true}
	m.rates[adapter] = cur
	m.mu.Unlock()
	s.RxTotal, s.TxTotal = c.RxBytes, c.TxBytes
	if prev.valid {
		dt := now.Sub(prev.at).Seconds()
		if dt > 0 {
			if cur.rx >= prev.rx {
				s.DownloadBPS = float64(cur.rx-prev.rx) / dt
			}
			if cur.tx >= prev.tx {
				s.UploadBPS = float64(cur.tx-prev.tx) / dt
			}
		}
	}
	return s, nil
}

// Record persists one hotspot traffic sample and computes per-device deltas since the last call.
func (m *ConnectionMonitor) Record(ctx context.Context, sample TrafficSample, devices []Device) error {
	if m.repo == nil {
		return nil
	}
	if err := m.repo.AddTrafficSample(ctx, sample); err != nil {
		return err
	}
	usage, err := m.usageBaseline(ctx)
	if err != nil {
		return err
	}
	now := m.now()
	dayKey := now.Format("2006-01-02")
	monthKey := now.Format("2006-01")
	samples := make([]DeviceTrafficSample, 0, len(devices))
	for _, d := range devices {
		if !d.Connected {
			// Drop the baseline so a later reconnect seeds a fresh delta.
			m.mu.Lock()
			delete(m.raw, d.MAC)
			m.mu.Unlock()
			continue
		}
		u, seen := usage[d.MAC]
		if !seen {
			// First observation seeds the baseline; no byte delta can be attributed yet.
			u = DeviceUsage{MAC: d.MAC, DayKey: dayKey, MonthKey: monthKey}
		}
		if u.DayKey != dayKey {
			u.DayKey, u.DayDown, u.DayUp = dayKey, 0, 0
		}
		if u.MonthKey != monthKey {
			u.MonthKey, u.MonthDown, u.MonthUp = monthKey, 0, 0
		}
		m.mu.Lock()
		prevRaw, rawSeen := m.raw[d.MAC]
		m.raw[d.MAC] = rawCounter{rx: d.DownloadBytes, tx: d.UploadBytes}
		m.mu.Unlock()
		var deltaDown, deltaUp uint64
		if rawSeen {
			deltaDown = counterDelta(d.DownloadBytes, prevRaw.rx)
			deltaUp = counterDelta(d.UploadBytes, prevRaw.tx)
		}
		if deltaDown > 0 || deltaUp > 0 {
			u.TotalDown += deltaDown
			u.TotalUp += deltaUp
			u.DayDown += deltaDown
			u.DayUp += deltaUp
			u.MonthDown += deltaDown
			u.MonthUp += deltaUp
			samples = append(samples, DeviceTrafficSample{
				TS: sample.TS, MAC: d.MAC, DownBytes: deltaDown, UpBytes: deltaUp,
			})
		}
		u.UpdatedAt = now
		if err := m.repo.UpsertDeviceUsage(ctx, u); err != nil {
			return err
		}
		usage[d.MAC] = u
	}
	m.mu.Lock()
	m.lastUsage = usage
	m.mu.Unlock()
	if len(samples) > 0 {
		if err := m.repo.AddDeviceTraffic(ctx, samples); err != nil {
			return err
		}
	}
	return nil
}

func (m *ConnectionMonitor) usageBaseline(ctx context.Context) (map[string]DeviceUsage, error) {
	m.mu.Lock()
	if len(m.lastUsage) > 0 {
		cp := make(map[string]DeviceUsage, len(m.lastUsage))
		for k, v := range m.lastUsage {
			cp[k] = v
		}
		m.mu.Unlock()
		return cp, nil
	}
	m.mu.Unlock()
	usage, err := m.repo.ListDeviceUsage(ctx)
	if err != nil {
		return nil, err
	}
	if usage == nil {
		usage = map[string]DeviceUsage{}
	}
	m.mu.Lock()
	m.lastUsage = usage
	cp := make(map[string]DeviceUsage, len(usage))
	for k, v := range usage {
		cp[k] = v
	}
	m.mu.Unlock()
	return cp, nil
}

func counterDelta(current, previous uint64) uint64 {
	if current >= previous {
		return current - previous
	}
	return 0
}

func maxUint64(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}

// TrackChanges logs connection/disconnection/rejection events by comparing observed devices.
func (m *ConnectionMonitor) TrackChanges(ctx context.Context, devices []Device) {
	m.mu.Lock()
	prev := m.connected
	rej := m.rejected
	nowConnected := map[string]bool{}
	nowRejected := map[string]bool{}
	var events []Event
	for _, d := range devices {
		if d.Connected {
			nowConnected[d.MAC] = true
			if !prev[d.MAC] {
				events = append(events, Event{
					Type: EvDeviceConnected, DeviceMAC: d.MAC, DeviceName: d.Name,
					Message: "Dispositivo conectado",
					Details: fmt.Sprintf("ip=%s banda=%s", d.IP, d.Band),
				})
			}
			if !d.Authorized {
				nowRejected[d.MAC] = true
				if !rej[d.MAC] {
					events = append(events, Event{
						Type: EvConnectionRejected, Severity: "warning", DeviceMAC: d.MAC, DeviceName: d.Name,
						Message: "Conexión rechazada por la política de acceso",
						Details: "motivo=" + d.DenyReason,
					})
				}
			}
		}
	}
	for mac := range prev {
		if !nowConnected[mac] {
			events = append(events, Event{
				Type: EvDeviceDisconnected, DeviceMAC: mac,
				Message: "Dispositivo desconectado",
			})
		}
	}
	m.connected = nowConnected
	m.rejected = nowRejected
	m.mu.Unlock()
	if m.logger == nil {
		return
	}
	for _, e := range events {
		_ = m.logger.Log(ctx, e)
	}
}

// Enforce applies client limits, maximum connection time, idle timeout and unauthorized disconnection.
// It returns human-readable actions taken; OS errors are reported as action entries.
func (m *ConnectionMonitor) Enforce(ctx context.Context, cfg Config, devices []Device) []string {
	if m.os == nil {
		return nil
	}
	var actions []string
	connected := make([]Device, 0, len(devices))
	for _, d := range devices {
		if d.Connected {
			connected = append(connected, d)
		}
	}
	now := m.now()
	kick := func(d Device, reason string) {
		if err := m.os.Kick(ctx, cfg.Adapter, d.MAC); err != nil {
			actions = append(actions, fmt.Sprintf("No se pudo expulsar %s (%s): %v", d.MAC, reason, err))
			if m.logger != nil {
				_ = m.logger.Log(ctx, Event{
					Type: EvSystemError, Severity: "warning", DeviceMAC: d.MAC, DeviceName: d.Name,
					Message: "Fallo al expulsar dispositivo", Details: reason + ": " + err.Error(),
				})
			}
			return
		}
		actions = append(actions, fmt.Sprintf("Expulsado %s: %s", d.MAC, reason))
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{
				Type: EvDeviceKicked, Severity: "warning", DeviceMAC: d.MAC, DeviceName: d.Name,
				Message: "Dispositivo expulsado automáticamente", Details: reason,
			})
		}
	}
	if cfg.AutoDisconnectUnauth {
		for _, d := range connected {
			if !d.Authorized {
				kick(d, "dispositivo no autorizado ("+d.DenyReason+")")
			}
		}
	}
	if cfg.MaxConnectionMinutes > 0 {
		limit := time.Duration(cfg.MaxConnectionMinutes) * time.Minute
		for _, d := range connected {
			if !d.ConnectedSince.IsZero() && now.Sub(d.ConnectedSince) > limit {
				kick(d, "tiempo máximo de conexión alcanzado")
			}
		}
	}
	if cfg.IdleTimeoutMinutes > 0 {
		limitMS := int64(cfg.IdleTimeoutMinutes) * 60 * 1000
		for _, d := range connected {
			if d.InactiveMS > 0 && d.InactiveMS > limitMS {
				kick(d, "inactividad prolongada")
			}
		}
	}
	if cfg.MaxClients > 0 && len(connected) > cfg.MaxClients {
		// Keep the oldest clients and disconnect the newest ones.
		sort.SliceStable(connected, func(i, j int) bool {
			return connected[i].ConnectedSince.Before(connected[j].ConnectedSince)
		})
		excess := len(connected) - cfg.MaxClients
		for i := 0; i < excess && i < len(connected); i++ {
			kick(connected[len(connected)-1-i], "límite máximo de clientes alcanzado")
		}
	}
	return actions
}

// Reset clears in-memory tracking (used when the service stops).
func (m *ConnectionMonitor) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = map[string]bool{}
	m.rejected = map[string]bool{}
	m.rates = map[string]rateReading{}
	m.lastUsage = map[string]DeviceUsage{}
	m.raw = map[string]rawCounter{}
}
