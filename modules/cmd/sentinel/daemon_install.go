// modules/cmd/sentinel/daemon_install.go
// The "sentinel daemon install" command: writes, enables and starts the sentineld systemd user unit.
// Usable by any user (no root); depends on spf13/cobra, modules/platform and the helpers in daemon.go and common.go.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// unitPlaceholder stands for the binary path in --print-unit when none is known.
const unitPlaceholder = "<path-to-sentineld>"

type installPayload struct {
	UnitPath      string `json:"unit_path"`
	Installed     bool   `json:"installed"`
	Enabled       bool   `json:"enabled"`
	Running       bool   `json:"running"`
	LingerEnabled bool   `json:"linger_enabled"`
	LingerHint    string `json:"linger_hint,omitempty"`
	ConfigExists  bool   `json:"config_exists"`
	ConfigHint    string `json:"config_hint,omitempty"`
}

func newDaemonInstallCmd() *cobra.Command {
	var (
		binary    string
		printUnit bool
		dryRun    bool
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install and start the sentineld systemd user unit.",
		Long: `Write ~/.config/systemd/user/sentineld.service, reload systemd and enable and
start the service. Running it twice is safe.

sentineld is looked for next to the sentinel binary and then in PATH; use
--binary to name it. The configuration is not read: the unit starts sentineld
with its default configuration lookup.

--print-unit prints the unit and exits; --dry-run shows what would be done.
Neither writes a file nor runs systemctl.

The service only keeps running after logout when linger is enabled; the command
tells you if it is not, but never enables it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			spec := platform.DefaultServiceSpec(unitPlaceholder)

			if printUnit {
				// The unit is only shown, so a missing binary is not an error.
				switch {
				case binary != "":
					if abs, err := filepath.Abs(binary); err == nil {
						spec.ExecStart = abs
					}
				default:
					if found, err := findSentineldBinary(); err == nil {
						spec.ExecStart = found
					}
				}
				_, err := fmt.Fprint(cmd.OutOrStdout(), platform.RenderSystemdUnit(spec))
				if err != nil {
					return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
				}
				return nil
			}

			path, err := resolveBinary(binary)
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			spec.ExecStart = path

			prov, err := detectServiceProvider(cmd)
			if err != nil {
				return err
			}
			unitPath, err := userUnitPathOf()
			if err != nil {
				return err
			}

			if dryRun {
				var b strings.Builder
				b.WriteString("would write unit to: " + unitPath + "\n")
				b.WriteString("would run:\n")
				b.WriteString("  systemctl --user daemon-reload\n")
				b.WriteString("  systemctl --user enable --now " + platform.DefaultServiceName + ".service\n")
				b.WriteString("--- unit content ---\n")
				b.WriteString(platform.RenderSystemdUnit(spec))
				if _, err := fmt.Fprint(cmd.OutOrStdout(), b.String()); err != nil {
					return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
				}
				return nil
			}

			ctx := cmd.Context()
			if err := prov.ServiceMgr.Install(ctx, spec); err != nil {
				return exitErr(exitGeneric, err)
			}

			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			st, _ := prov.ServiceMgr.Status(ctx) // advisory: the install itself succeeded
			linger, _ := platform.LingerEnabled(ctx)
			configPath := filepath.Join(prov.Paths.ConfigDir(), "config.toml")
			payload := installPayload{
				UnitPath:      unitPath,
				Installed:     st.Installed,
				Enabled:       st.Enabled,
				Running:       st.Running,
				LingerEnabled: linger,
				ConfigExists:  fileExists(configPath),
			}
			if !payload.LingerEnabled {
				payload.LingerHint = "the service will stop when you log out; run `loginctl enable-linger $USER` " +
					"and re-login to keep it running after logout"
			}
			if !payload.ConfigExists {
				payload.ConfigHint = fmt.Sprintf("no config at %s; using defaults. "+
					"Copy docs/example-config.toml to %s to customize", configPath, configPath)
			}

			rows := kvRows(
				"unit_path", payload.UnitPath,
				"installed", yesNo(payload.Installed),
				"enabled", yesNo(payload.Enabled),
				"running", yesNo(payload.Running),
				"linger_enabled", yesNo(payload.LingerEnabled),
				"config_exists", yesNo(payload.ConfigExists),
			)
			if payload.LingerHint != "" {
				rows = append(rows, []string{"linger_hint", payload.LingerHint})
			}
			if payload.ConfigHint != "" {
				rows = append(rows, []string{"config_hint", payload.ConfigHint})
			}
			return render(cmd, format, daemonHeader, rows, payload)
		},
	}
	cmd.Flags().StringVar(&binary, "binary", "", "path to the sentineld binary (default: auto-detect)")
	cmd.Flags().BoolVar(&printUnit, "print-unit", false, "print the unit file and exit (no writes, no systemctl)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the actions without writing or executing anything")
	return cmd
}

// resolveBinary returns the absolute path of sentineld: the one named with
// --binary, which must exist, or the auto-detected one.
func resolveBinary(flag string) (string, error) {
	if flag == "" {
		return findSentineldBinary()
	}
	abs, err := filepath.Abs(flag)
	if err != nil {
		return "", fmt.Errorf("binary %q: %w", flag, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("binary %q: %w", flag, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("binary %q is a directory", flag)
	}
	return abs, nil
}
