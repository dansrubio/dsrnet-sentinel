// modules/config/config.go
// Typed TOML configuration of sentineld: defaults, loading and validation.
// Used by modules/daemon and modules/cmd/sentineld; depends on the standard library and BurntSushi/toml only.

// Package config loads and validates the TOML configuration of dsrnet-sentinel.
//
// It has no knowledge of the platform, the store or the samplers: probe targets
// and alert rules are plain structs that the daemon and cmd/sentineld convert.
// Every validation error has the form "config: <section>.<field>: <reason>".
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Duration is a time.Duration that reads and writes Go duration strings such
// as "2s" or "1h30m" in TOML. It is the only duration type of the TOML structs.
type Duration time.Duration

// UnmarshalText parses a Go duration string. An empty string is rejected.
func (d *Duration) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	if s == "" {
		return errors.New("empty duration")
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// MarshalText writes the duration as a Go duration string.
func (d Duration) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// String returns the duration in Go syntax, for example "1h30m0s".
func (d Duration) String() string { return time.Duration(d).String() }

// Std converts d to a time.Duration.
func (d Duration) Std() time.Duration { return time.Duration(d) }

// Probe target kinds, as written in the TOML file.
const (
	KindPing = "ping"
	KindDNS  = "dns"
	KindHTTP = "http"
)

// Alert rule types accepted by this version.
const (
	RuleInternetDown = "internet_down"
	RuleHighLatency  = "high_latency"
	RuleDNSFailure   = "dns_failure"
	RuleDeviceNew    = "device_new"
)

// Names of the notifiers a rule can reference.
const (
	NotifierStdout  = "stdout"
	NotifierWebhook = "webhook"
)

const (
	defaultPingCount     = 3
	maxSampleEvery       = 5 * time.Minute
	maxProbeEvery        = time.Hour
	maxLanScanInterval   = time.Hour
	defaultLanScanPeriod = time.Minute
	maxGeoRefreshEvery   = 24 * time.Hour
	maxGeoTimeout        = 30 * time.Second
	defaultGeoRefresh    = 6 * time.Hour
	defaultGeoCacheTTL   = 12 * time.Hour
	defaultGeoTimeout    = 5 * time.Second
)

// GeoProviderIPWhoIs is the only geolocation provider this build ships.
const GeoProviderIPWhoIs = "ipwho.is"

// Config is the whole configuration of sentineld.
type Config struct {
	Daemon    DaemonConfig    `toml:"daemon"`
	Storage   StorageConfig   `toml:"storage"`
	Netdev    NetdevConfig    `toml:"netdev"`
	Probe     ProbeConfig     `toml:"probe"`
	Lan       LanConfig       `toml:"lan"`
	Geo       GeoConfig       `toml:"geo"`
	Retention RetentionConfig `toml:"retention"`
	Privacy   PrivacyConfig   `toml:"privacy"`
	Alerts    AlertsConfig    `toml:"alerts"`
}

// DaemonConfig holds the timing and logging settings of the daemon.
type DaemonConfig struct {
	SampleInterval    Duration `toml:"sample_interval"`
	ProbeInterval     Duration `toml:"probe_interval"`
	RetentionInterval Duration `toml:"retention_interval"`
	LogLevel          string   `toml:"log_level"`
}

// StorageConfig says where the database lives.
type StorageConfig struct {
	Path     string `toml:"path"`
	ReadOnly bool   `toml:"read_only"`
}

// NetdevConfig configures the traffic sampler.
type NetdevConfig struct {
	Enabled         bool     `toml:"enabled"`
	Exclude         []string `toml:"exclude"`
	ExcludePrefixes []string `toml:"exclude_prefixes"`
}

// ProbeConfig configures the active probes.
type ProbeConfig struct {
	Enabled        bool          `toml:"enabled"`
	MaxConcurrency int           `toml:"max_concurrency"`
	Targets        []ProbeTarget `toml:"targets"`
}

// ProbeTarget is one thing to probe. The daemon converts it to a probe.Target.
type ProbeTarget struct {
	Kind     string `toml:"kind"`
	Address  string `toml:"address"`
	Resolver string `toml:"resolver"`
	Count    int    `toml:"count"`
}

// LanConfig configures LAN discovery through the ARP scanner.
type LanConfig struct {
	Enabled      bool     `toml:"enabled"`
	ScanInterval Duration `toml:"scan_interval"`
	Interface    string   `toml:"interface"`
}

// GeoConfig configures the optional geolocation and public-IP lookup. It only
// runs when privacy.public_ip or privacy.geo is enabled.
type GeoConfig struct {
	RefreshInterval Duration `toml:"refresh_interval"`
	CacheTTL        Duration `toml:"cache_ttl"`
	Timeout         Duration `toml:"timeout"`
	Provider        string   `toml:"provider"`
	BaseURL         string   `toml:"base_url"`
}

// RetentionConfig says how long data is kept.
type RetentionConfig struct {
	MetricsMaxAge Duration `toml:"metrics_max_age"`
	EventsMaxAge  Duration `toml:"events_max_age"`
	BatchSize     int      `toml:"batch_size"`
}

// PrivacyConfig holds the opt-in switches of features that reveal information.
type PrivacyConfig struct {
	Geo              bool `toml:"geo"`
	PublicIP         bool `toml:"public_ip"`
	ResolveHostnames bool `toml:"resolve_hostnames"`
	ResolveVendors   bool `toml:"resolve_vendors"`
}

// AlertsConfig configures the alert engine.
type AlertsConfig struct {
	Enabled   bool            `toml:"enabled"`
	Cooldown  Duration        `toml:"cooldown"`
	Rules     []AlertRule     `toml:"rules"`
	Notifiers NotifiersConfig `toml:"notifiers"`
}

// AlertRule is one alert rule. Cooldown is nil when the rule uses the global one.
type AlertRule struct {
	Name             string    `toml:"name"`
	Type             string    `toml:"type"`
	Target           string    `toml:"target"`
	Host             string    `toml:"host"`
	FailureThreshold int       `toml:"failure_threshold"`
	ThresholdMS      int       `toml:"threshold_ms"`
	Duration         Duration  `toml:"duration"`
	Severity         string    `toml:"severity"`
	Cooldown         *Duration `toml:"cooldown"`
	Notifiers        []string  `toml:"notifiers"`
}

// NotifiersConfig groups the settings of every notifier.
type NotifiersConfig struct {
	Stdout  StdoutNotifierConfig  `toml:"stdout"`
	Webhook WebhookNotifierConfig `toml:"webhook"`
}

// StdoutNotifierConfig configures the notifier that prints JSON lines.
type StdoutNotifierConfig struct {
	Enabled bool `toml:"enabled"`
}

// WebhookNotifierConfig configures the notifier that POSTs JSON to a URL.
type WebhookNotifierConfig struct {
	Enabled bool     `toml:"enabled"`
	URL     string   `toml:"url"`
	Timeout Duration `toml:"timeout"`
}

// Enabled reports whether the notifier called name exists and is enabled.
func (n NotifiersConfig) Enabled(name string) bool {
	switch name {
	case NotifierStdout:
		return n.Stdout.Enabled
	case NotifierWebhook:
		return n.Webhook.Enabled
	}
	return false
}

// Default returns the configuration used when no file exists. The default
// probe targets are also what a file gets when it has no [[probe.targets]].
func Default() Config {
	c := base()
	c.Probe.Targets = defaultTargets()
	return c
}

// base returns the defaults of every field except the probe targets.
func base() Config {
	return Config{
		Daemon: DaemonConfig{
			SampleInterval:    Duration(2 * time.Second),
			ProbeInterval:     Duration(30 * time.Second),
			RetentionInterval: Duration(6 * time.Hour),
			LogLevel:          "info",
		},
		Netdev: NetdevConfig{Enabled: true},
		Probe:  ProbeConfig{Enabled: true, MaxConcurrency: 4},
		Lan:    LanConfig{Enabled: true, ScanInterval: Duration(defaultLanScanPeriod)},
		Geo: GeoConfig{
			RefreshInterval: Duration(defaultGeoRefresh),
			CacheTTL:        Duration(defaultGeoCacheTTL),
			Timeout:         Duration(defaultGeoTimeout),
			Provider:        GeoProviderIPWhoIs,
		},
		Retention: RetentionConfig{
			MetricsMaxAge: Duration(30 * 24 * time.Hour),
			EventsMaxAge:  Duration(90 * 24 * time.Hour),
			BatchSize:     5000,
		},
		Alerts: AlertsConfig{
			Enabled:  true,
			Cooldown: Duration(5 * time.Minute),
			Notifiers: NotifiersConfig{
				Stdout:  StdoutNotifierConfig{Enabled: true},
				Webhook: WebhookNotifierConfig{Timeout: Duration(5 * time.Second)},
			},
		},
	}
}

func defaultTargets() []ProbeTarget {
	return []ProbeTarget{
		{Kind: KindPing, Address: "1.1.1.1", Count: defaultPingCount},
		{Kind: KindPing, Address: "8.8.8.8", Count: defaultPingCount},
		{Kind: KindDNS, Address: "example.com"},
	}
}

// Load reads the configuration file at path.
//
// An empty path or a file that does not exist gives Default() and no error.
// Fields missing from the file keep their default; a bool written explicitly as
// false stays false. Keys that the structs do not know are an error, so a typo
// is never silently ignored. Errors start with "config: ".
func Load(path string) (Config, error) {
	if path == "" {
		return Default(), nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("config: read %q: %w", path, err)
	}

	// Decoding over the defaults keeps every field the file does not mention.
	cfg := base()
	md, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("config: parse %q: %w", path, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		return Config{}, fmt.Errorf("config: parse %q: unknown key %q", path, un[0].String())
	}
	cfg.applyDefaults(md)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// applyDefaults fills what decoding over base() cannot: the default targets
// (only when the file has no [[probe.targets]]) and the default ping count.
func (c *Config) applyDefaults(md toml.MetaData) {
	if !md.IsDefined("probe", "targets") {
		c.Probe.Targets = defaultTargets()
	}
	// LAN discovery is on unless the file says enabled = false. Decoding over
	// base() already keeps an explicit false; this restates the default.
	if !md.IsDefined("lan", "enabled") {
		c.Lan.Enabled = true
	}
	// The geo provider default is restated the same way: a file that omits it
	// keeps ipwho.is, and an explicit empty value is normalized by Validate.
	if !md.IsDefined("geo", "provider") {
		c.Geo.Provider = GeoProviderIPWhoIs
	}
	for i := range c.Probe.Targets {
		if t := &c.Probe.Targets[i]; t.Kind == KindPing && t.Count == 0 {
			t.Count = defaultPingCount
		}
	}
}

// PathsLike is the part of platform.Paths that config needs. platform.Paths
// satisfies it structurally, so this package does not import platform.
type PathsLike interface {
	ConfigDir() string
	DataDir() string
}

// LoadWithPaths loads config.toml from the configuration directory of p.
func LoadWithPaths(p PathsLike) (Config, error) {
	return Load(filepath.Join(p.ConfigDir(), "config.toml"))
}

// ResolvedDBPath returns storage.path, or telemetry.db in the data directory
// of p when storage.path is empty.
func (c Config) ResolvedDBPath(p PathsLike) string {
	if c.Storage.Path != "" {
		return c.Storage.Path
	}
	return filepath.Join(p.DataDir(), "telemetry.db")
}

// RuleCooldown returns the cooldown of r: its own when set, else the global one.
func (c Config) RuleCooldown(r AlertRule) time.Duration {
	if r.Cooldown != nil {
		return r.Cooldown.Std()
	}
	return c.Alerts.Cooldown.Std()
}

func errf(field, format string, args ...any) error {
	return fmt.Errorf("config: %s: %s", field, fmt.Sprintf(format, args...))
}

// Validate checks the whole configuration and returns the first violation as
// "config: <section>.<field>: <reason>".
func (c Config) Validate() error {
	for _, check := range []func() error{
		c.validateDaemon, c.validateStorage, c.validateProbe, c.validateLan, c.validateGeo,
		c.validateRetention, c.validateAlerts,
	} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) validateDaemon() error {
	d := c.Daemon
	switch d.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return errf("daemon.log_level", "%q is not one of debug, info, warn, error", d.LogLevel)
	}
	if d.SampleInterval.Std() <= 0 || d.SampleInterval.Std() > maxSampleEvery {
		return errf("daemon.sample_interval", "%s must be greater than 0 and at most %s", d.SampleInterval, maxSampleEvery)
	}
	if d.ProbeInterval.Std() <= 0 || d.ProbeInterval.Std() > maxProbeEvery {
		return errf("daemon.probe_interval", "%s must be greater than 0 and at most %s", d.ProbeInterval, maxProbeEvery)
	}
	if d.RetentionInterval.Std() <= 0 {
		return errf("daemon.retention_interval", "%s must be greater than 0", d.RetentionInterval)
	}
	return nil
}

func (c Config) validateStorage() error {
	if c.Storage.ReadOnly {
		return errf("storage.read_only", "must be false: the daemon cannot write to a read-only store")
	}
	return nil
}

func (c Config) validateProbe() error {
	if c.Probe.MaxConcurrency < 1 {
		return errf("probe.max_concurrency", "%d must be at least 1", c.Probe.MaxConcurrency)
	}
	if !c.Probe.Enabled {
		return nil
	}
	for i, t := range c.Probe.Targets {
		field := fmt.Sprintf("probe.targets[%d]", i)
		switch t.Kind {
		case KindPing, KindDNS, KindHTTP:
		default:
			return errf(field+".kind", "%q is not one of ping, dns, http", t.Kind)
		}
		if strings.TrimSpace(t.Address) == "" {
			return errf(field+".address", "must not be empty")
		}
		if t.Resolver != "" && t.Kind != KindDNS {
			return errf(field+".resolver", "is only valid when kind is %q", KindDNS)
		}
		if t.Count < 0 {
			return errf(field+".count", "%d must not be negative", t.Count)
		}
		if t.Count != 0 && t.Kind != KindPing {
			return errf(field+".count", "is only valid when kind is %q", KindPing)
		}
	}
	return nil
}

func (c Config) validateLan() error {
	l := c.Lan
	if l.ScanInterval.Std() <= 0 || l.ScanInterval.Std() > maxLanScanInterval {
		return errf("lan.scan_interval", "%s must be greater than 0 and at most %s",
			l.ScanInterval, maxLanScanInterval)
	}
	return nil
}

func (c Config) validateGeo() error {
	g := c.Geo
	if g.RefreshInterval.Std() <= 0 || g.RefreshInterval.Std() > maxGeoRefreshEvery {
		return errf("geo.refresh_interval", "%s must be greater than 0 and at most %s",
			g.RefreshInterval, maxGeoRefreshEvery)
	}
	if g.CacheTTL.Std() <= 0 {
		return errf("geo.cache_ttl", "%s must be greater than 0", g.CacheTTL)
	}
	if g.Timeout.Std() <= 0 || g.Timeout.Std() > maxGeoTimeout {
		return errf("geo.timeout", "%s must be greater than 0 and at most %s",
			g.Timeout, maxGeoTimeout)
	}
	switch g.Provider {
	case "", GeoProviderIPWhoIs:
	default:
		return errf("geo.provider", "%q is not one of %s", g.Provider, GeoProviderIPWhoIs)
	}
	return nil
}

func (c Config) validateRetention() error {
	r := c.Retention
	if r.MetricsMaxAge.Std() <= 0 {
		return errf("retention.metrics_max_age", "%s must be greater than 0", r.MetricsMaxAge)
	}
	if r.EventsMaxAge.Std() <= 0 {
		return errf("retention.events_max_age", "%s must be greater than 0", r.EventsMaxAge)
	}
	if r.BatchSize < 1 {
		return errf("retention.batch_size", "%d must be at least 1", r.BatchSize)
	}
	return nil
}

func (c Config) validateAlerts() error {
	a := c.Alerts
	if a.Cooldown.Std() < 0 {
		return errf("alerts.cooldown", "%s must not be negative", a.Cooldown)
	}
	if w := a.Notifiers.Webhook; w.Enabled {
		if u, err := url.Parse(w.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errf("alerts.notifiers.webhook.url", "must be an absolute http or https URL")
		}
		if w.Timeout.Std() <= 0 {
			return errf("alerts.notifiers.webhook.timeout", "%s must be greater than 0", w.Timeout)
		}
	}
	seen := make(map[string]struct{}, len(a.Rules))
	for i := range a.Rules {
		r := a.Rules[i]
		field := fmt.Sprintf("alerts.rules[%d]", i)
		if err := c.validateRule(field, r); err != nil {
			return err
		}
		if _, dup := seen[r.Name]; dup {
			return errf(field+".name", "duplicate rule name %q", r.Name)
		}
		seen[r.Name] = struct{}{}
	}
	return nil
}

func (c Config) validateRule(field string, r AlertRule) error {
	if strings.TrimSpace(r.Name) == "" {
		return errf(field+".name", "must not be empty")
	}
	switch r.Type {
	case RuleInternetDown:
		if strings.TrimSpace(r.Target) == "" {
			return errf(field+".target", "is required for %s", r.Type)
		}
		if r.FailureThreshold < 1 {
			return errf(field+".failure_threshold", "%d must be at least 1", r.FailureThreshold)
		}
	case RuleDNSFailure:
		if strings.TrimSpace(r.Host) == "" {
			return errf(field+".host", "is required for %s", r.Type)
		}
		if r.FailureThreshold < 1 {
			return errf(field+".failure_threshold", "%d must be at least 1", r.FailureThreshold)
		}
	case RuleHighLatency:
		if strings.TrimSpace(r.Target) == "" {
			return errf(field+".target", "is required for %s", r.Type)
		}
		if r.ThresholdMS < 1 {
			return errf(field+".threshold_ms", "%d must be at least 1", r.ThresholdMS)
		}
		if r.Duration.Std() <= 0 {
			return errf(field+".duration", "%s must be greater than 0", r.Duration)
		}
	case RuleDeviceNew:
		if r.Target != "" || r.Host != "" || r.FailureThreshold != 0 ||
			r.ThresholdMS != 0 || r.Duration.Std() != 0 {
			return errf(field+".type",
				"device_new rules accept only name, severity, cooldown, notifiers")
		}
		if len(r.Notifiers) == 0 {
			return errf(field+".notifiers", "device_new rules require at least one notifier")
		}
	default:
		return errf(field+".type", "unsupported rule type %q (supported: %s, %s, %s, %s)",
			r.Type, RuleInternetDown, RuleHighLatency, RuleDNSFailure, RuleDeviceNew)
	}
	switch r.Severity {
	case "info", "warning", "error", "critical":
	default:
		return errf(field+".severity", "%q is not one of info, warning, error, critical", r.Severity)
	}
	if r.Cooldown != nil && r.Cooldown.Std() < 0 {
		return errf(field+".cooldown", "%s must not be negative", r.Cooldown)
	}
	for _, name := range r.Notifiers {
		if !c.Alerts.Notifiers.Enabled(name) {
			return errf(field+".notifiers", "%q is not an enabled notifier (see [alerts.notifiers.*])", name)
		}
	}
	return nil
}
