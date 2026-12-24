// modules/hotspot/types.go
// Domain types, constants and defaults of the HostPOS WiFi hotspot manager.
// Used by every hotspot service, modules/platform and modules/store; depends only on the standard library.
package hotspot

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// Capability states describe whether a feature can be used on this host.
type CapabilityState string

// Hotspot service backends selected from the detected capabilities.
const (
	BackendHostapd        = "hostapd"
	BackendNetworkManager = "networkmanager"
)

// Capability states shown by the GUI and consumed by every manager.
const (
	StateAvailable        CapabilityState = "available"
	StateUnsupported      CapabilityState = "unsupported"
	StateNeedsPermissions CapabilityState = "needs_permissions"
	StateNeedsConfig      CapabilityState = "needs_config"
	StateUnavailable      CapabilityState = "unavailable"
)

// Feature is the availability of one hardware, driver or service capability.
type Feature struct {
	State  CapabilityState `json:"state"`
	Detail string          `json:"detail,omitempty"`
}

// Available reports whether the feature can be used right now.
func (f Feature) Available() bool { return f.State == StateAvailable }

// Capability feature keys.
const (
	FeatAP               = "ap"
	FeatBand24           = "band_24"
	FeatBand5            = "band_5"
	FeatDualBand         = "dual_band"
	FeatWPA2             = "wpa2"
	FeatWPA3             = "wpa3"
	FeatMixed            = "mixed"
	FeatOpen             = "open"
	FeatTxPower          = "tx_power"
	FeatClientIsolation  = "client_isolation"
	FeatBandwidthLimit   = "bandwidth_limit"
	FeatDHCP             = "dhcp"
	FeatRSSI             = "rssi"
	FeatAccessControl    = "access_control"
	FeatHostapd          = "hostapd"
	FeatDNSMasq          = "dnsmasq"
	FeatNftables         = "nftables"
	FeatTC               = "tc"
	FeatIW               = "iw"
	FeatNetworkManager   = "network_manager"
	FeatPrivileges       = "privileges"
	FeatMultiAdapter     = "multi_adapter"
	FeatChannelWidth     = "channel_width"
	FeatChannelSelection = "channel_selection"
)

// Sentinel errors returned by the services.
var (
	ErrNotSupported     = errors.New("hotspot: not supported by hardware or system")
	ErrNeedsPermissions = errors.New("hotspot: administrator privileges required")
	ErrNeedsConfig      = errors.New("hotspot: required system service is not installed or configured")
	ErrUnavailable      = errors.New("hotspot: temporarily unavailable")
	ErrInvalid          = errors.New("hotspot: invalid input")
	ErrNotFound         = errors.New("hotspot: not found")
	ErrConflict         = errors.New("hotspot: conflict")
)

// StateError wraps a capability state and a human explanation as an error.
type StateError struct {
	State  CapabilityState
	Detail string
}

// Error implements error.
func (e *StateError) Error() string { return e.Detail }

// Unwrap maps the state to the matching sentinel error.
func (e *StateError) Unwrap() error {
	switch e.State {
	case StateUnsupported:
		return ErrNotSupported
	case StateNeedsPermissions:
		return ErrNeedsPermissions
	case StateNeedsConfig:
		return ErrNeedsConfig
	case StateUnavailable:
		return ErrUnavailable
	}
	return nil
}

// ErrorForFeature builds a StateError from a feature, or nil when available.
func ErrorForFeature(f Feature) error {
	if f.Available() {
		return nil
	}
	detail := f.Detail
	if detail == "" {
		detail = string(f.State)
	}
	return &StateError{State: f.State, Detail: detail}
}

// Band names.
const (
	Band24   = "2.4"
	Band5    = "5"
	BandDual = "dual"
	BandAuto = "auto"
)

// Security modes.
const (
	SecWPA2  = "wpa2"
	SecWPA3  = "wpa3"
	SecMixed = "wpa2wpa3"
	SecOpen  = "open"
	SecAuto  = "auto"
)

