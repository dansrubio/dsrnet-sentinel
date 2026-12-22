// modules/platform/wifi_linux.go
// Linux Wi-Fi interface and scan inspection using sysfs, /proc/net/wireless, iw and nmcli.
// Used by Detect on Linux; depends on arp_linux.go (commandEnv), modules/domain and os/exec.

//go:build linux

package platform

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	sysClassNet     = "/sys/class/net"
	procNetWireless = "/proc/net/wireless"
	wifiLinkTimeout = 3 * time.Second
	wifiScanTimeout = 12 * time.Second
)

// linuxWifiInspector implements WifiInspector on Linux. Missing hardware yields
// an empty interface list; scans fall back from iw to nmcli and map common
// permission or interface-down failures to sentinel errors.
type linuxWifiInspector struct{}

var _ WifiInspector = (*linuxWifiInspector)(nil)

// NewWifiInspector returns the Linux Wi-Fi inspector.
func NewWifiInspector() WifiInspector { return &linuxWifiInspector{} }

// Interfaces returns the wireless interfaces and their current link status.
func (w *linuxWifiInspector) Interfaces(ctx context.Context) ([]domain.WifiInterface, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("wifi interfaces: %w", err)
	}
	names := wirelessInterfaceNames()
	if len(names) == 0 {
		return []domain.WifiInterface{}, nil
	}
	procStats := map[string]wifiProcStat{}
	if data, err := os.ReadFile(procNetWireless); err == nil {
		procStats = parseProcNetWireless(data)
	}
	out := make([]domain.WifiInterface, 0, len(names))
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("wifi interfaces: %w", err)
		}
		info := domain.WifiInterface{Name: name, Quality: -1}
		if mac, err := os.ReadFile(filepath.Join(sysClassNet, name, "address")); err == nil {
			info.MAC = strings.TrimSpace(string(mac))
		}
		if state, err := os.ReadFile(filepath.Join(sysClassNet, name, "operstate")); err == nil {
			s := strings.TrimSpace(string(state))
			info.Up = s == "up" || s == "unknown" || s == "dormant"
		}
		if st, ok := procStats[name]; ok {
			if st.Quality >= 0 {
				info.Quality = clampQuality(st.Quality)
			}
			if st.SignalDBM != 0 {
				info.SignalDBM = st.SignalDBM
				info.Quality = qualityFromDBM(st.SignalDBM)
			}
		}
		linkCtx, cancel := context.WithTimeout(ctx, wifiLinkTimeout)
		outLink, err := runWifiCommand(linkCtx, "iw", "dev", name, "link")
		cancel()
		if ctx.Err() != nil {
			return nil, fmt.Errorf("wifi interfaces: %w", ctx.Err())
		}
		if err == nil {
			link := parseIwLink(outLink)
			if link.Connected {
				info.Connected = true
				info.SSID = link.SSID
				info.BSSID = link.BSSID
				info.FrequencyMHz = link.FrequencyMHz
				info.Channel = frequencyToChannel(link.FrequencyMHz)
				if link.SignalDBM != 0 {
					info.SignalDBM = link.SignalDBM
					info.Quality = qualityFromDBM(link.SignalDBM)
				}
				info.BitrateMbps = link.BitrateMbps
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// Scan returns the networks visible from iface. It tries iw first and falls
// back to nmcli when iw is unavailable or refuses the scan.
func (w *linuxWifiInspector) Scan(ctx context.Context, iface string) ([]domain.WifiNetwork, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("wifi scan: %w", err)
	}
	iface = strings.TrimSpace(iface)
	if iface == "" || strings.ContainsAny(iface, " \t\r\n") {
		return nil, fmt.Errorf("wifi scan: invalid interface %q", iface)
	}
	if state, err := os.ReadFile(filepath.Join(sysClassNet, iface, "operstate")); err == nil {
		s := strings.TrimSpace(string(state))
		if s == "down" || s == "notpresent" {
			return nil, fmt.Errorf("wifi scan %s: %w", iface, ErrWifiDown)
		}
	}
	scanCtx, cancel := context.WithTimeout(ctx, wifiScanTimeout)
	defer cancel()

	iwOut, iwErr := runWifiCommand(scanCtx, "iw", "dev", iface, "scan")
	if iwErr == nil {
		return parseIwScan(iwOut), nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("wifi scan %s: %w", iface, ctx.Err())
	}
	if scanCtx.Err() != nil {
		return nil, fmt.Errorf("wifi scan %s: %w", iface, context.DeadlineExceeded)
	}

	nmOut, nmErr := runWifiCommand(scanCtx, "nmcli", "-t", "-f",
		"SSID,BSSID,CHAN,FREQ,SIGNAL,SECURITY", "device", "wifi", "list", "--rescan", "yes")
	if nmErr == nil {
		return parseNmcliWifi(nmOut), nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("wifi scan %s: %w", iface, ctx.Err())
	}
	combined := strings.ToLower(errorText(iwErr) + " " + errorText(nmErr))
	switch {
	case strings.Contains(combined, "network is down"),
		strings.Contains(combined, "rf-kill"),
		strings.Contains(combined, "rfkill"),
		strings.Contains(combined, "not possible due to"):
		return nil, fmt.Errorf("wifi scan %s: %w", iface, ErrWifiDown)
	case strings.Contains(combined, "operation not permitted"),
		strings.Contains(combined, "permission denied"),
		strings.Contains(combined, "insufficient privileges"),
		strings.Contains(combined, "not authorized"),
		strings.Contains(combined, "access denied"):
		return nil, fmt.Errorf("wifi scan %s: %w", iface, ErrWifiPermission)
	}
	return nil, fmt.Errorf("wifi scan %s: %w", iface, iwErr)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// runWifiCommand runs one Wi-Fi helper with the extended PATH.
func runWifiCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = commandEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s: %w: %s", name, err, clipWifiOutput(msg))
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

func clipWifiOutput(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		return s[:240] + "…"
	}
	return s
}

// sysfsWirelessNames lists /sys/class/net entries with a phy80211 or wireless marker.
func sysfsWirelessNames(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		dir := filepath.Join(root, entry.Name())
		if isWirelessSysfs(dir) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

func isWirelessSysfs(dir string) bool {
	for _, marker := range []string{"phy80211", "wireless"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}

// wirelessInterfaceNames merges sysfs and /proc/net/wireless interface names.
func wirelessInterfaceNames() []string {
	seen := map[string]struct{}{}
	for _, name := range sysfsWirelessNames(sysClassNet) {
		seen[name] = struct{}{}
	}
	if data, err := os.ReadFile(procNetWireless); err == nil {
		for name := range parseProcNetWireless(data) {
			seen[name] = struct{}{}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// wifiProcStat is the per-interface data parsed from /proc/net/wireless.
type wifiProcStat struct {
	Quality   int
	SignalDBM int
}

// parseProcNetWireless parses the two header lines and interface rows of
// /proc/net/wireless, keeping quality and signal level.
func parseProcNetWireless(data []byte) map[string]wifiProcStat {
	out := map[string]wifiProcStat{}
	for i, raw := range strings.Split(string(data), "\n") {
		if i < 2 {
			continue
		}
		fields := strings.Fields(raw)
		if len(fields) < 4 {
			continue
		}
		name := strings.TrimSuffix(fields[0], ":")
		if name == "" {
			continue
		}
		out[name] = wifiProcStat{
			Quality:   clampQuality(parseLeadingInt(fields[2])),
			SignalDBM: parseLeadingInt(fields[3]),
		}
	}
	return out
}

// wifiLinkInfo is the result of parsing `iw dev <iface> link`.
type wifiLinkInfo struct {
	Connected    bool
	SSID         string
	BSSID        string
	FrequencyMHz int
	SignalDBM    int
	BitrateMbps  float64
}

// parseIwLink parses the output of `iw dev <iface> link`.
func parseIwLink(data []byte) wifiLinkInfo {
	var info wifiLinkInfo
	var tx, rx float64
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "Connected to "):
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				info.BSSID = strings.ToLower(fields[2])
				info.Connected = true
			}
		case strings.HasPrefix(line, "SSID:"):
			info.SSID = strings.TrimSpace(strings.TrimPrefix(line, "SSID:"))
		case strings.HasPrefix(line, "freq:"):
			info.FrequencyMHz = parseLeadingInt(strings.TrimPrefix(line, "freq:"))
		case strings.HasPrefix(line, "signal:"):
			info.SignalDBM = parseLeadingInt(strings.TrimPrefix(line, "signal:"))
		case strings.HasPrefix(line, "tx bitrate:"):
			tx = parseLeadingFloat(strings.TrimPrefix(line, "tx bitrate:"))
		case strings.HasPrefix(line, "rx bitrate:"):
			rx = parseLeadingFloat(strings.TrimPrefix(line, "rx bitrate:"))
		}
	}
	if !info.Connected {
		return wifiLinkInfo{}
	}
	info.BitrateMbps = max(tx, rx)
	return info
}

// scanBuilder accumulates one BSS block of `iw scan`.
type scanBuilder struct {
	net        domain.WifiNetwork
	hasRSN     bool
	hasWPA     bool
	hasPrivacy bool
	rsnSAE     bool
	rsnPSK     bool
	rsnOWE     bool
	rsnEAP     bool
}

// parseIwScan parses the BSS blocks of `iw dev <iface> scan` output.
func parseIwScan(data []byte) []domain.WifiNetwork {
	var out []domain.WifiNetwork
	var cur *scanBuilder
	flush := func() {
		if cur == nil {
			return
		}
		cur.net.Security = wifiSecurity(cur)
		cur.net.Channel = frequencyToChannel(cur.net.FrequencyMHz)
		if cur.net.SignalDBM != 0 {
			cur.net.Quality = qualityFromDBM(cur.net.SignalDBM)
		} else {
			cur.net.Quality = -1
		}
		out = append(out, cur.net)
		cur = nil
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "BSS ") {
			flush()
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			mac := fields[1]
			if i := strings.IndexByte(mac, '('); i >= 0 {
				mac = mac[:i]
			}
			cur = &scanBuilder{net: domain.WifiNetwork{
				BSSID: strings.ToLower(mac), Quality: -1,
			}}
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case strings.HasPrefix(line, "freq:"):
			cur.net.FrequencyMHz = parseLeadingInt(strings.TrimPrefix(line, "freq:"))
		case strings.HasPrefix(line, "signal:"):
			cur.net.SignalDBM = parseLeadingInt(strings.TrimPrefix(line, "signal:"))
		case strings.HasPrefix(line, "SSID:"):
			cur.net.SSID = strings.TrimSpace(strings.TrimPrefix(line, "SSID:"))
		case strings.HasPrefix(line, "capability:"):
			if strings.Contains(line, "Privacy") {
				cur.hasPrivacy = true
			}
		case strings.HasPrefix(line, "RSN:"):
			cur.hasRSN = true
		case strings.HasPrefix(line, "WPA:"):
			cur.hasWPA = true
		}
		if cur.hasRSN || cur.hasWPA {
			if strings.Contains(line, "SAE") {
				cur.rsnSAE = true
			}
			if strings.Contains(line, "OWE") && cur.hasRSN {
				cur.rsnOWE = true
			}
			if strings.Contains(line, "PSK") {
				cur.rsnPSK = true
			}
			if strings.Contains(line, "802.1X") || strings.Contains(line, "EAP") {
				cur.rsnEAP = true
			}
		}
	}
	flush()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SignalDBM != out[j].SignalDBM {
			return out[i].SignalDBM > out[j].SignalDBM
		}
		if out[i].SSID != out[j].SSID {
			return out[i].SSID < out[j].SSID
		}
		return out[i].BSSID < out[j].BSSID
	})
	return out
}

