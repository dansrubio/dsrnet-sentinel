// modules/config/config_test.go
// Tests for config loading, defaults, validation and the Duration type.
// Used by go test; depends on the standard library and the files in testdata/ and docs/.

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakePaths struct{ cfg, data string }

func (p fakePaths) ConfigDir() string { return p.cfg }
func (p fakePaths) DataDir() string   { return p.data }

func ptr(d time.Duration) *Duration {
	v := Duration(d)
	return &v
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadExampleValid(t *testing.T) {
	cfg, err := Load(filepath.Join("testdata", "example_valid.toml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Config{
		Daemon: DaemonConfig{
			SampleInterval:    Duration(5 * time.Second),
			ProbeInterval:     Duration(time.Minute),
			RetentionInterval: Duration(12 * time.Hour),
			LogLevel:          "debug",
		},
		Storage: StorageConfig{Path: "/var/lib/dsrnet-sentinel/telemetry.db"},
		Netdev:  NetdevConfig{Enabled: true, Exclude: []string{"eth99"}, ExcludePrefixes: []string{"lab"}},
		Probe: ProbeConfig{
			Enabled:        true,
			MaxConcurrency: 2,
			Targets: []ProbeTarget{
				{Kind: "ping", Address: "1.1.1.1", Count: 5},
				{Kind: "ping", Address: "8.8.8.8", Count: 3},
				{Kind: "dns", Address: "example.com", Resolver: "9.9.9.9"},
				{Kind: "http", Address: "https://example.com"},
			},
		},
		Lan: LanConfig{Enabled: true, ScanInterval: Duration(time.Minute)},
		Geo: GeoConfig{
			RefreshInterval: Duration(time.Hour),
			CacheTTL:        Duration(24 * time.Hour),
			Timeout:         Duration(3 * time.Second),
			Provider:        GeoProviderIPWhoIs,
			BaseURL:         "https://ipwho.is",
		},
		Retention: RetentionConfig{
			MetricsMaxAge: Duration(168 * time.Hour),
			EventsMaxAge:  Duration(720 * time.Hour),
			BatchSize:     1000,
		},
		Privacy: PrivacyConfig{ResolveHostnames: true},
		Alerts: AlertsConfig{
			Enabled:  true,
			Cooldown: Duration(10 * time.Minute),
			Rules: []AlertRule{
				{
					Name: "internet-down", Type: "internet_down", Target: "1.1.1.1",
					FailureThreshold: 3, Severity: "critical", Notifiers: []string{"stdout"},
				},
				{
					Name: "high-latency", Type: "high_latency", Target: "8.8.8.8", ThresholdMS: 150,
					Duration: Duration(2 * time.Minute), Severity: "warning",
					Cooldown: ptr(15 * time.Minute), Notifiers: []string{"stdout"},
				},
				{
					Name: "new-device", Type: "device_new", Severity: "warning",
					Cooldown: ptr(15 * time.Minute), Notifiers: []string{"stdout"},
				},
			},
			Notifiers: NotifiersConfig{
				Stdout: StdoutNotifierConfig{Enabled: true},
				Webhook: WebhookNotifierConfig{
					Enabled: false, URL: "https://example.com/hook", Timeout: Duration(3 * time.Second),
				},
			},
		},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("config mismatch\n got: %+v\nwant: %+v", cfg, want)
	}
	if got := cfg.RuleCooldown(cfg.Alerts.Rules[0]); got != 10*time.Minute {
		t.Errorf("global cooldown = %s, want 10m", got)
	}
	if got := cfg.RuleCooldown(cfg.Alerts.Rules[1]); got != 15*time.Minute {
		t.Errorf("rule cooldown = %s, want 15m", got)
	}
}

func TestLoadMinimalAppliesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join("testdata", "minimal.toml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Default()
	want.Daemon.SampleInterval = Duration(time.Second)
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("config mismatch\n got: %+v\nwant: %+v", cfg, want)
	}
	if len(cfg.Probe.Targets) != 3 {
		t.Errorf("default targets = %d, want 3", len(cfg.Probe.Targets))
	}
}

func TestLoadMissingFileGivesDefault(t *testing.T) {
	for name, path := range map[string]string{
		"empty path":   "",
		"missing file": filepath.Join(t.TempDir(), "nope.toml"),
	} {
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("%s: Load: %v", name, err)
		}
		if !reflect.DeepEqual(cfg, Default()) {
			t.Errorf("%s: want Default()", name)
		}
	}
}