// Radio standards.
const (
	StandardAuto = "auto"
	StandardN    = "11n"
	StandardAC   = "11ac"
	StandardAX   = "11ax"
)

// Tx power modes.
const (
	TxAuto   = "auto"
	TxLow    = "low"
	TxMedium = "medium"
	TxHigh   = "high"
)

// ChannelInfo describes one channel of a band.
type ChannelInfo struct {
	Number       int  `json:"number"`
	FrequencyMHz int  `json:"frequency_mhz"`
	MaxWidthMHz  int  `json:"max_width_mhz"`
	NoIR         bool `json:"no_ir"`
	Disabled     bool `json:"disabled"`
}

// BandCapability is the radio capability of one frequency band.
type BandCapability struct {
	Band       string        `json:"band"`
	Frequency  string        `json:"frequency"`
	Channels   []ChannelInfo `json:"channels"`
	WidthsMHz  []int         `json:"widths_mhz"`
	Standards  []string      `json:"standards"`
	MaxTxPower float64       `json:"max_tx_power_dbm,omitempty"`
}

// Adapter describes a detected wireless adapter and its capabilities.
type Adapter struct {
	Name                string             `json:"name"`
	PHY                 string             `json:"phy,omitempty"`
	MAC                 string             `json:"mac,omitempty"`
	Driver              string             `json:"driver,omitempty"`
	DriverVersion       string             `json:"driver_version,omitempty"`
	Vendor              string             `json:"vendor,omitempty"`
	Model               string             `json:"model,omitempty"`
	Chipset             string             `json:"chipset,omitempty"`
	State               string             `json:"state"`
	InterfaceType       string             `json:"interface_type,omitempty"`
	SupportedModes      []string           `json:"supported_modes,omitempty"`
	Bands               []BandCapability   `json:"bands,omitempty"`
	SupportsAP          bool               `json:"supports_ap"`
	SupportsDualBand    bool               `json:"supports_dual_band"`
	MaxAPInterfaces     int                `json:"max_ap_interfaces"`
	TxPowerConfigurable bool               `json:"tx_power_configurable"`
	Features            map[string]Feature `json:"features,omitempty"`
}

// BandCapability returns the capability of a band, if present.
func (a Adapter) BandCapability(band string) (BandCapability, bool) {
	for _, b := range a.Bands {
		if b.Band == band {
			return b, true
		}
	}
	return BandCapability{}, false
}

