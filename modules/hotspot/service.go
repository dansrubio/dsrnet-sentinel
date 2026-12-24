// modules/hotspot/service.go
// HotspotService wires every manager, runs one monitoring refresh and returns a UI snapshot.
// Used by the HostPOS WiFi GUI and integration tests; depends on all hotspot files and repo.go.
package hotspot

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Service bundles the hotspot managers and the periodic monitoring pipeline.
type Service struct {
	Repo       Repository
	OS         OS
	Caps       *HardwareCapabilityManager
	Events     *EventLogger
	Hotspot    *HotspotManager
	Whitelist  *WhitelistManager
	Blacklist  *BlacklistManager
	Access     *AccessControlManager
	Devices    *DeviceManager
	Monitor    *ConnectionMonitor
	Bandwidth  *BandwidthManager
	DHCP       *DHCPManager
	Statistics *StatisticsManager
	Security   *SecurityManager
	Radio      *WifiRadioManager

	now NowFunc

	mu             sync.Mutex
	lastCapsDetect time.Time
	lastEnforce    time.Time
	devRates       map[string]deviceRate
	quotaSeen      bool
}

type deviceRate struct {
	rx, tx uint64
	at     time.Time
	valid  bool
}

// Snapshot is the complete state rendered by the HotPOS WiFi GUI after a refresh.
type Snapshot struct {
	Config          Config                 `json:"config"`
	Caps            Capabilities           `json:"caps"`
	Status          RuntimeStatus          `json:"status"`
	Devices         []Device               `json:"devices"`
	Usage           map[string]DeviceUsage `json:"usage"`
	Validation      ValidationResult       `json:"validation"`
	ApplyValidation ValidationResult       `json:"apply_validation"`
	LastError       string                 `json:"last_error,omitempty"`
	Err             string                 `json:"err,omitempty"`
	Actions         []string               `json:"actions,omitempty"`
	QuotaExceeded   bool                   `json:"quota_exceeded"`
	QuotaUsedGiB    float64                `json:"quota_used_gib"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

// NewService constructs the complete hotspot service with real persistence and OS backends.
func NewService(repo Repository, osBackend OS, counters CounterReader, now NowFunc) *Service {
	if now == nil {
		now = time.Now
	}
	events := NewEventLogger(repo, now)
	caps := NewHardwareCapabilityManager(osBackend, now)
	sec := NewSecurityManager()
	s := &Service{
		Repo: repo, OS: osBackend, Caps: caps, Events: events,
		Security: sec, Radio: NewWifiRadioManager(), now: now,
		devRates: map[string]deviceRate{},
	}
	s.Hotspot = NewHotspotManager(repo, osBackend, caps, events, sec, now)
	s.Whitelist = NewWhitelistManager(repo, events)
	s.Blacklist = NewBlacklistManager(repo, events)
	s.Access = NewAccessControlManager(repo, events)
	s.Devices = NewDeviceManager(repo, osBackend, events, now)
	s.Monitor = NewConnectionMonitor(repo, osBackend, counters, events, now)
	s.Bandwidth = NewBandwidthManager(repo, osBackend, caps, events, now)
	s.DHCP = NewDHCPManager(repo, osBackend, caps, events)
	s.Statistics = NewStatisticsManager(repo, events, now)
	return s
}

// Initialize detects capabilities, loads or creates the initial persistent configuration
// and prunes obsolete statistics. It is safe to call once at module startup.
func (s *Service) Initialize(ctx context.Context) error {
	defaults := s.Hotspot.DefaultConfig(ctx)
	cfg, ok, err := s.Repo.LoadConfig(ctx)
	if err != nil {
		return err
	}
	if !ok {
		cfg = defaults
		if err := s.Repo.SaveConfig(ctx, cfg); err != nil {
			return err
		}
	} else {
		cleanupConfig(&cfg)
		if cfg.Adapter == "" && defaults.Adapter != "" {
			cfg.Adapter = defaults.Adapter
			if err := s.Repo.SaveConfig(ctx, cfg); err != nil {
				return err
			}
		}
	}
	if c, err := s.Caps.Detect(ctx, cfg); err == nil {
		if c.SelectedAdapter != cfg.Adapter && cfg.Adapter == "" {
			cfg.Adapter = c.SelectedAdapter
			_ = s.Repo.SaveConfig(ctx, cfg)
		}
	}
	s.mu.Lock()
	s.lastCapsDetect = s.now()
	s.mu.Unlock()
	_ = s.Statistics.Prune(ctx)
	return nil
}

// DetectHardware forces a fresh hardware/service detection without restarting the GUI.
func (s *Service) DetectHardware(ctx context.Context) (Capabilities, error) {
	cfg, _, err := s.Hotspot.LoadConfig(ctx)
	if err != nil {
		return Capabilities{}, err
	}
	c, err := s.Caps.Detect(ctx, cfg)
	if err != nil {
		_ = s.Events.Log(ctx, Event{Type: EvSystemError, Severity: "error", Message: "Fallo en la detección de hardware", Details: err.Error()})
		return c, err
	}
	s.mu.Lock()
	s.lastCapsDetect = s.now()
	s.mu.Unlock()
	if cfg.Adapter != "" {
		if _, exists := c.AdapterByName(cfg.Adapter); !exists {
			_ = s.Events.Log(ctx, Event{
				Type: EvSystemError, Severity: "warning",
				Message: "El adaptador configurado ya no está disponible",
				Details: "adaptador=" + cfg.Adapter,
			})
		}
	}
	return c, nil
}

// CurrentConfig loads the persisted configuration.
func (s *Service) CurrentConfig(ctx context.Context) (Config, error) {
	cfg, ok, err := s.Repo.LoadConfig(ctx)
	if err != nil {
		return Config{}, err
	}
	if !ok {
		return s.Hotspot.DefaultConfig(ctx), nil
	}
	cleanupConfig(&cfg)
	return cfg, nil
}

// Refresh runs one complete monitoring cycle: capability refresh, status observation,
// station collection, traffic sampling, device accounting, policy enforcement and quota control.
func (s *Service) Refresh(ctx context.Context) Snapshot {
	now := s.now()
	snap := Snapshot{UpdatedAt: now, Usage: map[string]DeviceUsage{}}
	cfg, ok, err := s.Repo.LoadConfig(ctx)
	if err != nil {
		snap.Err = err.Error()
		snap.UpdatedAt = now
		return snap
	}
	if !ok {
		cfg = s.Hotspot.DefaultConfig(ctx)
	}
	cleanupConfig(&cfg)
	snap.Config = cfg

	// Periodic automatic capability detection (adapter hotplug / driver changes).
	needDetect := false
	s.mu.Lock()
	if s.lastCapsDetect.IsZero() || now.Sub(s.lastCapsDetect) >= 15*time.Second {
		needDetect = true
	}
	s.mu.Unlock()
	if needDetect || !capHasData(s.Caps) {
		if c, err := s.Caps.Detect(ctx, cfg); err == nil {
			s.mu.Lock()
			s.lastCapsDetect = now
			s.mu.Unlock()
			_ = c
		} else {
			snap.Err = "detección de hardware: " + err.Error()
		}
	}
	caps, _ := s.Caps.Get()
	snap.Caps = caps
	snap.Validation = ValidateConfig(cfg, caps, false)
	snap.ApplyValidation = s.Hotspot.ValidateForApply(ctx, cfg)

	st, err := s.Hotspot.Observe(ctx, cfg)
	if err != nil {
		st.Running = false
		if st.LastError == "" {
			st.LastError = err.Error()
		}
		if snap.Err != "" {
			snap.Err += "; "
		}
		snap.Err += "estado: " + err.Error()
	}
	if st.LastError == "" {
		st.LastError = s.Hotspot.LastError()
	}
	snap.Status = st

	var stations []Station
	if st.Running {
		stations, err = s.OS.Stations(ctx, cfg.Adapter, cfg)
		if err != nil {
			if snap.Err != "" {
				snap.Err += "; "
			}
			snap.Err += "estaciones: " + err.Error()
		}
	}
	devices, err := s.Devices.Enrich(ctx, cfg, stations)
	if err != nil {
		snap.Err = joinErr(snap.Err, "dispositivos: "+err.Error())
	}
	if st.Running {
		s.computeDeviceRates(devices, now)
	}
	snap.Devices = devices
	connected := 0
	for _, d := range devices {
		if d.Connected {
			connected++
		}
	}

	if st.Running {
		sample, terr := s.Monitor.Traffic(ctx, cfg.Adapter)
		if terr != nil {
			snap.Err = joinErr(snap.Err, "tráfico: "+terr.Error())
		}
		sample.TS = now
		sample.Connected = connected
		sample.Running = true
		if err := s.Monitor.Record(ctx, sample, devices); err != nil {
			snap.Err = joinErr(snap.Err, "registro de tráfico: "+err.Error())
		}
		s.Monitor.TrackChanges(ctx, devices)
		s.quotaControl(ctx, cfg, &snap)
		s.enforceControl(ctx, cfg, devices, now, &snap)
	} else {
		s.Monitor.TrackChanges(ctx, devices)
		s.resetDeviceRates()
		// Restore Internet access state if the hotspot was stopped while quota blocked.
		if s.Hotspot.QuotaBlocked() {
			s.Hotspot.SetQuotaBlocked(false)
		}
	}
	if usage, err := s.Repo.ListDeviceUsage(ctx); err == nil {
		snap.Usage = usage
	}
	if snap.LastError == "" {
		snap.LastError = st.LastError
		if snap.LastError == "" {
			snap.LastError = s.Hotspot.LastError()
		}
	}
	return snap
}

func capHasData(c *HardwareCapabilityManager) bool {
	_, ok := c.Get()
	return ok
}

func joinErr(existing, add string) string {
	if existing == "" {
		return add
	}
	return existing + "; " + add
}

func (s *Service) computeDeviceRates(devices []Device, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := map[string]bool{}
	for i := range devices {
		d := &devices[i]
		if !d.Connected {
			continue
		}
		active[d.MAC] = true
		prev, ok := s.devRates[d.MAC]
		cur := deviceRate{rx: d.DownloadBytes, tx: d.UploadBytes, at: now, valid: true}
		if ok && prev.valid {
			dt := now.Sub(prev.at).Seconds()
			if dt > 0 {
				if cur.rx >= prev.rx {
					d.DownloadBPS = float64(cur.rx-prev.rx) / dt
				}
				if cur.tx >= prev.tx {
					d.UploadBPS = float64(cur.tx-prev.tx) / dt
				}
			}
		}
		s.devRates[d.MAC] = cur
	}
	for mac := range s.devRates {
		if !active[mac] {
			delete(s.devRates, mac)
		}
	}
}

func (s *Service) resetDeviceRates() {
	s.mu.Lock()
	s.devRates = map[string]deviceRate{}
	s.mu.Unlock()
}

func (s *Service) enforceControl(ctx context.Context, cfg Config, devices []Device, now time.Time, snap *Snapshot) {
	s.mu.Lock()
	due := s.lastEnforce.IsZero() || now.Sub(s.lastEnforce) >= 5*time.Second
	if due {
		s.lastEnforce = now
	}
	s.mu.Unlock()
	if !due {
		return
	}
	actions := s.Monitor.Enforce(ctx, cfg, devices)
	if len(actions) > 0 {
		snap.Actions = append(snap.Actions, actions...)
	}
}

func (s *Service) quotaControl(ctx context.Context, cfg Config, snap *Snapshot) {
	bw := cfg.Bandwidth
	if !bw.Enabled || bw.GlobalQuotaGiB <= 0 {
		if s.Hotspot.QuotaBlocked() {
			if err := s.OS.ApplyInternetAccess(ctx, cfg.Adapter, cfg.AllowInternet, cfg.LocalOnly); err != nil {
				snap.Err = joinErr(snap.Err, "cuota: "+err.Error())
				return
			}
			s.Hotspot.SetQuotaBlocked(false)
			_ = s.Events.Log(ctx, Event{Type: EvSettingsChanged, Message: "Cuota de tráfico desactivada: acceso a Internet restaurado"})
		}
		return
	}
	exceeded, usedGiB, err := s.Bandwidth.QuotaStatus(ctx, bw)
	if err != nil {
		snap.Err = joinErr(snap.Err, "cuota: "+err.Error())
		return
	}
	snap.QuotaExceeded = exceeded
	snap.QuotaUsedGiB = usedGiB
	wasBlocked := s.Hotspot.QuotaBlocked()
	if exceeded && !wasBlocked {
		if err := s.OS.ApplyInternetAccess(ctx, cfg.Adapter, false, cfg.LocalOnly); err != nil {
			snap.Err = joinErr(snap.Err, "cuota: "+err.Error())
			_ = s.Events.Log(ctx, Event{Type: EvSystemError, Severity: "error", Message: "No se pudo bloquear Internet al superar la cuota global", Details: err.Error()})
			return
		}
		s.Hotspot.SetQuotaBlocked(true)
		_ = s.Events.Log(ctx, Event{
			Type: EvSystemError, Severity: "warning",
			Message: fmt.Sprintf("Cuota global de tráfico superada (%.2f GiB de %d GiB): Internet bloqueado", usedGiB, bw.GlobalQuotaGiB),
		})
	} else if !exceeded && wasBlocked {
		if err := s.OS.ApplyInternetAccess(ctx, cfg.Adapter, cfg.AllowInternet, cfg.LocalOnly); err != nil {
			snap.Err = joinErr(snap.Err, "cuota: "+err.Error())
			return
		}
		s.Hotspot.SetQuotaBlocked(false)
		_ = s.Events.Log(ctx, Event{Type: EvSystemError, Severity: "warning", Message: "Cuota global de nuevo dentro del límite: acceso a Internet restaurado"})
	}
}