func TestLoadWithPaths(t *testing.T) {
	dir := t.TempDir()
	content := "[daemon]\nsample_interval = \"3s\"\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadWithPaths(fakePaths{cfg: dir, data: dir})
	if err != nil {
		t.Fatalf("LoadWithPaths: %v", err)
	}
	if cfg.Daemon.SampleInterval.Std() != 3*time.Second {
		t.Errorf("sample_interval = %s, want 3s", cfg.Daemon.SampleInterval)
	}
}

func TestExplicitFalseAndEmptyTargetsAreKept(t *testing.T) {
	path := writeConfig(t, `
[netdev]
enabled = false

[probe]
enabled = false

[[probe.targets]]
kind = "dns"
address = "example.org"

[alerts.notifiers.stdout]
enabled = false
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Netdev.Enabled || cfg.Probe.Enabled || cfg.Alerts.Notifiers.Stdout.Enabled {
		t.Errorf("explicit false was overridden by a default: %+v", cfg)
	}
	if len(cfg.Probe.Targets) != 1 || cfg.Probe.Targets[0].Address != "example.org" {
		t.Errorf("targets = %+v, want only example.org", cfg.Probe.Targets)
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	tests := map[string]struct{ content, want string }{
		"syntax error":     {"[daemon\n", "config:"},
		"unknown key":      {"[daemon]\nsample_intervall = \"1s\"\n", "unknown key"},
		"unknown table":    {"[alerts.notifiers.email]\nenabled = true\n", "unknown key"},
		"empty duration":   {"[daemon]\nsample_interval = \"\"\n", "empty duration"},
		"bad duration":     {"[daemon]\nsample_interval = \"soon\"\n", "invalid duration"},
		"duration not str": {"[daemon]\nsample_interval = 5\n", "config:"},
		"invalid value":    {"[daemon]\nlog_level = \"loud\"\n", "config: daemon.log_level"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tc.content))
			if err == nil {
				t.Fatal("Load succeeded, want error")
			}
			if !strings.HasPrefix(err.Error(), "config: ") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want prefix %q and text %q", err, "config: ", tc.want)
			}
		})
	}
}

func validRule() AlertRule {
	return AlertRule{
		Name: "down", Type: RuleInternetDown, Target: "1.1.1.1", FailureThreshold: 3,
		Severity: "critical", Notifiers: []string{"stdout"},
	}
}

func TestValidateRejects(t *testing.T) {
	withRules := func(rules ...AlertRule) func(*Config) {
		return func(c *Config) { c.Alerts.Rules = rules }
	}
	mutateRule := func(f func(*AlertRule)) func(*Config) {
		return func(c *Config) {
			r := validRule()
			f(&r)
			c.Alerts.Rules = []AlertRule{r}
		}
	}
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"bad log_level", func(c *Config) { c.Daemon.LogLevel = "trace" }, "daemon.log_level"},
		{"zero sample_interval", func(c *Config) { c.Daemon.SampleInterval = 0 }, "daemon.sample_interval"},
		{
			"huge sample_interval",
			func(c *Config) { c.Daemon.SampleInterval = Duration(10 * time.Minute) },
			"daemon.sample_interval",
		},
		{"zero probe_interval", func(c *Config) { c.Daemon.ProbeInterval = 0 }, "daemon.probe_interval"},
		{
			"huge probe_interval",
			func(c *Config) { c.Daemon.ProbeInterval = Duration(2 * time.Hour) },
			"daemon.probe_interval",
		},
		{"zero retention_interval", func(c *Config) { c.Daemon.RetentionInterval = 0 }, "daemon.retention_interval"},
		{"read only storage", func(c *Config) { c.Storage.ReadOnly = true }, "storage.read_only"},
		{"zero concurrency", func(c *Config) { c.Probe.MaxConcurrency = 0 }, "probe.max_concurrency"},
		{
			"invalid target kind",
			func(c *Config) { c.Probe.Targets = []ProbeTarget{{Kind: "tcp", Address: "x"}} },
			"probe.targets[0].kind",
		},
		{
			"empty target address",
			func(c *Config) { c.Probe.Targets = []ProbeTarget{{Kind: "ping"}} },
			"probe.targets[0].address",
		},
		{
			"resolver on ping",
			func(c *Config) { c.Probe.Targets = []ProbeTarget{{Kind: "ping", Address: "x", Resolver: "1.1.1.1"}} },
			"probe.targets[0].resolver",
		},
		{
			"negative count",
			func(c *Config) { c.Probe.Targets = []ProbeTarget{{Kind: "ping", Address: "x", Count: -1}} },
			"probe.targets[0].count",
		},
		{
			"count on dns",
			func(c *Config) { c.Probe.Targets = []ProbeTarget{{Kind: "dns", Address: "x", Count: 2}} },
			"probe.targets[0].count",
		},
		{"zero metrics_max_age", func(c *Config) { c.Retention.MetricsMaxAge = 0 }, "retention.metrics_max_age"},
		{"zero events_max_age", func(c *Config) { c.Retention.EventsMaxAge = 0 }, "retention.events_max_age"},
		{"zero batch_size", func(c *Config) { c.Retention.BatchSize = 0 }, "retention.batch_size"},
		{"negative global cooldown", func(c *Config) { c.Alerts.Cooldown = Duration(-time.Second) }, "alerts.cooldown"},
		{
			"invalid rule type",
			mutateRule(func(r *AlertRule) { r.Type = "bogus" }),
			`unsupported rule type "bogus"`,
		},
		{
			"device_new with target",
			mutateRule(func(r *AlertRule) {
				r.Type, r.FailureThreshold = RuleDeviceNew, 0
			}),
			"device_new rules accept only",
		},
		{
			"device_new without notifiers",
			mutateRule(func(r *AlertRule) {
				r.Type, r.Target, r.FailureThreshold, r.Notifiers = RuleDeviceNew, "", 0, nil
			}),
			"device_new rules require at least one notifier",
		},
		{"zero lan scan_interval", func(c *Config) { c.Lan.ScanInterval = 0 }, "lan.scan_interval"},
		{
			"huge lan scan_interval",
			func(c *Config) { c.Lan.ScanInterval = Duration(2 * time.Hour) },
			"lan.scan_interval",
		},
		{"zero geo refresh_interval", func(c *Config) { c.Geo.RefreshInterval = 0 }, "geo.refresh_interval"},
		{
			"huge geo refresh_interval",
			func(c *Config) { c.Geo.RefreshInterval = Duration(25 * time.Hour) },
			"geo.refresh_interval",
		},
		{"zero geo cache_ttl", func(c *Config) { c.Geo.CacheTTL = 0 }, "geo.cache_ttl"},
		{"zero geo timeout", func(c *Config) { c.Geo.Timeout = 0 }, "geo.timeout"},
		{
			"huge geo timeout",
			func(c *Config) { c.Geo.Timeout = Duration(time.Minute) },
			"geo.timeout",
		},
		{"unknown geo provider", func(c *Config) { c.Geo.Provider = "maxmind" }, "geo.provider"},
		{"missing target", mutateRule(func(r *AlertRule) { r.Target = "" }), "alerts.rules[0].target"},
		{
			"missing host",
			mutateRule(func(r *AlertRule) { r.Type, r.Target, r.Host = RuleDNSFailure, "", "" }),
			"alerts.rules[0].host",
		},
		{"zero failure_threshold", mutateRule(func(r *AlertRule) { r.FailureThreshold = 0 }), "failure_threshold"},
		{
			"zero threshold_ms",
			mutateRule(func(r *AlertRule) {
				r.Type, r.FailureThreshold, r.Duration = RuleHighLatency, 0, Duration(time.Minute)
			}),
			"threshold_ms",
		},
		{
			"zero duration",
			mutateRule(func(r *AlertRule) { r.Type, r.FailureThreshold, r.ThresholdMS = RuleHighLatency, 0, 100 }),
			"alerts.rules[0].duration",
		},
		{"empty rule name", mutateRule(func(r *AlertRule) { r.Name = "" }), "alerts.rules[0].name"},
		{"bad severity", mutateRule(func(r *AlertRule) { r.Severity = "panic" }), "alerts.rules[0].severity"},
		{"negative rule cooldown", mutateRule(func(r *AlertRule) { r.Cooldown = ptr(-time.Second) }), "cooldown"},
		{"duplicate names", withRules(validRule(), validRule()), "duplicate rule name"},
		{
			"unknown notifier",
			mutateRule(func(r *AlertRule) { r.Notifiers = []string{"pager"} }),
			`"pager" is not an enabled notifier`,
		},
		{
			"disabled notifier",
			mutateRule(func(r *AlertRule) { r.Notifiers = []string{"webhook"} }),
			`"webhook" is not an enabled notifier`,
		},
		{
			"webhook without url",
			func(c *Config) { c.Alerts.Notifiers.Webhook.Enabled = true },
			"alerts.notifiers.webhook.url",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatal("Validate succeeded, want error")
			}
			if !strings.HasPrefix(err.Error(), "config: ") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want prefix %q and text %q", err, "config: ", tc.want)
			}
		})
	}
}

func TestLoadLanDefaultsAndExplicitFalse(t *testing.T) {
	cfg, err := Load(writeConfig(t, "[lan]\nscan_interval = \"30s\"\ninterface = \"eth0\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Lan.Enabled || cfg.Lan.ScanInterval.Std() != 30*time.Second || cfg.Lan.Interface != "eth0" {
		t.Errorf("lan = %+v, want enabled 30s eth0", cfg.Lan)
	}
	cfg, err = Load(writeConfig(t, "[lan]\nenabled = false\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Lan.Enabled {
		t.Errorf("explicit lan enabled=false was overridden: %+v", cfg.Lan)
	}
	if cfg.Lan.ScanInterval.Std() != time.Minute {
		t.Errorf("default scan_interval = %s, want 1m0s", cfg.Lan.ScanInterval)
	}
}

func TestLoadGeoDefaultsAndExplicitValues(t *testing.T) {
	cfg, err := Load(writeConfig(t, "[geo]\nrefresh_interval = \"1h\"\nprovider = \"ipwho.is\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Geo.RefreshInterval.Std() != time.Hour ||
		cfg.Geo.CacheTTL.Std() != 12*time.Hour ||
		cfg.Geo.Timeout.Std() != 5*time.Second ||
		cfg.Geo.Provider != GeoProviderIPWhoIs {
		t.Errorf("geo = %+v, want 1h/12h/5s/ipwho.is", cfg.Geo)
	}
	// A file without a [geo] section keeps every default.
	cfg, err = Load(writeConfig(t, "[daemon]\nlog_level = \"debug\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Default().Geo
	if cfg.Geo != want {
		t.Errorf("geo = %+v, want defaults %+v", cfg.Geo, want)
	}
}

func TestValidateAcceptsDeviceNewRule(t *testing.T) {
	cfg := Default()
	cfg.Alerts.Rules = []AlertRule{{
		Name: "new-device", Type: RuleDeviceNew, Severity: "warning",
		Cooldown: ptr(15 * time.Minute), Notifiers: []string{"stdout"},
	}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateAcceptsDefaultAndGoodRule(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate: %v", err)
	}
	cfg.Alerts.Rules = []AlertRule{validRule()}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("with a good rule: %v", err)
	}
}

func TestValidateSkipsTargetsWhenProbeDisabled(t *testing.T) {
	cfg := Default()
	cfg.Probe.Enabled = false
	cfg.Probe.Targets = []ProbeTarget{{Kind: "bogus"}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

func TestDurationParsing(t *testing.T) {
	ok := map[string]time.Duration{
		"2s":    2 * time.Second,
		"30m":   30 * time.Minute,
		"6h":    6 * time.Hour,
		"1h30m": 90 * time.Minute,
	}
	for in, want := range ok {
		var d Duration
		if err := d.UnmarshalText([]byte(in)); err != nil {
			t.Errorf("UnmarshalText(%q): %v", in, err)
			continue
		}
		if d.Std() != want {
			t.Errorf("UnmarshalText(%q) = %s, want %s", in, d, want)
		}
	}
	for _, in := range []string{"", "   ", "abc", "10"} {
		var d Duration
		if err := d.UnmarshalText([]byte(in)); err == nil {
			t.Errorf("UnmarshalText(%q) succeeded, want error", in)
		}
	}
}

func TestDurationRoundTrip(t *testing.T) {
	d := Duration(90 * time.Minute)
	text, err := d.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	var back Duration
	if err := back.UnmarshalText(text); err != nil {
		t.Fatal(err)
	}
	if back != d || d.String() != "1h30m0s" {
		t.Errorf("round trip: got %s from %q", back, text)
	}
}

func TestResolvedDBPath(t *testing.T) {
	p := fakePaths{cfg: "/cfg", data: filepath.Join("/data", "dsrnet-sentinel")}
	cfg := Default()
	if got, want := cfg.ResolvedDBPath(p), filepath.Join(p.data, "telemetry.db"); got != want {
		t.Errorf("default path = %q, want %q", got, want)
	}
	cfg.Storage.Path = "/custom/t.db"
	if got := cfg.ResolvedDBPath(p); got != "/custom/t.db" {
		t.Errorf("explicit path = %q", got)
	}
}

// The user-facing reference must always be a valid configuration.
func TestDocsExampleConfigIsValid(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "docs", "example-config.toml"))
	if err != nil {
		t.Fatalf("docs/example-config.toml: %v", err)
	}
	if len(cfg.Alerts.Rules) == 0 {
		t.Error("the example should show at least one alert rule")
	}
}
