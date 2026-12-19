// modules/cmd/sentinel/common_test.go
// Tests for the shared CLI helpers, plus the fixtures and runner used by every test of this package.
// Used by go test only; depends on modules/store (to seed fixtures), modules/config, modules/domain and spf13/cobra.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// testEnv is an isolated environment: XDG directories and a config file that
// point inside t.TempDir(), so no test touches the real home directory.
type testEnv struct {
	dir     string
	dbPath  string // the database named by the config file; it may not exist yet
	cfgPath string
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg-config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg-data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "xdg-cache"))

	env := testEnv{
		dir:     dir,
		dbPath:  filepath.Join(dir, "telemetry.db"),
		cfgPath: filepath.Join(dir, "config.toml"),
	}
	// A TOML literal string (single quotes) needs no escaping of backslashes.
	if err := os.WriteFile(env.cfgPath, []byte("[storage]\npath = '"+env.dbPath+"'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return env
}

// seed opens the database of env for writing, creating it, and runs fn. This
// is the only place of the tests that writes; the CLI itself never does.
func (e testEnv) seed(t *testing.T, fn func(ctx context.Context, w *store.Writer)) {
	t.Helper()
	st, err := store.Open(e.dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()
	w, err := st.Writer()
	if err != nil {
		t.Fatalf("writer: %v", err)
	}
	if fn != nil {
		fn(context.Background(), w)
	}
}

// seedStandard fills the store with a fresh, known fixture:
//
//   - iface: eth0 (rx 1000, tx 2000; an older sample of 100/200 must lose)
//     and wlan0 (rx 10, tx 20), the newest sample one second ago;
//   - ping: 1.1.1.1 ok with 12.5 ms, 8.8.8.8 down;
//   - events (oldest first): #1 internet_down critical, closed;
//     #2 dns_failure warning, open; #3 internet_down critical, open.
func (e testEnv) seedStandard(t *testing.T) {
	t.Helper()
	now := time.Now().UTC()
	e.seed(t, func(ctx context.Context, w *store.Writer) {
		m := func(age time.Duration, source, name string, labels domain.Labels, v float64) domain.Metric {
			return domain.Metric{Timestamp: now.Add(-age), Source: source, Metric: name, Labels: labels, Value: v}
		}
		eth0, wlan0 := domain.Labels{"iface": "eth0"}, domain.Labels{"iface": "wlan0"}
		batch := []domain.Metric{
			m(3*time.Second, "iface", "rx_rate", eth0, 100),
			m(3*time.Second, "iface", "tx_rate", eth0, 200),
			m(time.Second, "iface", "rx_rate", eth0, 1000),
			m(time.Second, "iface", "tx_rate", eth0, 2000),
			m(time.Second, "iface", "rx_rate", wlan0, 10),
			m(time.Second, "iface", "tx_rate", wlan0, 20),
			m(time.Second, "ping", "ok", domain.Labels{"target": "1.1.1.1"}, 1),
			m(time.Second, "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1", "method": "icmp-udp"}, 12.5),
			m(time.Second, "ping", "ok", domain.Labels{"target": "8.8.8.8"}, 0),
		}
		if _, err := w.WriteMetrics(ctx, batch); err != nil {
			t.Fatalf("write metrics: %v", err)
		}

		id1, err := w.WriteEvent(ctx, domain.Event{
			Type: "internet_down", Severity: domain.SeverityCritical, StartedAt: now.Add(-2 * time.Hour),
			Labels: domain.Labels{"target": "1.1.1.1"}, Payload: map[string]any{"failures": 3},
		})
		if err != nil {
			t.Fatalf("write event 1: %v", err)
		}
		if err := w.CloseEvent(ctx, id1, now.Add(-time.Hour)); err != nil {
			t.Fatalf("close event 1: %v", err)
		}
		for _, ev := range []domain.Event{
			{Type: "dns_failure", Severity: domain.SeverityWarning, StartedAt: now.Add(-30 * time.Minute)},
			{Type: "internet_down", Severity: domain.SeverityCritical, StartedAt: now.Add(-10 * time.Minute)},
		} {
			if _, err := w.WriteEvent(ctx, ev); err != nil {
				t.Fatalf("write event: %v", err)
			}
		}
	})
}

// execCLI runs the CLI against env, like the real binary would.
func execCLI(t *testing.T, env testEnv, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(append([]string{"--config", env.cfgPath}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

func decodeJSON[T any](t *testing.T, s string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, s)
	}
	return v
}

// mustConfig loads the configuration file of env.
func mustConfig(t *testing.T, env testEnv) config.Config {
	t.Helper()
	cfg, err := config.Load(env.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// fakePaths is a platform.Paths for tests that must not call platform.Detect.
type fakePaths struct{ dir string }

func (p fakePaths) ConfigDir() string { return filepath.Join(p.dir, "config") }
func (p fakePaths) DataDir() string   { return filepath.Join(p.dir, "data") }
func (p fakePaths) CacheDir() string  { return filepath.Join(p.dir, "cache") }

// testCmd returns a command with a context, as cobra gives to a running command.
func testCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "test"}
	cmd.SetContext(context.Background())
	return cmd
}

func asCLIError(t *testing.T, err error) *CLIError {
	t.Helper()
	var ce *CLIError
	if !errors.As(err, &ce) {
		t.Fatalf("error %v (%T) is not a *CLIError", err, err)
	}
	return ce
}

func TestLoadConfigAndPathsExplicitFile(t *testing.T) {
	env := newTestEnv(t)
	cfg, p, err := loadConfigAndPaths(testCmd(), &globalFlags{configPath: env.cfgPath})
	if err != nil {
		t.Fatalf("loadConfigAndPaths: %v", err)
	}
	if cfg.Storage.Path != env.dbPath {
		t.Errorf("Storage.Path = %q, want %q", cfg.Storage.Path, env.dbPath)
	}
	if p == nil {
		t.Fatal("paths is nil")
	}
}

func TestLoadConfigAndPathsInvalidConfigIsExit3(t *testing.T) {
	env := newTestEnv(t)
	badTOML := filepath.Join(env.dir, "bad.toml")
	if err := os.WriteFile(badTOML, []byte("this is = = not toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	unknownKey := filepath.Join(env.dir, "unknown.toml")
	if err := os.WriteFile(unknownKey, []byte("[daemon]\nsample_intervall = \"2s\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := map[string]string{
		"missing file":  filepath.Join(env.dir, "does-not-exist.toml"),
		"syntax error":  badTOML,
		"unknown key":   unknownKey,
		"path is a dir": env.dir,
	}
	for name, path := range tests {
		t.Run(name, func(t *testing.T) {
			_, _, err := loadConfigAndPaths(testCmd(), &globalFlags{configPath: path})
			if err == nil {
				t.Fatal("error = nil, want an invalid-config error")
			}
			if ce := asCLIError(t, err); ce.Code != exitConfig {
				t.Errorf("exit code = %d, want %d (%v)", ce.Code, exitConfig, err)
			}
		})
	}
}

func TestLoadConfigAndPathsDefaultLocation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the XDG variables only decide the directories on Linux")
	}
	env := newTestEnv(t)
	cfg, p, err := loadConfigAndPaths(testCmd(), &globalFlags{})
	if err != nil {
		t.Fatalf("loadConfigAndPaths: %v", err)
	}
	if !strings.HasPrefix(p.ConfigDir(), env.dir) || !strings.HasPrefix(p.DataDir(), env.dir) {
		t.Errorf("directories %q and %q are not under the test directory %q", p.ConfigDir(), p.DataDir(), env.dir)
	}
	// No config.toml there: the defaults apply and the database is in the data directory.
	if cfg.Storage.Path != "" || cfg.ResolvedDBPath(p) != filepath.Join(p.DataDir(), "telemetry.db") {
		t.Errorf("unexpected storage settings: path %q, resolved %q", cfg.Storage.Path, cfg.ResolvedDBPath(p))
	}
}

func TestOpenStoreReadOnlyMissingIsExit2(t *testing.T) {
	cfg := config.Default()
	cfg.Storage.Path = filepath.Join(t.TempDir(), "nope", "telemetry.db")

	st, err := openStoreReadOnly(cfg, fakePaths{dir: t.TempDir()})
	if err == nil {
		closeStore(st)
		t.Fatal("error = nil, want an error")
	}
	ce := asCLIError(t, err)
	if ce.Code != exitNoData {
		t.Errorf("exit code = %d, want %d", ce.Code, exitNoData)
	}
	if !strings.Contains(err.Error(), "sentineld") || !strings.Contains(err.Error(), cfg.Storage.Path) {
		t.Errorf("error = %q, want it to name the path and mention sentineld", err)
	}
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("error does not wrap store.ErrNotFound: %v", err)
	}
	if _, statErr := os.Stat(cfg.Storage.Path); statErr == nil {
		t.Error("opening read-only created the database file")
	}
}

func TestOpenStoreReadOnlyUsesDataDirByDefault(t *testing.T) {
	p := fakePaths{dir: t.TempDir()}
	_, err := openStoreReadOnly(config.Default(), p)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(p.DataDir(), "telemetry.db")) {
		t.Errorf("error = %v, want it to name telemetry.db in the data directory", err)
	}
}

func TestOpenStoreReadOnlyRejectsWrites(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, nil)
	cfg := config.Default()
	cfg.Storage.Path = env.dbPath

	st, err := openStoreReadOnly(cfg, fakePaths{dir: env.dir})
	if err != nil {
		t.Fatalf("openStoreReadOnly: %v", err)
	}
	defer closeStore(st)
	if _, err := st.Writer(); !errors.Is(err, store.ErrReadOnly) {
		t.Errorf("Writer() error = %v, want store.ErrReadOnly", err)
	}
	closeStore(nil) // must not panic
}

