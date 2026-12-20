// modules/cmd/sentinel/devices.go
// The "sentinel devices" command: devices present in the most recent LAN scans stored by sentineld.
// Usable by any user; depends on spf13/cobra, modules/cmdutil, modules/store and the helpers in common.go.

package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

const (
	// defaultDevicesSince is the default lookback window for the last scan.
	defaultDevicesSince = 5 * time.Minute
	// devicesScanLimit bounds how many device_present metrics are read back.
	devicesScanLimit = 5000
)

type deviceRow struct {
	MAC      string    `json:"mac"`
	IP       string    `json:"ip"`
	Iface    string    `json:"iface"`
	Hostname string    `json:"hostname,omitempty"`
	Vendor   string    `json:"vendor,omitempty"`
	LastSeen time.Time `json:"last_seen"`
}

type devicesPayload struct {
	Since   time.Time   `json:"since"`
	Count   int         `json:"count"`
	Devices []deviceRow `json:"devices"`
}

func newDevicesCmd(g *globalFlags) *cobra.Command {
	var iface string
	var since time.Duration
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "List devices discovered on the LAN from recent scans.",
		Long: `List the devices that were present in the most recent LAN scans recorded by
sentineld. It reads the device_present metrics in the store; the newest sample
of each MAC address decides whether the device is currently present.

The --since window (default 5m) bounds how far back to look, and --iface
restricts the listing to one interface. Devices carry a hostname and a vendor
only when the matching privacy options were enabled while scanning.

Exits with code 2 when there is no device data in the window.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			if since <= 0 {
				return exitErr(exitGeneric, errors.New("--since must be greater than 0"))
			}
			cfg, p, err := loadConfigAndPaths(cmd, g)
			if err != nil {
				return err
			}
			st, err := openStoreReadOnly(cfg, p)
			if err != nil {
				return err
			}
			defer closeStore(st)

			ctx := cmd.Context()
			now := time.Now().UTC()
			windowStart := now.Add(-since)

			ms, err := st.Reader().LatestMetrics(ctx, store.MetricFilter{
				Source: "lan", Metric: "device_present",
				Since: windowStart, Desc: true, Limit: devicesScanLimit,
			})
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			if len(ms) == 0 {
				return errNoData("no device data (has sentineld run with [lan].enabled=true?)")
			}

			newest := newestByLabel(ms, "mac")
			devices := make([]deviceRow, 0, len(newest))
			for mac, m := range newest {
				if m.Value < 0.5 {
					continue
				}
				if iface != "" && m.Labels.Get("iface") != iface {
					continue
				}
				devices = append(devices, deviceRow{
					MAC:      mac,
					IP:       m.Labels.Get("ip"),
					Iface:    m.Labels.Get("iface"),
					Hostname: m.Labels.Get("hostname"),
					Vendor:   m.Labels.Get("vendor"),
					LastSeen: m.Timestamp.UTC(),
				})
			}
			slices.SortFunc(devices, func(a, b deviceRow) int { return cmp.Compare(a.MAC, b.MAC) })
			if len(devices) == 0 {
				return errNoData(fmt.Sprintf("no devices present in the last %s", cmdutil.FormatDuration(since)))
			}

			payload := devicesPayload{Since: windowStart, Count: len(devices), Devices: devices}
			header := []string{"MAC", "IP", "IFACE", "HOSTNAME", "VENDOR", "LAST SEEN"}
			rows := make([][]string, 0, len(devices))
			for _, d := range devices {
				rows = append(rows, []string{
					d.MAC, d.IP, d.Iface, d.Hostname, d.Vendor,
					d.LastSeen.Format(time.RFC3339),
				})
			}
			return render(cmd, format, header, rows, payload)
		},
	}
	cmd.Flags().StringVar(&iface, "iface", "", "only show devices seen on this interface")
	cmd.Flags().DurationVar(&since, "since", defaultDevicesSince, "lookback window for the last scan (for example 5m, 1h)")
	return cmd
}
