// modules/hotspot/devices.go
// DeviceManager: device enrichment, labels, filtering, ping and identity hints.
// Used by the GUI and HotspotService; depends on types.go, repo.go, events.go and domain.
package hotspot

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// DeviceManager turns raw hotspot stations into UI devices and owns labels/ping.
type DeviceManager struct {
	repo   Repository
	os     OS
	logger *EventLogger
	now    NowFunc
}

// NewDeviceManager creates a device manager.
func NewDeviceManager(repo Repository, osBackend OS, logger *EventLogger, now NowFunc) *DeviceManager {
	if now == nil {
		now = time.Now
	}
	return &DeviceManager{repo: repo, os: osBackend, logger: logger, now: now}
}

// Enrich builds devices from stations applying whitelist/blacklist priority and labels.
func (m *DeviceManager) Enrich(ctx context.Context, cfg Config, stations []Station) ([]Device, error) {
	labels, err := m.repo.ListLabels(ctx)
	if err != nil {
		return nil, err
	}
	white, err := m.repo.ListWhitelist(ctx)
	if err != nil {
		return nil, err
	}
	black, err := m.repo.ListBlacklist(ctx, false)
	if err != nil {
		return nil, err
	}
	usage, err := m.repo.ListDeviceUsage(ctx)
	if err != nil {
		return nil, err
	}
	whiteSet := map[string]bool{}
	for _, w := range white {
		whiteSet[w.MAC] = true
	}
	blackSet := map[string]bool{}
	blackEntries := map[string]BlacklistEntry{}
	for _, b := range black {
		if b.Active {
			blackSet[b.MAC] = true
			blackEntries[b.MAC] = b
		}
	}
	now := m.now()
	seen := map[string]bool{}
	out := make([]Device, 0, len(stations))
	for _, st := range stations {
		mac, err := NormalizeMAC(st.MAC)
		if err != nil || seen[mac] {
			continue
		}
		seen[mac] = true
		d := m.buildDevice(ctx, st, mac, labels, whiteSet, blackSet, cfg.WhitelistOn, usage[mac], now)
		out = append(out, d)
	}
	// Include known blocked devices that are not currently connected in the list history.
	for mac := range blackSet {
		if seen[mac] {
			continue
		}
		d := Device{
			MAC: mac, Label: labels[mac], Blocked: true, Authorized: false,
			DenyReason: ReasonBlacklisted, Connected: false, Source: "blacklist",
			LastSeen: usage[mac].UpdatedAt, TodayBytes: usage[mac].DayDown + usage[mac].DayUp,
			MonthBytes:    usage[mac].MonthDown + usage[mac].MonthUp,
			DownloadBytes: usage[mac].TotalDown, UploadBytes: usage[mac].TotalUp,
			TotalBytes: usage[mac].TotalDown + usage[mac].TotalUp,
		}
		if blk, ok := blackEntries[mac]; ok {
			d.Name = blk.Name
			if d.Label == "" {
				d.Label = blk.Label
			}
		}
		out = append(out, d)
	}
	out = append(out, m.knownDevices(ctx, seen, labels, whiteSet, blackSet, cfg.WhitelistOn, usage)...)
	sort.Slice(out, func(i, j int) bool { return deviceKey(out[i]) < deviceKey(out[j]) })
	return out, nil
}

func deviceKey(d Device) string {
	if d.Name != "" {
		return strings.ToLower(d.Name) + d.MAC
	}
	return d.MAC
}

// knownDevices adds previously seen persistent devices (usage or whitelist) not currently connected.
func (m *DeviceManager) knownDevices(ctx context.Context, seen map[string]bool, labels map[string]string,
	whiteSet, blackSet map[string]bool, whitelistOn bool, usage map[string]DeviceUsage) []Device {
	var out []Device
	add := func(mac string, extra func(*Device)) {
		if seen[mac] {
			return
		}
		seen[mac] = true
		d := Device{MAC: mac, Source: "history", Label: labels[mac]}
		u := usage[mac]
		d.TotalBytes = u.TotalDown + u.TotalUp
		d.DownloadBytes, d.UploadBytes = u.TotalDown, u.TotalUp
		d.TodayBytes, d.MonthBytes = u.DayDown+u.DayUp, u.MonthDown+u.MonthUp
		d.LastSeen = u.UpdatedAt
		d.Blocked = blackSet[mac]
		d.Whitelisted = whiteSet[mac]
		if d.Blocked {
			d.Authorized = false
			d.DenyReason = ReasonBlacklisted
		} else if whitelistOn {
			d.Authorized = whiteSet[mac]
			if !d.Authorized {
				d.DenyReason = ReasonNotWhitelisted
			}
		} else {
			d.Authorized = true
		}
		if extra != nil {
			extra(&d)
		}
		out = append(out, d)
	}
	for mac := range usage {
		add(mac, nil)
	}
	for mac := range whiteSet {
		add(mac, nil)
	}
	return out
}

