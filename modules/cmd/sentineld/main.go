// modules/cmd/sentineld/main.go
// Entry point of the sentineld daemon: flags, configuration, logging, wiring, signals and exit codes.
// Usable by any user; depends on modules/config, modules/daemon, modules/alerts, modules/platform,
// modules/store, modules/geo and modules/domain (only to convert rule severities).

// Command sentineld is the dsrnet-sentinel daemon.
//
// Exit codes: 0 success (or a clean stop by signal), 1 any other failure,
// 2 invalid command line or configuration.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/alerts"
	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/daemon"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

// Exit codes.
const (
	exitOK     = 0
	exitError  = 1
	exitConfig = 2
)

// closeTimeout bounds how long shutdown waits for the alert engine.
const closeTimeout = 5 * time.Second

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run is the testable entry point. Alert notifications go to stdout; logs and
// errors go to stderr.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sentineld", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "", "path of the configuration file (default: config.toml in the config directory)")
	foreground := fs.Bool("foreground", false, "log as text instead of JSON")
	once := fs.Bool("once", false, "run one sampling, probing and retention cycle and exit")
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitConfig // Parse has already printed the error and the usage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "sentineld: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return exitConfig
	}
	if *showVersion {
		fmt.Fprintln(stdout, "dsrnet-sentinel sentineld", version)
		return exitOK
	}

	signals := append([]os.Signal{os.Interrupt}, registerExtraSignals()...)
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()

	p, err := platform.Detect(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "detect:", err)
		return exitError
	}
	var cfg config.Config
	if *configPath != "" {
		cfg, err = config.Load(*configPath)
	} else {
		cfg, err = config.LoadWithPaths(p.Paths)
	}
	if err != nil {
		fmt.Fprintln(stderr, err) // already starts with "config: "
		return exitConfig
	}

	logger := newLogger(cfg.Daemon.LogLevel, *foreground, stderr)
	slog.SetDefault(logger)
	return serve(ctx, cfg, p, logger, *once, stdout, stderr)
}

// serve opens the store, wires the alert engine and the daemon, and runs them.
// The store is opened here and closed last, after the daemon and the engine.
func serve(ctx context.Context, cfg config.Config, p platform.Provider, logger *slog.Logger,
	once bool, stdout, stderr io.Writer) int {
	st, err := store.Open(cfg.ResolvedDBPath(p.Paths))
	if err != nil {
		fmt.Fprintln(stderr, "store:", err)
		return exitError
	}
	defer func() { _ = st.Close() }()

	var (
		eng  *alerts.Engine
		sink daemon.AlertSink // stays a nil interface when alerts are off
	)
	if cfg.Alerts.Enabled {
		if eng, err = newEngine(cfg, st, logger, stdout); err != nil {
			fmt.Fprintln(stderr, "alerts:", err)
			return exitError
		}
		sink = eng
	}
	shutdownEngine := func() {
		if eng == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		if err := eng.Close(ctx); err != nil {
			logger.Warn("closing the alert engine failed", "error", err)
		}
	}

	d, err := daemon.New(daemon.Options{
		Config:      cfg,
		Logger:      logger,
		Clock:       time.Now,
		Store:       st,
		NetCounters: p.NetCounters,
		ICMP:        p.ICMP,
		DNS:         p.DNS,
		HTTP:        p.HTTP,
		ARPScanner:  p.ARP,
		DeviceInfo:  p.DeviceInfo,
		GeoProvider: geo.NewIPWhoisProvider(geo.Options{
			Timeout: cfg.Geo.Timeout.Std(),
			BaseURL: cfg.Geo.BaseURL,
		}),
		AlertSink: sink,
	})
	if err != nil {
		shutdownEngine()
		fmt.Fprintln(stderr, err)
		return exitError
	}

	if once {
		err = d.RunOnce(ctx)
	} else {
		err = d.Run(ctx)
	}
	// Order matters: the daemon closes the engine, which ends its open events
	// in the store; the deferred st.Close runs after both.
	_ = d.Close() // logs its own failures
	shutdownEngine()

	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(stderr, "sentineld:", err)
		return exitError
	}
	return exitOK
}

// newEngine builds the alert engine on the writer of st. The notifiers named in
// the rules are checked by config.Validate and again by alerts.New.
func newEngine(cfg config.Config, st *store.Store, logger *slog.Logger, stdout io.Writer) (*alerts.Engine, error) {
	writer, err := st.Writer()
	if err != nil {
		return nil, err
	}
	notifiers := make(map[string]alerts.Notifier)
	if cfg.Alerts.Notifiers.Stdout.Enabled {
		notifiers[config.NotifierStdout] = alerts.NewStdoutNotifier(stdout)
	}
	if wh := cfg.Alerts.Notifiers.Webhook; wh.Enabled {
		notifiers[config.NotifierWebhook] = alerts.NewWebhookNotifier(wh.URL, wh.Timeout.Std())
	}
	return alerts.New(alerts.Options{
		Rules:     buildRules(cfg),
		Writer:    writer,
		Reader:    st.Reader(),
		Notifiers: notifiers,
		Logger:    logger,
		Clock:     time.Now,
	})
}

// buildRules converts the configured rules, resolving each rule's cooldown.
func buildRules(cfg config.Config) []alerts.Rule {
	rules := make([]alerts.Rule, len(cfg.Alerts.Rules))
	for i, r := range cfg.Alerts.Rules {
		rules[i] = alerts.Rule{
			Name:             r.Name,
			Type:             alerts.RuleType(r.Type),
			Target:           r.Target,
			Host:             r.Host,
			FailureThreshold: r.FailureThreshold,
			ThresholdMS:      r.ThresholdMS,
			Duration:         r.Duration.Std(),
			Severity:         domain.Severity(r.Severity),
			Cooldown:         cfg.RuleCooldown(r),
			Notifiers:        slices.Clone(r.Notifiers),
		}
	}
	return rules
}

// newLogger returns a text logger for foreground runs and a JSON logger otherwise.
func newLogger(level string, foreground bool, w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: levelFrom(level)}
	if foreground {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}

// levelFrom maps a configured log level to a slog level; unknown names mean info.
func levelFrom(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}