// ToolInfo describes an external tool found on the host.
type ToolInfo struct {
	Name    string `json:"name"`
	Found   bool   `json:"found"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

// Capabilities is the snapshot produced by HardwareCapabilityManager.
type Capabilities struct {
	OS               string              `json:"os"`
	Kernel           string              `json:"kernel,omitempty"`
	IsRoot           bool                `json:"is_root"`
	PasswordlessSudo bool                `json:"passwordless_sudo"`
	CanPrivilege     bool                `json:"can_privilege"`
	Adapters         []Adapter           `json:"adapters,omitempty"`
	SelectedAdapter  string              `json:"selected_adapter,omitempty"`
	Tools            map[string]ToolInfo `json:"tools,omitempty"`
	Features         map[string]Feature  `json:"features,omitempty"`
	Services         map[string]string   `json:"services,omitempty"`
	Warnings         []string            `json:"warnings,omitempty"`
	Suggestions      []string            `json:"suggestions,omitempty"`
	Compatibility    string              `json:"compatibility"`
	Backend          string              `json:"backend,omitempty"`
	DetectedAt       time.Time           `json:"detected_at"`
}

// AdapterByName returns the adapter with the given name.
func (c Capabilities) AdapterByName(name string) (Adapter, bool) {
	for _, a := range c.Adapters {
		if a.Name == name {
			return a, true
		}
	}
	return Adapter{}, false
}

// Selected returns the chosen adapter or the first available one.
func (c Capabilities) Selected() (Adapter, bool) {
	if c.SelectedAdapter != "" {
		if a, ok := c.AdapterByName(c.SelectedAdapter); ok {
			return a, true
		}
	}
	if len(c.Adapters) == 0 {
		return Adapter{}, false
	}
	return c.Adapters[0], true
}

// Feature returns a global feature, defaulting to unavailable.
func (c Capabilities) Feature(key string) Feature {
	if f, ok := c.Features[key]; ok {
		return f
	}
	return Feature{State: StateUnsupported, Detail: "not detected"}
}

// MaxClientsLimit is the hard upper bound accepted for the client limit.
const MaxClientsLimit = 512

// Config is the full persistent hotspot configuration.
type Config struct {
	Adapter    string `json:"adapter"`
	SSID       string `json:"ssid"`
	Passphrase string `json:"passphrase"`
	Hidden     bool   `json:"hidden"`
	Security   string `json:"security"`
	Band       string `json:"band"`
	Channel24  int    `json:"channel_24"`
	Channel5   int    `json:"channel_5"`
	Width24    int    `json:"width_24"`
	Width5     int    `json:"width_5"`
	Standard   string `json:"standard"`
	TxPower    string `json:"tx_power"`
	WPSOff     bool   `json:"wps_off"`

	MaxClients           int  `json:"max_clients"`
	MaxConnectionMinutes int  `json:"max_connection_minutes"`
	IdleTimeoutMinutes   int  `json:"idle_timeout_minutes"`
	ClientIsolation      bool `json:"client_isolation"`
	AllowInternet        bool `json:"allow_internet"`
	LocalOnly            bool `json:"local_only"`
	AutoDisconnectUnauth bool `json:"auto_disconnect_unauthorized"`

	DHCP        DHCPConfig      `json:"dhcp"`
	Bandwidth   BandwidthConfig `json:"bandwidth"`
	WhitelistOn bool            `json:"whitelist_on"`
}

// DHCPConfig holds the IPv4 network and DHCP server configuration.
type DHCPConfig struct {
	Gateway      string `json:"gateway"`
	SubnetMask   string `json:"subnet_mask"`
	RangeStart   string `json:"range_start"`
	RangeEnd     string `json:"range_end"`
	LeaseMinutes int    `json:"lease_minutes"`
	DNS1         string `json:"dns_1"`
	DNS2         string `json:"dns_2"`
}

// Reservation is a persistent DHCP MAC-to-IP reservation.
type Reservation struct {
	MAC       string    `json:"mac"`
	IP        string    `json:"ip"`
	Name      string    `json:"name,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Bandwidth profiles.
const (
	ProfileNone   = "none"
	ProfileLow    = "low"
	ProfileNormal = "normal"
	ProfileHigh   = "high"
	ProfileCustom = "custom"
)

// DeviceLimit holds per-device bandwidth limits in kbit/s and MiB quotas.
type DeviceLimit struct {
	MAC        string `json:"mac"`
	Profile    string `json:"profile"`
	DownKbps   int    `json:"down_kbps"`
	UpKbps     int    `json:"up_kbps"`
	DailyMiB   int    `json:"daily_mib"`
	MonthlyMiB int    `json:"monthly_mib"`
}

// BandwidthConfig holds global and per-device bandwidth limits.
type BandwidthConfig struct {
	Enabled        bool                   `json:"enabled"`
	GlobalDownKbps int                    `json:"global_down_kbps"`
	GlobalUpKbps   int                    `json:"global_up_kbps"`
	GlobalQuotaGiB int                    `json:"global_quota_gib"`
	Limits         map[string]DeviceLimit `json:"limits,omitempty"`
}

// Profiles maps a preset to its limits.
var Profiles = map[string]DeviceLimit{
	ProfileNone:   {Profile: ProfileNone, DownKbps: 0, UpKbps: 0},
	ProfileLow:    {Profile: ProfileLow, DownKbps: 1024, UpKbps: 512, DailyMiB: 2048, MonthlyMiB: 30720},
	ProfileNormal: {Profile: ProfileNormal, DownKbps: 4096, UpKbps: 2048, DailyMiB: 10240, MonthlyMiB: 102400},
	ProfileHigh:   {Profile: ProfileHigh, DownKbps: 20480, UpKbps: 8192, DailyMiB: 0, MonthlyMiB: 0},
}

// WhitelistEntry is an authorized client MAC.
type WhitelistEntry struct {
	MAC       string    `json:"mac"`
	Name      string    `json:"name,omitempty"`
	Label     string    `json:"label,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// BlacklistEntry is a blocked client MAC. Inactive rows keep the history.
type BlacklistEntry struct {
	MAC         string    `json:"mac"`
	Name        string    `json:"name,omitempty"`
	Label       string    `json:"label,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	BlockedAt   time.Time `json:"blocked_at"`
	Active      bool      `json:"active"`
	UnblockedAt time.Time `json:"unblocked_at,omitempty"`
}

// Device is a client observed by the hotspot.
type Device struct {
	MAC            string    `json:"mac"`
	IP             string    `json:"ip,omitempty"`
	Hostname       string    `json:"hostname,omitempty"`
	Name           string    `json:"name,omitempty"`
	Label          string    `json:"label,omitempty"`
	Vendor         string    `json:"vendor,omitempty"`
	OSType         string    `json:"os_type,omitempty"`
	Connected      bool      `json:"connected"`
	Authorized     bool      `json:"authorized"`
	Blocked        bool      `json:"blocked"`
	Whitelisted    bool      `json:"whitelisted"`
	DenyReason     string    `json:"deny_reason,omitempty"`
	ConnectedSince time.Time `json:"connected_since,omitempty"`
	FirstSeen      time.Time `json:"first_seen,omitempty"`
	LastSeen       time.Time `json:"last_seen,omitempty"`
	HasSignal      bool      `json:"has_signal"`
	SignalDBM      int       `json:"signal_dbm,omitempty"`
	SignalQuality  int       `json:"signal_quality,omitempty"`
	InactiveMS     int64     `json:"inactive_ms,omitempty"`
	Band           string    `json:"band,omitempty"`
	Channel        int       `json:"channel,omitempty"`
	FrequencyMHz   int       `json:"frequency_mhz,omitempty"`
	DownloadBPS    float64   `json:"download_bps,omitempty"`
	UploadBPS      float64   `json:"upload_bps,omitempty"`
	DownloadBytes  uint64    `json:"download_bytes,omitempty"`
	UploadBytes    uint64    `json:"upload_bytes,omitempty"`
	TotalBytes     uint64    `json:"total_bytes,omitempty"`
	TodayBytes     uint64    `json:"today_bytes,omitempty"`
	MonthBytes     uint64    `json:"month_bytes,omitempty"`
	Source         string    `json:"source,omitempty"`
}

// Station is the raw station information reported by the OS backend.
type Station struct {
	MAC          string
	SignalDBM    int
	HasSignal    bool
	RxBytes      uint64
	TxBytes      uint64
	ConnectedMS  int64
	InactiveMS   int64
	Band         string
	FrequencyMHz int
	Channel      int
	IP           string
	Hostname     string
	Name         string
}

// DeviceUsage is the persistent cumulative usage of a device.
type DeviceUsage struct {
	MAC       string    `json:"mac"`
	TotalDown uint64    `json:"total_down"`
	TotalUp   uint64    `json:"total_up"`
	DayKey    string    `json:"day_key"`
	DayDown   uint64    `json:"day_down"`
	DayUp     uint64    `json:"day_up"`
	MonthKey  string    `json:"month_key"`
	MonthDown uint64    `json:"month_down"`
	MonthUp   uint64    `json:"month_up"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DeviceTrafficSample is a per-device delta sample used by range statistics.
type DeviceTrafficSample struct {
	TS        time.Time `json:"ts"`
	MAC       string    `json:"mac"`
	DownBytes uint64    `json:"down_bytes"`
	UpBytes   uint64    `json:"up_bytes"`
}

// TrafficSample is a periodic hotspot-wide sample.
type TrafficSample struct {
	TS          time.Time `json:"ts"`
	DownloadBPS float64   `json:"download_bps"`
	UploadBPS   float64   `json:"upload_bps"`
	Connected   int       `json:"connected"`
	Running     bool      `json:"running"`
	RxTotal     uint64    `json:"rx_total,omitempty"`
	TxTotal     uint64    `json:"tx_total,omitempty"`
}

// DeviceCountSample is the historical number of connected devices.
type DeviceCountSample struct {
	TS        time.Time `json:"ts"`
	Connected int       `json:"connected"`
	Max       int       `json:"max"`
	Running   bool      `json:"running"`
}

// Event types logged by the event logger.
const (
	EvHotspotStarted     = "hotspot_started"
	EvHotspotStopped     = "hotspot_stopped"
	EvHotspotRestarted   = "hotspot_restarted"
	EvHotspotError       = "hotspot_error"
	EvDeviceConnected    = "device_connected"
	EvDeviceDisconnected = "device_disconnected"
	EvDeviceKicked       = "device_kicked"
	EvDeviceBlocked      = "device_blocked"
	EvDeviceUnblocked    = "device_unblocked"
	EvWhitelistChanged   = "whitelist_changed"
	EvBlacklistChanged   = "blacklist_changed"
	EvPasswordChanged    = "password_changed"
	EvSecurityChanged    = "security_changed"
	EvConfigChanged      = "config_changed"
	EvConfigRollback     = "config_rollback"
	EvConnectionRejected = "connection_rejected"
	EvLabelChanged       = "label_changed"
	EvBandwidthChanged   = "bandwidth_changed"
	EvDHCPChanged        = "dhcp_changed"
	EvSettingsChanged    = "settings_changed"
	EvSystemError        = "system_error"
)

// Event is one entry of the hotspot activity log.
type Event struct {
	ID         int64     `json:"id"`
	TS         time.Time `json:"ts"`
	Type       string    `json:"type"`
	Severity   string    `json:"severity"`
	DeviceMAC  string    `json:"device_mac,omitempty"`
	DeviceName string    `json:"device_name,omitempty"`
	Message    string    `json:"message,omitempty"`
	Details    string    `json:"details,omitempty"`
}

// EventFilter restricts event queries.
type EventFilter struct {
	Types    []string
	Query    string
	From, To time.Time
	Limit    int
}

// TimeRange restricts historical queries.
type TimeRange struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Duration returns the span of the range.
func (r TimeRange) Duration() time.Duration { return r.To.Sub(r.From) }

// AvailabilitySegment describes a contiguous period of hotspot state.
type AvailabilitySegment struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Running bool      `json:"running"`
}

// TrafficSeries is a downsampled pair of download/upload rates.
type TrafficSeries struct {
	Timestamps []time.Time `json:"timestamps"`
	Download   []float64   `json:"download"`
	Upload     []float64   `json:"upload"`
	Connected  []int       `json:"connected"`
}

// DeviceConsumption aggregates transfer of one device in a time range.
type DeviceConsumption struct {
	MAC      string `json:"mac"`
	Name     string `json:"name"`
	Label    string `json:"label"`
	Download uint64 `json:"download"`
	Upload   uint64 `json:"upload"`
	Total    uint64 `json:"total"`
}

// RuntimeStatus is the observed state of the hotspot.
type RuntimeStatus struct {
	Running       bool      `json:"running"`
	Adapter       string    `json:"adapter,omitempty"`
	InterfaceUp   bool      `json:"interface_up"`
	Mode          string    `json:"mode,omitempty"`
	SSID          string    `json:"ssid,omitempty"`
	Backend       string    `json:"backend,omitempty"`
	Since         time.Time `json:"since,omitempty"`
	UptimeSeconds int64     `json:"uptime_seconds"`
	Band          string    `json:"band,omitempty"`
	Channel       int       `json:"channel,omitempty"`
	ChannelWidth  int       `json:"channel_width,omitempty"`
	FrequencyMHz  int       `json:"frequency_mhz,omitempty"`
	LastError     string    `json:"last_error,omitempty"`
}

// ValidationResult is the outcome of validating a configuration.
type ValidationResult struct {
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// OK reports whether validation produced no errors.
func (v ValidationResult) OK() bool { return len(v.Errors) == 0 }

// PingResult is the result of an ICMP ping against a client.
type PingResult struct {
	Target      string    `json:"target"`
	OK          bool      `json:"ok"`
	Sent        int       `json:"sent"`
	Received    int       `json:"received"`
	LossPercent float64   `json:"loss_percent"`
	MinMS       float64   `json:"min_ms"`
	MeanMS      float64   `json:"mean_ms"`
	MaxMS       float64   `json:"max_ms"`
	CheckedAt   time.Time `json:"checked_at"`
	Error       string    `json:"error,omitempty"`
}

// Recommendation describes an actionable repair hint.
type Recommendation struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Text     string `json:"text"`
}

// DefaultConfig returns a safe, conservative initial configuration.
func DefaultConfig(adapters []Adapter) Config {
	adapter := ""
	if len(adapters) > 0 {
		adapter = adapters[0].Name
	}
	return Config{
		Adapter:       adapter,
		SSID:          "HostPOS",
		Passphrase:    "HostPOS-WiFi-2026",
		Security:      SecWPA2,
		Band:          BandAuto,
		Width24:       20,
		Width5:        80,
		Standard:      StandardAuto,
		TxPower:       TxAuto,
		WPSOff:        true,
		MaxClients:    32,
		AllowInternet: true,
		DHCP: DHCPConfig{
			Gateway:      "192.168.50.1",
			SubnetMask:   "255.255.255.0",
			RangeStart:   "192.168.50.10",
			RangeEnd:     "192.168.50.200",
			LeaseMinutes: 720,
			DNS1:         "1.1.1.1",
			DNS2:         "8.8.8.8",
		},
		Bandwidth: BandwidthConfig{Limits: map[string]DeviceLimit{}},
	}
}

// NormalizeMAC returns a canonical lower-case colon MAC address.
func NormalizeMAC(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: empty MAC", ErrInvalid)
	}
	hw, err := net.ParseMAC(s)
	if err != nil || len(hw) != 6 {
		return "", fmt.Errorf("%w: invalid MAC %q", ErrInvalid, raw)
	}
	return strings.ToLower(hw.String()), nil
}

// IsValidMAC reports whether raw is a valid 48-bit MAC address.
func IsValidMAC(raw string) bool {
	_, err := NormalizeMAC(raw)
	return err == nil
}

// IsValidIPv4 reports whether raw is a dotted-quad IPv4 address.
func IsValidIPv4(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	return ip != nil && ip.To4() != nil
}

// IsValidIPv4CIDR reports whether raw is an IPv4 address with a prefix.
func IsValidIPv4CIDR(raw string) bool {
	ip, _, err := net.ParseCIDR(strings.TrimSpace(raw))
	return err == nil && ip.To4() != nil
}

// ParseIPv4 parses a dotted-quad IPv4 address.
func ParseIPv4(raw string) (net.IP, error) {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil || ip.To4() == nil {
		return nil, fmt.Errorf("%w: invalid IPv4 %q", ErrInvalid, raw)
	}
	return ip.To4(), nil
}

// OUIOf returns the first three octets of a canonical MAC.
func OUIOf(mac string) string {
	if len(mac) < 8 {
		return ""
	}
	return strings.ToUpper(mac[:8])
}

// SignalQuality converts dBm to a 0..100 quality estimate.
func SignalQuality(dbm int) int {
	if dbm >= 0 {
		return 0
	}
	q := 2 * (dbm + 100)
	if q < 0 {
		return 0
	}
	if q > 100 {
		return 100
	}
	return q
}