func (m *DeviceManager) buildDevice(ctx context.Context, st Station, mac string, labels map[string]string,
	whiteSet, blackSet map[string]bool, whitelistOn bool, u DeviceUsage, now time.Time) Device {
	d := Device{
		MAC: mac, IP: strings.TrimSpace(st.IP), Hostname: strings.TrimSpace(st.Hostname),
		Label: labels[mac], Connected: true, FirstSeen: now, LastSeen: now, Source: "hotspot",
		HasSignal: st.HasSignal, SignalDBM: st.SignalDBM, InactiveMS: st.InactiveMS,
		Band: st.Band, FrequencyMHz: st.FrequencyMHz, Channel: st.Channel,
		TotalBytes: u.TotalDown + u.TotalUp, DownloadBytes: st.RxBytes, UploadBytes: st.TxBytes,
		TodayBytes: u.DayDown + u.DayUp, MonthBytes: u.MonthDown + u.MonthUp,
	}
	if d.Band == "" && st.FrequencyMHz > 0 {
		d.Band = BandForFrequency(st.FrequencyMHz)
	}
	if d.Channel == 0 && st.FrequencyMHz > 0 {
		d.Channel = ChannelForFrequency(st.FrequencyMHz)
	}
	if d.HasSignal {
		d.SignalQuality = SignalQuality(d.SignalDBM)
	}
	if st.ConnectedMS > 0 {
		d.ConnectedSince = now.Add(-time.Duration(st.ConnectedMS) * time.Millisecond)
		d.FirstSeen = d.ConnectedSince
	}
	if st.Name != "" {
		d.Name = st.Name
	}
	if m.os != nil {
		if v := strings.TrimSpace(m.os.Vendor(ctx, mac)); v != "" {
			d.Vendor = v
		}
	}
	if d.Name == "" {
		switch {
		case d.Hostname != "":
			d.Name = d.Hostname
		case d.Vendor != "":
			d.Name = d.Vendor
		default:
			d.Name = "Dispositivo " + mac[len(mac)-5:]
		}
	}
	d.OSType = InferOSType(d.Hostname, d.Vendor)
	d.Whitelisted = whiteSet[mac]
	d.Blocked = blackSet[mac]
	switch {
	case d.Blocked:
		d.Authorized = false
		d.DenyReason = ReasonBlacklisted
	case whitelistOn && !d.Whitelisted:
		d.Authorized = false
		d.DenyReason = ReasonNotWhitelisted
	default:
		d.Authorized = true
	}
	return d
}

// InferOSType returns a conservative device type hint derived from hostname/vendor only.
func InferOSType(hostname, vendor string) string {
	h := strings.ToLower(hostname)
	switch {
	case strings.Contains(h, "iphone"):
		return "iPhone (iOS)"
	case strings.Contains(h, "ipad"):
		return "iPad (iPadOS)"
	case strings.Contains(h, "android"):
		return "Android (hostname)"
	case strings.Contains(h, "windows"):
		return "Windows (hostname)"
	case strings.Contains(h, "macbook"), strings.Contains(h, "imac"):
		return "macOS (hostname)"
	case strings.Contains(h, "linux"), strings.Contains(h, "ubuntu"), strings.Contains(h, "fedora"):
		return "Linux (hostname)"
	case strings.Contains(strings.ToLower(vendor), "apple"):
		return "Apple (fabricante)"
	case strings.Contains(strings.ToLower(vendor), "samsung"):
		return "Samsung (fabricante)"
	}
	return ""
}

// Labels returns all persistent labels.
func (m *DeviceManager) Labels(ctx context.Context) (map[string]string, error) {
	return m.repo.ListLabels(ctx)
}

