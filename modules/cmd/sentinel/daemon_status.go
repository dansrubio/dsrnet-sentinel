// modules/cmd/sentinel/daemon_status.go
// The "sentinel daemon status" command: reports the state of the sentineld systemd user unit.
// Usable by any user; depends on spf13/cobra, modules/platform and the helpers in daemon.go and common.go.

package main

import (
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

type daemonStatusPayload struct {
	Installed     bool   `json:"installed"`
	Enabled       bool   `json:"enabled"`
	Running       bool   `json:"running"`
	Detail        string `json:"detail"`
	LingerEnabled bool   `json:"linger_enabled"`
	UnitPath      string `json:"unit_path,omitempty"`
	ConfigExists  bool   `json:"config_exists"`
	ConfigPath    string `json:"config_path"`
	DBExists      bool   `json:"db_exists"`
	DBPath        string `json:"db_path"`
}

func newDaemonStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the state of the sentineld systemd user unit.",
		Long: `Show whether the unit is installed, enabled and running, whether linger is
enabled, and where the configuration and the database are.

It is a query: a unit that is not installed, or a system without systemd, is a
normal answer and exits 0. The database path is the default one; a custom
storage.path in the configuration is not read.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			prov, err := detectServiceProvider(cmd)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			st, err := prov.ServiceMgr.Status(ctx)
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			linger, _ := platform.LingerEnabled(ctx)

			unitPath := ""
			if user, err := userUnitPathOf(); err == nil && fileExists(user) {
				unitPath = user
			} else if sys := platform.SystemUnitPath(platform.DefaultServiceName); fileExists(sys) {
				unitPath = sys
			}
			configPath := filepath.Join(prov.Paths.ConfigDir(), "config.toml")
			dbPath := filepath.Join(prov.Paths.DataDir(), "telemetry.db")

			payload := daemonStatusPayload{
				Installed:     st.Installed,
				Enabled:       st.Enabled,
				Running:       st.Running,
				Detail:        st.Detail,
				LingerEnabled: linger,
				UnitPath:      unitPath,
				ConfigExists:  fileExists(configPath),
				ConfigPath:    configPath,
				DBExists:      fileExists(dbPath),
				DBPath:        dbPath,
			}
			rows := kvRows(
				"installed", yesNo(payload.Installed),
				"enabled", yesNo(payload.Enabled),
				"running", yesNo(payload.Running),
				"detail", payload.Detail,
				"linger_enabled", yesNo(payload.LingerEnabled),
				"unit_path", payload.UnitPath,
				"config_exists", yesNo(payload.ConfigExists),
				"config_path", payload.ConfigPath,
				"db_exists", yesNo(payload.DBExists),
				"db_path", payload.DBPath,
			)
			return render(cmd, format, daemonHeader, rows, payload)
		},
	}
}
