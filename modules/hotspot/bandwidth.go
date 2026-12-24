// modules/hotspot/bandwidth.go
// BandwidthManager: global/per-device limits, presets, tc enforcement and quota checks.
// Used by HotspotService and the GUI; depends on types.go, validation.go, repo.go and events.
package hotspot

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// BandwidthManager configures and applies traffic shaping limits.
type BandwidthManager struct {
	repo   Repository
	os     OS
	caps   *HardwareCapabilityManager
	logger *EventLogger
	now    NowFunc
}

// NewBandwidthManager creates a bandwidth manager.
func NewBandwidthManager(repo Repository, osBackend OS, caps *HardwareCapabilityManager, logger *EventLogger, now NowFunc) *BandwidthManager {
	if now == nil {
		now = time.Now
	}
	return &BandwidthManager{repo: repo, os: osBackend, caps: caps, logger: logger, now: now}
}

// Feature reports whether traffic shaping can be applied on this system.
func (m *BandwidthManager) Feature() Feature {
	if m.caps == nil {
		return Feature{State: StateUnavailable, Detail: "capacidades no detectadas"}
	}
	c, ok := m.caps.Get()
	if !ok {
		return Feature{State: StateUnavailable, Detail: "capacidades no detectadas"}
	}
	return c.Feature(FeatBandwidthLimit)
}

// Save validates and persists the bandwidth section into cfg.
func (m *BandwidthManager) Save(ctx context.Context, cfg *Config, bw BandwidthConfig) (ValidationResult, error) {
	if bw.Limits == nil {
		bw.Limits = map[string]DeviceLimit{}
	}
	res := ValidateBandwidth(bw)
	if !res.OK() {
		return res, fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
	}
	cfg.Bandwidth = bw
	if err := m.repo.SaveConfig(ctx, *cfg); err != nil {
		return res, err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvBandwidthChanged, Message: "Límites de velocidad actualizados"})
	}
	return res, nil
}

// ProfileLimit fills a limit from a preset, preserving MAC and custom values.
func ProfileLimit(limit DeviceLimit, profile string) DeviceLimit {
	preset, ok := Profiles[profile]
	if !ok {
		return limit
	}
	preset.MAC = limit.MAC
	preset.Profile = profile
	return preset
}

// SaveLimit stores a per-device limit. Profile "none" removes it.
func (m *BandwidthManager) SaveLimit(ctx context.Context, cfg *Config, limit DeviceLimit) (ValidationResult, error) {
	mac, err := NormalizeMAC(limit.MAC)
	if err != nil {
		return ValidationResult{Errors: []string{err.Error()}}, err
	}
	limit.MAC = mac
	if cfg.Bandwidth.Limits == nil {
		cfg.Bandwidth.Limits = map[string]DeviceLimit{}
	}
	switch limit.Profile {
	case ProfileNone, "":
		delete(cfg.Bandwidth.Limits, mac)
	case ProfileLow, ProfileNormal, ProfileHigh:
		limit = ProfileLimit(limit, limit.Profile)
		cfg.Bandwidth.Limits[mac] = limit
	case ProfileCustom:
		cfg.Bandwidth.Limits[mac] = limit
	default:
		err := fmt.Errorf("%w: perfil desconocido %q", ErrInvalid, limit.Profile)
		return ValidationResult{Errors: []string{err.Error()}}, err
	}
	return m.Save(ctx, cfg, cfg.Bandwidth)
}

// DeleteLimit removes the per-device limit of a MAC.
func (m *BandwidthManager) DeleteLimit(ctx context.Context, cfg *Config, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	delete(cfg.Bandwidth.Limits, norm)
	_, err = m.Save(ctx, cfg, cfg.Bandwidth)
	return err
}

// Apply installs or clears tc shaping rules for the hotspot adapter.
func (m *BandwidthManager) Apply(ctx context.Context, cfg Config) error {
	feat := m.Feature()
	if err := ErrorForFeature(feat); err != nil {
		return err
	}
	if m.os == nil {
		return fmt.Errorf("%w: no OS backend", ErrNotSupported)
	}
	var err error
	if !cfg.Bandwidth.Enabled {
		err = m.os.ClearBandwidth(ctx, cfg.Adapter)
	} else {
		res := ValidateBandwidth(cfg.Bandwidth)
		if !res.OK() {
			return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
		}
		err = m.os.ApplyBandwidth(ctx, cfg.Adapter, cfg.Bandwidth)
	}
	if err != nil {
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{Type: EvSystemError, Severity: "error", Message: "No se pudieron aplicar límites de velocidad", Details: err.Error()})
		}
		return err
	}
	if m.logger != nil {
		state := "aplicados"
		if !cfg.Bandwidth.Enabled {
			state = "retirados"
		}
		_ = m.logger.Log(ctx, Event{Type: EvBandwidthChanged, Message: "Límites de velocidad " + state})
	}
	return nil
}

// QuotaStatus returns whether the monthly global quota is exceeded and the GiB consumed.
func (m *BandwidthManager) QuotaStatus(ctx context.Context, bw BandwidthConfig) (bool, float64, error) {
	if bw.GlobalQuotaGiB <= 0 || m.repo == nil {
		return false, 0, nil
	}
	usage, err := m.repo.ListDeviceUsage(ctx)
	if err != nil {
		return false, 0, err
	}
	monthKey := m.now().Format("2006-01")
	var bytes uint64
	for _, u := range usage {
		if u.MonthKey == monthKey {
			bytes += u.MonthDown + u.MonthUp
		}
	}
	usedGiB := float64(bytes) / float64(1<<30)
	return usedGiB >= float64(bw.GlobalQuotaGiB), usedGiB, nil
}

// LimitsWithUsage merges configured per-device limits with current day/month usage.
func LimitsWithUsage(cfg BandwidthConfig, usage map[string]DeviceUsage) []DeviceLimitView {
	limits := make([]DeviceLimit, 0, len(cfg.Limits))
	for _, l := range cfg.Limits {
		limits = append(limits, l)
	}
	sort.Slice(limits, func(i, j int) bool { return limits[i].MAC < limits[j].MAC })
	out := make([]DeviceLimitView, 0, len(limits))
	for _, l := range limits {
		u := usage[l.MAC]
		out = append(out, DeviceLimitView{Limit: l, TodayMiB: float64(u.DayDown+u.DayUp) / (1 << 20), MonthMiB: float64(u.MonthDown+u.MonthUp) / (1 << 20)})
	}
	return out
}

// DeviceLimitView combines a configured limit with current usage.
type DeviceLimitView struct {
	Limit    DeviceLimit `json:"limit"`
	TodayMiB float64     `json:"today_mib"`
	MonthMiB float64     `json:"month_mib"`
}

// FormatKbps renders a kbit/s value using Mbit/s when large.
func FormatKbps(kbps int) string {
	if kbps <= 0 {
		return "Sin límite"
	}
	if kbps >= 1000 {
		return fmt.Sprintf("%.1f Mbit/s", float64(kbps)/1000)
	}
	return fmt.Sprintf("%d kbit/s", kbps)
}