// wifiSecurity maps the parsed capability flags of one BSS to a token.
func wifiSecurity(b *scanBuilder) string {
	switch {
	case b.hasRSN:
		switch {
		case b.rsnEAP:
			return "enterprise"
		case b.rsnSAE && b.rsnPSK:
			return "wpa2/wpa3"
		case b.rsnSAE:
			return "wpa3"
		case b.rsnOWE:
			return "owe"
		default:
			return "wpa2"
		}
	case b.hasWPA:
		if b.rsnEAP {
			return "enterprise"
		}
		return "wpa"
	case b.hasPrivacy:
		return "wep"
	default:
		return "open"
	}
}

// parseNmcliWifi parses `nmcli -t -f SSID,BSSID,CHAN,FREQ,SIGNAL,SECURITY` rows.
func parseNmcliWifi(data []byte) []domain.WifiNetwork {
	var out []domain.WifiNetwork
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := splitNmcliLine(line)
		if len(fields) < 6 {
			continue
		}
		freq := parseLeadingInt(fields[3])
		channel := parseLeadingInt(fields[2])
		if channel == 0 {
			channel = frequencyToChannel(freq)
		}
		q := clampQuality(parseLeadingInt(fields[4]))
		if q < 0 {
			q = 0
		}
		out = append(out, domain.WifiNetwork{
			SSID:         fields[0],
			BSSID:        strings.ToLower(strings.TrimSpace(fields[1])),
			FrequencyMHz: freq,
			Channel:      channel,
			SignalDBM:    qualityToDBM(q),
			Quality:      q,
			Security:     normalizeNmcliSecurity(fields[5]),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Quality != out[j].Quality {
			return out[i].Quality > out[j].Quality
		}
		if out[i].SSID != out[j].SSID {
			return out[i].SSID < out[j].SSID
		}
		return out[i].BSSID < out[j].BSSID
	})
	return out
}

