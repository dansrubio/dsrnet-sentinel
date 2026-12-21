// modules/cmd/sentinel/daemon_uninstall.go
// The "sentinel daemon uninstall" command: stops and removes the sentineld systemd user unit, optionally its data.
// Usable by any user (no root); depends on spf13/cobra, modules/platform and the helpers in daemon.go and common.go.

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

type uninstallPayload struct {
	UnitRemoved  bool     `json:"unit_removed"`
	DBRemoved    bool     `json:"db_removed"`
	CacheRemoved bool     `json:"cache_removed"`
	Purged       bool     `json:"purged"`
	RemovedPaths []string `json:"removed_paths"`
}

func newDaemonUninstallCmd() *cobra.Command {
	var purge bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Stop and remove the sentineld systemd user unit.",
		Long: `Stop and disable the service and remove ~/.config/systemd/user/sentineld.service.
Running it when nothing is installed is safe.

--purge also deletes the database (telemetry.db and its -shm and -wal files)
from the data directory and the cache directory. The configuration file is
never removed. The database path is the default one: a custom storage.path
in the configuration is not read and not deleted.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			prov, err := detectServiceProvider(cmd)
			if err != nil {
				return err
			}
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			unitPath, err := userUnitPathOf()
			if err != nil {
				return err
			}
			unitExisted := fileExists(unitPath)

			if err := prov.ServiceMgr.Uninstall(cmd.Context()); err != nil {
				return exitErr(exitGeneric, err)
			}

			payload := uninstallPayload{Purged: purge, RemovedPaths: []string{}}
			if unitExisted && !fileExists(unitPath) {
				payload.UnitRemoved = true
				payload.RemovedPaths = append(payload.RemovedPaths, unitPath)
			}
			if purge {
				if err := purgeData(prov.Paths.DataDir(), prov.Paths.CacheDir(), &payload); err != nil {
					return exitErr(exitGeneric, err)
				}
			}

			rows := kvRows(
				"unit_removed", yesNo(payload.UnitRemoved),
				"db_removed", yesNo(payload.DBRemoved),
				"cache_removed", yesNo(payload.CacheRemoved),
				"purged", yesNo(payload.Purged),
			)
			for _, p := range payload.RemovedPaths {
				rows = append(rows, []string{"removed", p})
			}
			return render(cmd, format, daemonHeader, rows, payload)
		},
	}
	cmd.Flags().BoolVar(&purge, "purge", false, "also remove the database (telemetry.db*) and the cache directory")
	return cmd
}

// purgeData removes the database files from dataDir and, when it is the
// application's own directory, cacheDir. It records what it removed in out.
func purgeData(dataDir, cacheDir string, out *uninstallPayload) error {
	for _, name := range []string{"telemetry.db", "telemetry.db-shm", "telemetry.db-wal"} {
		path := filepath.Join(dataDir, name)
		err := os.Remove(path)
		switch {
		case err == nil:
			out.DBRemoved = true
			out.RemovedPaths = append(out.RemovedPaths, path)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("purge: %w", err)
		}
	}
	// Be conservative with a recursive delete: only the application's own directory.
	if filepath.Base(cacheDir) == appDirName {
		if _, err := os.Stat(cacheDir); err == nil {
			if err := os.RemoveAll(cacheDir); err != nil {
				return fmt.Errorf("purge: %w", err)
			}
			out.CacheRemoved = true
			out.RemovedPaths = append(out.RemovedPaths, cacheDir)
		}
	}
	return nil
}
