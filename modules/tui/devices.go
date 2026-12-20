// modules/tui/devices.go
// Devices tab renderer: devices present in the newest LAN scan.
// Depends only on the styles and snapshot structs of this package.
package tui

import (
	"fmt"
	"strings"
)

// renderDevices draws the Devices tab from the snapshot.
func renderDevices(m Model) string {
	if m.devices.Err != nil {
		return styleError.Render("devices error: " + m.devices.Err.Error())
	}
	if len(m.devices.Rows) == 0 {
		return styleEmpty.Render("no devices discovered")
	}
	lines := []string{"MAC                IP              IFACE   HOSTNAME          VENDOR            LAST SEEN"}
	for _, r := range m.devices.Rows {
		lines = append(lines, fmt.Sprintf("%-17s  %-15s  %-6s  %-16s  %-16s  %s",
			r.MAC, dash(r.IP), dash(r.Iface), dash(r.Hostname), dash(r.Vendor),
			r.LastSeen.Format("15:04:05")))
	}
	return strings.Join(lines, "\n")
}

// dash renders "-" for empty table cells.
func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