// SetLabel stores a custom label for a MAC. An empty label removes it.
func (m *DeviceManager) SetLabel(ctx context.Context, mac, label string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	if err := m.checkLabelText("etiqueta", label); err != nil {
		return err
	}
	if label == "" {
		// An empty value removes the label; store the empty value so the repository deletes it.
	}
	if err := m.repo.SetLabel(ctx, norm, label); err != nil {
		return err
	}
	if m.logger != nil {
		msg := fmt.Sprintf("Etiqueta actualizada: %q", label)
		if label == "" {
			msg = "Etiqueta eliminada"
		}
		_ = m.logger.Log(ctx, Event{Type: EvLabelChanged, DeviceMAC: norm, Message: msg, Details: "label=" + label})
	}
	return nil
}

// checkLabelText validates a label or device name entered by an operator.
func (m *DeviceManager) checkLabelText(what, text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("%w: %s no es UTF-8 válido", ErrInvalid, what)
	}
	if len([]rune(text)) > 48 {
		return fmt.Errorf("%w: %s demasiado larga (máximo 48 caracteres)", ErrInvalid, what)
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: %s contiene caracteres de control", ErrInvalid, what)
		}
	}
	return nil
}

// CheckName validates an operator supplied device name, label or block reason.
func CheckName(what, text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("%w: %s no es UTF-8 válido", ErrInvalid, what)
	}
	if len([]rune(text)) > 80 {
		return fmt.Errorf("%w: %s demasiado largo (máximo 80 caracteres)", ErrInvalid, what)
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: %s contiene caracteres de control", ErrInvalid, what)
		}
	}
	return nil
}

// Ping runs an ICMP echo test against a device IP without blocking the caller.
func (m *DeviceManager) Ping(ctx context.Context, pinger Pinger, ip string) PingResult {
	res := PingResult{Target: ip, CheckedAt: m.now()}
	if !IsValidIPv4(ip) {
		res.Error = "El dispositivo no tiene una IPv4 conocida."
		return res
	}
	if pinger == nil {
		res.Error = "ICMP no está disponible en este sistema."
		return res
	}
	stats, err := pinger.Ping(ctx, ip, 4)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = stats.Received > 0
	res.Sent, res.Received = stats.Sent, stats.Received
	res.LossPercent = stats.LossPercent
	res.MinMS = durationMS(stats.RTTMin)
	res.MeanMS = durationMS(stats.RTTMean)
	res.MaxMS = durationMS(stats.RTTMax)
	if !res.OK {
		res.Error = "Sin respuesta ICMP"
	}
	return res
}

// PingDomainStats converts domain ping stats into a PingResult for callers without the interface.
func PingResultFromDomain(stats domain.PingStats, err error, ip string, now time.Time) PingResult {
	res := PingResult{Target: ip, CheckedAt: now}
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = stats.Received > 0
	res.Sent, res.Received, res.LossPercent = stats.Sent, stats.Received, stats.LossPercent
	res.MinMS, res.MeanMS, res.MaxMS = durationMS(stats.RTTMin), durationMS(stats.RTTMean), durationMS(stats.RTTMax)
	if !res.OK {
		res.Error = "Sin respuesta ICMP"
	}
	return res
}

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// DeviceFilter controls device list search, filter and ordering.
type DeviceFilter struct {
	Query  string
	State  string // all, connected, disconnected, authorized, blocked, whitelisted
	SortBy string // consumption, time, speed, name, mac
}

// FilterDevices applies search, state filter and ordering to a device list.
func FilterDevices(devices []Device, f DeviceFilter) []Device {
	q := strings.ToLower(strings.TrimSpace(f.Query))
	out := make([]Device, 0, len(devices))
	for _, d := range devices {
		switch f.State {
		case "connected":
			if !d.Connected {
				continue
			}
		case "disconnected":
			if d.Connected {
				continue
			}
		case "authorized":
			if !d.Authorized {
				continue
			}
		case "blocked":
			if !d.Blocked {
				continue
			}
		case "whitelisted":
			if !d.Whitelisted {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(strings.Join([]string{
				d.Name, d.Label, d.MAC, d.IP, d.Hostname, d.Vendor, d.OSType, d.ConnectedSince.String(),
			}, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch f.SortBy {
		case "consumption":
			return a.TotalBytes > b.TotalBytes
		case "time":
			return a.ConnectedSince.Before(b.ConnectedSince)
		case "speed":
			return a.DownloadBPS+a.UploadBPS > b.DownloadBPS+b.UploadBPS
		case "name":
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case "mac":
			return a.MAC < b.MAC
		default:
			if a.Connected != b.Connected {
				return a.Connected
			}
			return a.TotalBytes > b.TotalBytes
		}
	})
	return out
}