// splitNmcliLine splits a terse nmcli row on unescaped colons.
func splitNmcliLine(line string) []string {
	var fields []string
	var cur strings.Builder
	escaped := false
	for _, r := range line {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		switch r {
		case '\\':
			escaped = true
		case ':':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if escaped {
		cur.WriteRune('\\')
	}
	fields = append(fields, cur.String())
	return fields
}

// normalizeNmcliSecurity maps nmcli security descriptions to the shared tokens.
func normalizeNmcliSecurity(s string) string {
	u := strings.ToUpper(strings.TrimSpace(s))
	if u == "" || u == "--" || u == "NONE" {
		return "open"
	}
	hasEAP := strings.Contains(u, "802.1X") || strings.Contains(u, "EAP")
	hasOWE := strings.Contains(u, "OWE")
	hasWPA3 := strings.Contains(u, "WPA3") || strings.Contains(u, "SAE")
	hasWPA2 := strings.Contains(u, "WPA2")
	hasWPA := strings.Contains(u, "WPA") && !hasWPA2 && !hasWPA3
	hasWEP := strings.Contains(u, "WEP")
	switch {
	case hasEAP:
		return "enterprise"
	case hasOWE:
		return "owe"
	case hasWPA3 && hasWPA2:
		return "wpa2/wpa3"
	case hasWPA3:
		return "wpa3"
	case hasWPA2:
		return "wpa2"
	case hasWPA:
		return "wpa"
	case hasWEP:
		return "wep"
	default:
		return "open"
	}
}

// frequencyToChannel converts a center frequency in MHz to its Wi-Fi channel.
func frequencyToChannel(freq int) int {
	switch {
	case freq == 2484:
		return 14
	case freq >= 2412 && freq <= 2472:
		return (freq - 2407) / 5
	case freq >= 5000 && freq <= 5895:
		return (freq - 5000) / 5
	case freq >= 5955 && freq <= 7115:
		return (freq - 5950) / 5
	default:
		return 0
	}
}

// qualityFromDBM estimates a 0..100 quality percentage from RSSI dBm.
func qualityFromDBM(dbm int) int {
	if dbm == 0 {
		return -1
	}
	q := 2 * (dbm + 100)
	if q < 0 {
		return 0
	}
	if q > 100 {
		return 100
	}
	return q
}

// qualityToDBM approximates RSSI dBm from a 0..100 quality percentage.
func qualityToDBM(q int) int {
	q = clampQuality(q)
	if q < 0 {
		q = 0
	}
	return q/2 - 100
}

func clampQuality(q int) int {
	if q < 0 {
		return -1
	}
	if q > 100 {
		return 100
	}
	return q
}

func parseLeadingInt(s string) int {
	return int(math.Round(parseLeadingFloat(s)))
}

func parseLeadingFloat(s string) float64 {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(fields[0], "."), 64)
	if err != nil {
		return 0
	}
	return v
}