func TestFormatFor(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    cmdutil.Format
		wantErr bool
	}{
		{"auto in a pipe is json", []string{"probe"}, cmdutil.FormatJSON, false},
		{"explicit auto in a pipe is json", []string{"probe", "--format", "auto"}, cmdutil.FormatJSON, false},
		{"table", []string{"probe", "--format", "table"}, cmdutil.FormatTable, false},
		{"upper case csv", []string{"probe", "--format", "CSV"}, cmdutil.FormatCSV, false},
		{"json", []string{"--format", "json", "probe"}, cmdutil.FormatJSON, false},
		{"invalid", []string{"probe", "--format", "yaml"}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newTestEnv(t)
			var out, errOut bytes.Buffer // buffers are never a terminal
			root := newRootCmd(&out, &errOut)
			var got cmdutil.Format
			root.AddCommand(&cobra.Command{
				Use: "probe",
				RunE: func(cmd *cobra.Command, _ []string) error {
					var err error
					got, err = formatFor(cmd)
					return err
				},
			})
			root.SetArgs(tt.args)
			err := root.Execute()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Execute error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				if ce := asCLIError(t, err); ce.Code != exitGeneric {
					t.Errorf("exit code = %d, want %d", ce.Code, exitGeneric)
				}
				return
			}
			if got != tt.want {
				t.Errorf("format = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewestByLabel(t *testing.T) {
	ms := []domain.Metric{ // newest first, as MetricFilter{Desc: true} returns them
		{Labels: domain.Labels{"iface": "eth0"}, Value: 3},
		{Labels: domain.Labels{"iface": "wlan0"}, Value: 2},
		{Labels: domain.Labels{"iface": "eth0"}, Value: 1},
		{Labels: domain.Labels{"other": "x"}, Value: 9},
	}
	got := newestByLabel(ms, "iface")
	if len(got) != 2 || got["eth0"].Value != 3 || got["wlan0"].Value != 2 {
		t.Errorf("newestByLabel = %v, want eth0=3 and wlan0=2 only", got)
	}
}

func TestWriteJSONError(t *testing.T) {
	err := errors.New(`bad <thing> "quoted"`)

	var buf bytes.Buffer
	writeJSONError(&buf, cmdutil.FormatJSON, err)
	got := decodeJSON[map[string]string](t, buf.String())
	if got["error"] != err.Error() {
		t.Errorf("JSON error = %q, want %q", got["error"], err.Error())
	}

	for _, f := range []cmdutil.Format{cmdutil.FormatTable, cmdutil.FormatCSV, cmdutil.FormatAuto} {
		buf.Reset()
		writeJSONError(&buf, f, err)
		if buf.String() != "error: "+err.Error()+"\n" {
			t.Errorf("format %q: error output = %q", f, buf.String())
		}
	}
}

func TestExitErrHelpers(t *testing.T) {
	base := errors.New("boom")
	tests := []struct {
		err  error
		code int
	}{
		{exitErr(7, base), 7},
		{errNoData("nothing"), exitNoData},
		{errConfig(base), exitConfig},
		{errNetwork(base), exitNetwork},
	}
	for _, tt := range tests {
		if ce := asCLIError(t, tt.err); ce.Code != tt.code {
			t.Errorf("%v: code = %d, want %d", tt.err, ce.Code, tt.code)
		}
	}
	if !errors.Is(errConfig(base), base) {
		t.Error("errConfig does not unwrap to the original error")
	}
	if exitNoData != 2 || exitConfig != 3 || exitNetwork != 4 || exitGeneric != 1 {
		t.Error("exit codes differ from design rule 10 (1 generic, 2 no data, 3 config, 4 network)")
	}
}

// The CLI must never write to the database: no source file of this package may
// open the store for writing or ask for a Writer.
func TestSourcesNeverWriteToTheStore(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob: %v (%d files)", err, len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"store.Open(", ".Writer()", "store.Writer"} {
			if strings.Contains(string(data), banned) {
				t.Errorf("%s uses %q; the CLI must only use store.OpenReadOnly", f, banned)
			}
		}
	}
}
