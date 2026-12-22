// modules/app/main.go
// Entry point of the native desktop GUI: loads the configuration like the CLI and opens the window.
// Used by end users (make app / sentinel gui); depends on prefs.go, i18n.go, modules/config, modules/dashboard, modules/platform, modules/store and the minimal GTK binding (gtkui).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// appID is the desktop application id of the GUI.
const appID = "io.github.dansrubio.dsrnet-sentinel"

// version is the application version shown in Configuration & About; it is
// overridden at link time when available (-X main.version=...).
var version = "dev"

// missingDBError reports an absent database; the window translates it.
type missingDBError struct{ path string }

func (e missingDBError) Error() string { return langEN.t("error.noDB", e.path) }

func main() {
	configPath := flag.String("config", "", "configuration file (default: XDG config directory)")
	flag.Parse()
	if err := run(*configPath); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	ctx := context.Background()
	prov, err := platform.Detect(ctx)
	if err != nil {
		return err
	}
	p := prov.Paths
	if p == nil {
		return errors.New("platform: no application directories available")
	}

	var cfg config.Config
	if configPath != "" {
		if _, statErr := os.Stat(configPath); statErr != nil {
			if errors.Is(statErr, fs.ErrNotExist) {
				return fmt.Errorf("config: %q: file not found", configPath)
			}
			return fmt.Errorf("config: %q: %w", configPath, statErr)
		}
		cfg, err = config.Load(configPath)
	} else {
		cfg, err = config.LoadWithPaths(p)
	}
	if err != nil {
		return err
	}

	prefsPath := filepath.Join(p.ConfigDir(), prefsFile)
	userPrefs, err := loadPrefs(prefsPath, detectLang(os.Getenv))
	if err != nil {
		// Preferences are cosmetic: report and start with the defaults.
		fmt.Fprintln(os.Stderr, "warning:", err)
	}

	a := &app{prefs: userPrefs, prefsPath: prefsPath, dbPath: cfg.ResolvedDBPath(p), dataDir: p.DataDir(), prov: prov, cfg: cfg, tryOpen: func() (*store.Store, *dashboard.Loader, error) {
		path := cfg.ResolvedDBPath(p)
		st, err := store.OpenReadOnly(path)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, nil, missingDBError{path}
			}
			return nil, nil, err
		}
		loader, err := dashboard.NewLoader(dashboard.LoaderOptions{
			Reader: st.Reader(), StorePath: path, Interfaces: platform.ListInterfaces,
		})
		if err != nil {
			_ = st.Close()
			return nil, nil, err
		}
		return st, loader, nil
	}}

	gtkApp := gtkui.NewApplication(appID)
	gtkApp.ConnectActivate(func() {
		if a.win == nil {
			a.buildWindow(gtkApp)
		}
	})
	// Only argv[0] is passed: our own flags (for example --config) are not
	// meant for GTK's option parser.
	os.Exit(gtkApp.Run([]string{os.Args[0]}))
	return nil
}
