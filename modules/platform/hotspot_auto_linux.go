// modules/platform/hotspot_auto_linux.go
// Linux backend arbitration: hostapd with root/sudo, or unprivileged NetworkManager shared AP fallback.
// Used by NewHotspotOS and modules/hotspot; depends on hotspot_linux.go and direct nmcli/iw commands.

//go:build linux

package platform

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

const (
	nmHotspotPrefix = "hostpos-wifi-"
	nmRequiredShare = "org.freedesktop.NetworkManager.wifi.share.protected"
	nmRequiredSys   = "org.freedesktop.NetworkManager.settings.modify.system"
	nmRequiredOwn   = "org.freedesktop.NetworkManager.settings.modify.own"
	nmRequiredNet   = "org.freedesktop.NetworkManager.network-control"
)

// autoHotspotOS prefers hostapd when both the daemon and privileges exist and
// otherwise falls back to NetworkManager shared mode through polkit.
type autoHotspotOS struct {
	hostapd *linuxHotspotOS
	nm      *networkManagerOS
}

func newAutoHotspotOS() hotspot.OS {
	return &autoHotspotOS{hostapd: &linuxHotspotOS{}, nm: &networkManagerOS{}}
}

func (a *autoHotspotOS) hostapdReady() bool {
	if _, ok := lookPathExtended("hostapd"); !ok {
		return false
	}
	return privReady() == nil
}

func (a *autoHotspotOS) DetectCapabilities(ctx context.Context, cfg hotspot.Config) (hotspot.Capabilities,
	error) {
	caps, err := a.hostapd.DetectCapabilities(ctx, cfg)
	if err != nil {
		return hotspot.Capabilities{}, err
	}
	if caps.Features == nil {
		caps.Features = map[string]hotspot.Feature{}
	}
	nm := a.nm.probe(ctx)
	caps.Features[hotspot.FeatNetworkManager] = nm
	ready := caps.IsRoot || caps.PasswordlessSudo || caps.CanPrivilege
	switch {
	case caps.Tools["hostapd"].Found && ready:
		caps.Backend = hotspot.BackendHostapd
	case nm.Available():
		caps.Backend = hotspot.BackendNetworkManager
	case caps.Tools["hostapd"].Found:
		caps.Backend = hotspot.BackendHostapd
	}
	return caps, nil
}

func (a *autoHotspotOS) nmActive(ctx context.Context, adapter string) bool {
	if !ifaceNameRE.MatchString(adapter) {
		return false
	}
	st, err := a.nm.Status(ctx, hotspot.Config{Adapter: adapter})
	return err == nil && st.Running
}

func (a *autoHotspotOS) activeBackend(ctx context.Context, adapter string) string {
	if a.hostapd.runningPID() != 0 {
		return hotspot.BackendHostapd
	}
	if a.nmActive(ctx, adapter) {
		return hotspot.BackendNetworkManager
	}
	return ""
}

func (a *autoHotspotOS) Status(ctx context.Context, cfg hotspot.Config) (hotspot.RuntimeStatus, error) {
	if a.hostapd.runningPID() != 0 {
		return a.hostapd.Status(ctx, cfg)
	}
	if nmSt, err := a.nm.Status(ctx, cfg); err == nil && nmSt.Running {
		return nmSt, nil
	}
	return a.hostapd.Status(ctx, cfg)
}

func (a *autoHotspotOS) Start(ctx context.Context, cfg hotspot.Config) error {
	if a.hostapdReady() {
		return a.hostapd.Start(ctx, cfg)
	}
	if a.nm.probe(ctx).Available() {
		return a.nm.Start(ctx, cfg)
	}
	// Preserve the honest hostapd diagnostic (missing tool or permissions).
	return a.hostapd.Start(ctx, cfg)
}

func (a *autoHotspotOS) Stop(ctx context.Context, cfg hotspot.Config) error {
	first := a.hostapd.Stop(ctx, cfg)
	if err := a.nm.Stop(ctx, cfg); err != nil && first == nil {
		first = err
	}
	return first
}

func (a *autoHotspotOS) Kick(ctx context.Context, adapter, mac string) error {
	switch a.activeBackend(ctx, adapter) {
	case hotspot.BackendHostapd:
		return a.hostapd.Kick(ctx, adapter, mac)
	case hotspot.BackendNetworkManager:
		return a.nm.Kick(ctx, adapter, mac)
	}
	return a.hostapd.Kick(ctx, adapter, mac)
}

func (a *autoHotspotOS) DisconnectAll(ctx context.Context, adapter string) error {
	switch a.activeBackend(ctx, adapter) {
	case hotspot.BackendHostapd:
		return a.hostapd.DisconnectAll(ctx, adapter)
	case hotspot.BackendNetworkManager:
		return a.nm.DisconnectAll(ctx, adapter)
	}
	return a.hostapd.DisconnectAll(ctx, adapter)
}

func (a *autoHotspotOS) Stations(ctx context.Context, adapter string, cfg hotspot.Config) ([]hotspot.Station,
	error) {
	if a.activeBackend(ctx, adapter) == hotspot.BackendNetworkManager {
		return a.nm.Stations(ctx, adapter, cfg)
	}
	return a.hostapd.Stations(ctx, adapter, cfg)
}

func (a *autoHotspotOS) DeviceHints(ctx context.Context, adapter string, cfg hotspot.Config) ([]hotspot.Station,
	error) {
	return a.hostapd.DeviceHints(ctx, adapter, cfg)
}

func (a *autoHotspotOS) ApplyBandwidth(ctx context.Context, adapter string, cfg hotspot.BandwidthConfig) error {
	if a.hostapd.runningPID() != 0 {
		return a.hostapd.ApplyBandwidth(ctx, adapter, cfg)
	}
	return &hotspot.StateError{State: hotspot.StateNeedsConfig,
		Detail: "los límites de velocidad requieren hostapd con tc y permisos administrativos"}
}

func (a *autoHotspotOS) ClearBandwidth(ctx context.Context, adapter string) error {
	if a.hostapd.runningPID() != 0 {
		return a.hostapd.ClearBandwidth(ctx, adapter)
	}
	return &hotspot.StateError{State: hotspot.StateNeedsConfig,
		Detail: "los límites de velocidad requieren hostapd con tc y permisos administrativos"}
}

func (a *autoHotspotOS) ApplyDHCP(ctx context.Context, cfg hotspot.Config, reservations []hotspot.Reservation) error {
	if a.hostapd.runningPID() != 0 {
		return a.hostapd.ApplyDHCP(ctx, cfg, reservations)
	}
	if a.nmActive(ctx, cfg.Adapter) {
		if len(reservations) > 0 {
			return &hotspot.StateError{State: hotspot.StateNeedsConfig,
				Detail: "NetworkManager compartido no admite reservas DHCP; usa hostapd+dnsmasq"}
		}
		return nil
	}
	return a.hostapd.ApplyDHCP(ctx, cfg, reservations)
}

func (a *autoHotspotOS) ApplyAccessPolicy(ctx context.Context, cfg hotspot.Config, allow, deny []string,
	whitelistOn bool) error {
	return a.hostapd.ApplyAccessPolicy(ctx, cfg, allow, deny, whitelistOn)
}

func (a *autoHotspotOS) ApplyInternetAccess(ctx context.Context, adapter string, allowInternet,
	localOnly bool) error {
	return a.hostapd.ApplyInternetAccess(ctx, adapter, allowInternet, localOnly)
}

func (a *autoHotspotOS) Vendor(ctx context.Context, mac string) string {
	return a.hostapd.Vendor(ctx, mac)
}

// ---- NetworkManager backend --------------------------------------------------

type networkManagerOS struct{}

func nmConnectionName(adapter string) string { return nmHotspotPrefix + adapter }

func (n *networkManagerOS) probe(ctx context.Context) hotspot.Feature {
	if _, ok := lookPathExtended("nmcli"); !ok {
		return hotspot.Feature{State: hotspot.StateNeedsConfig, Detail: "nmcli (NetworkManager) no está instalado"}
	}
	perms := runHostpos(ctx, "", 4*time.Second, "nmcli", "-t", "general", "permissions")
	if perms.err != nil {
		msg := strings.TrimSpace(perms.stderr)
		if msg == "" {
			msg = perms.err.Error()
		}
		return hotspot.Feature{State: hotspot.StateUnavailable,
			Detail: "no se pudieron consultar los permisos de NetworkManager: " + sanitizeErrorText(msg)}
	}
	if allowed, missing := checkNMPermissions(perms.stdout); !allowed {
		return hotspot.Feature{State: hotspot.StateNeedsPermissions,
			Detail: "NetworkManager no autoriza crear hotspots compartidos (polkit); faltan: " + strings.Join(missing, ", ")}
	}
	gen := runHostpos(ctx, "", 4*time.Second, "nmcli", "-t", "-f", "RUNNING,STATE", "general")
	if gen.err != nil {
		return hotspot.Feature{State: hotspot.StateUnavailable,
			Detail: "NetworkManager no responde: " + sanitizeErrorText(gen.stderr)}
	}
	if !parseNMRunning(gen.stdout) {
		return hotspot.Feature{State: hotspot.StateUnavailable, Detail: "NetworkManager no está en ejecución"}
	}
	return hotspot.Feature{State: hotspot.StateAvailable,
		Detail: "AP compartido mediante NetworkManager sin sudo (perfil " + nmHotspotPrefix + "<adaptador>)"}
}

// checkNMPermissions verifies the polkit answers needed to create and bring up our profile.
func checkNMPermissions(out string) (bool, []string) {
	perms := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		perms[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	required := []struct{ id, short string }{
		{nmRequiredShare, "wifi.share.protected"},
		{nmRequiredSys, "settings.modify.system"},
		{nmRequiredOwn, "settings.modify.own"},
		{nmRequiredNet, "network-control"},
	}
	var missing []string
	for _, r := range required {
		if perms[r.id] != "yes" {
			missing = append(missing, r.short+"="+dashEmpty(perms[r.id]))
		}
	}
	return len(missing) == 0, missing
}

func dashEmpty(s string) string {
	if s == "" {
		return "no"
	}
	return s
}

func parseNMRunning(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		first, _, _ := strings.Cut(strings.TrimSpace(line), ":")
		if strings.EqualFold(strings.TrimSpace(first), "running") {
			return true
		}
	}
	return false
}

func parseNMFieldLines(out string) map[string]string {
	fields := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	return fields
}

// BuildNetworkManagerArgs renders the exact nmcli arguments for a shared WPA2 AP profile.
func BuildNetworkManagerArgs(cfg hotspot.Config) ([]string, error) {
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return nil, fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if err := hotspot.ValidateSSID(cfg.SSID); err != nil {
		return nil, err
	}
	if cfg.Security != hotspot.SecWPA2 {
		return nil, &hotspot.StateError{State: hotspot.StateNeedsConfig,
			Detail: "NetworkManager compartido solo aplica WPA2-PSK; WPA3, mixto y red abierta requieren hostapd"}
	}
	if err := hotspot.ValidatePassphrase(cfg.Security, cfg.SSID, cfg.Passphrase); err != nil {
		return nil, err
	}
	if cfg.Hidden {
		return nil, &hotspot.StateError{State: hotspot.StateNeedsConfig,
			Detail: "el SSID oculto requiere el backend hostapd"}
	}
	bandArg, channel, err := nmBandAndChannel(cfg)
	if err != nil {
		return nil, err
	}
	if v := hotspot.ValidateDHCP(cfg.DHCP); !v.OK() {
		return nil, fmt.Errorf("%w: %s", hotspot.ErrInvalid, strings.Join(v.Errors, "; "))
	}
	gw := net.ParseIP(strings.TrimSpace(cfg.DHCP.Gateway)).To4()
	mask := net.ParseIP(strings.TrimSpace(cfg.DHCP.SubnetMask)).To4()
	if gw == nil || mask == nil {
		return nil, fmt.Errorf("%w: invalid DHCP gateway or mask", hotspot.ErrInvalid)
	}
	ones, _ := net.IPMask(mask).Size()
	if ones < 1 || ones > 30 {
		return nil, fmt.Errorf("%w: unsupported DHCP prefix length %d", hotspot.ErrInvalid, ones)
	}
	addr := fmt.Sprintf("%s/%d", gw.String(), ones)
	dhcpRange := strings.TrimSpace(cfg.DHCP.RangeStart) + "," + strings.TrimSpace(cfg.DHCP.RangeEnd)
	return []string{
		"connection", "add", "type", "wifi", "ifname", cfg.Adapter,
		"con-name", nmConnectionName(cfg.Adapter), "autoconnect", "no",
		"wifi.mode", "ap", "wifi.ssid", cfg.SSID, "wifi.band", bandArg, "wifi.channel", strconv.Itoa(channel),
		"ipv4.method", "shared", "ipv4.addresses", addr,
		"ipv4.shared-dhcp-range", dhcpRange,
		"ipv4.shared-dhcp-lease-time", strconv.Itoa(cfg.DHCP.LeaseMinutes),
		"wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.psk", cfg.Passphrase,
	}, nil
}

func nmBandAndChannel(cfg hotspot.Config) (string, int, error) {
	band := cfg.Band
	channel := cfg.Channel24
	bandArg := "bg"
	switch band {
	case hotspot.Band24:
	case hotspot.Band5:
		bandArg, channel = "a", cfg.Channel5
	case hotspot.BandAuto:
		if cfg.Channel24 == 0 && cfg.Channel5 != 0 {
			bandArg, channel = "a", cfg.Channel5
		}
	case hotspot.BandDual:
		return "", 0, &hotspot.StateError{State: hotspot.StateUnsupported,
			Detail: "NetworkManager compartido configura una radio por interfaz; Dual Band requiere hostapd"}
	default:
		return "", 0, fmt.Errorf("%w: invalid band %q", hotspot.ErrInvalid, band)
	}
	if channel == 0 {
		if bandArg == "a" {
			channel = 36
		} else {
			channel = 6
		}
	}
	if channel < 1 || channel > 233 {
		return "", 0, fmt.Errorf("%w: invalid channel %d", hotspot.ErrInvalid, channel)
	}
	if bandArg == "bg" && channel > 14 {
		return "", 0, fmt.Errorf("%w: channel %d is not a 2.4 GHz channel", hotspot.ErrInvalid, channel)
	}
	return bandArg, channel, nil
}

func (n *networkManagerOS) deleteProfile(ctx context.Context, name string) {
	_ = runHostpos(ctx, "", 8*time.Second, "nmcli", "connection", "delete", "id", name)
}

func (n *networkManagerOS) Start(ctx context.Context, cfg hotspot.Config) error {
	args, err := BuildNetworkManagerArgs(cfg)
	if err != nil {
		return err
	}
	if probe := n.probe(ctx); !probe.Available() {
		return &hotspot.StateError{State: probe.State, Detail: probe.Detail}
	}
	if !containsString(wirelessInterfacesSorted(), cfg.Adapter) {
		return &hotspot.StateError{State: hotspot.StateUnavailable,
			Detail: "la interfaz inalámbrica " + cfg.Adapter + " no está disponible"}
	}
	name := nmConnectionName(cfg.Adapter)
	n.deleteProfile(ctx, name)
	add := runHostpos(ctx, "", 15*time.Second, "nmcli", args...)
	if add.err != nil {
		msg := firstErrorLine(add.stderr)
		if msg == "" {
			msg = add.err.Error()
		}
		return fmt.Errorf("hotspot: NetworkManager no pudo crear el perfil: %s", sanitizeErrorText(msg))
	}
	up := runHostpos(ctx, "", 50*time.Second, "nmcli", "--wait", "45", "connection", "up", "id", name)
	if up.err != nil {
		n.deleteProfile(ctx, name)
		msg := firstErrorLine(up.stderr)
		if msg == "" {
			msg = up.err.Error()
		}
		low := strings.ToLower(msg)
		if strings.Contains(low, "not authorized") || strings.Contains(low, "permission") {
			return &hotspot.StateError{State: hotspot.StateNeedsPermissions,
				Detail: "NetworkManager no autorizó activar el AP: " + sanitizeErrorText(msg)}
		}
		return fmt.Errorf("hotspot: NetworkManager no pudo activar el AP: %s", sanitizeErrorText(msg))
	}
	st, err := n.Status(ctx, cfg)
	if err != nil {
		n.deleteProfile(ctx, name)
		return err
	}
	if !st.Running {
		n.deleteProfile(ctx, name)
		return &hotspot.StateError{State: hotspot.StateUnavailable,
			Detail: "NetworkManager creó el perfil pero el AP no quedó activo en " + cfg.Adapter}
	}
	return nil
}

func (n *networkManagerOS) Stop(ctx context.Context, cfg hotspot.Config) error {
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	name := nmConnectionName(cfg.Adapter)
	show := runHostpos(ctx, "", 3*time.Second, "nmcli", "-t", "-f", "connection.id", "connection", "show", "id", name)
	if show.err != nil {
		return nil
	}
	if st, _ := n.Status(ctx, cfg); st.Running {
		_ = runHostpos(ctx, "", 20*time.Second, "nmcli", "--wait", "15", "connection", "down", "id", name)
	}
	del := runHostpos(ctx, "", 10*time.Second, "nmcli", "connection", "delete", "id", name)
	if del.err != nil {
		still := runHostpos(ctx, "", 3*time.Second, "nmcli", "-t", "-f", "connection.id", "connection", "show", "id", name)
		if still.err == nil {
			msg := firstErrorLine(del.stderr)
			if msg == "" {
				msg = del.err.Error()
			}
			return fmt.Errorf("hotspot: NetworkManager no pudo detener el AP: %s", sanitizeErrorText(msg))
		}
	}
	return nil
}

func (n *networkManagerOS) Status(ctx context.Context, cfg hotspot.Config) (hotspot.RuntimeStatus, error) {
	st := hotspot.RuntimeStatus{Adapter: cfg.Adapter, Backend: hotspot.BackendNetworkManager}
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return st, fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if state := readTrim(filepath.Join("/sys/class/net", cfg.Adapter, "operstate")); state != "" {
		st.InterfaceUp = state == "up" || state == "unknown"
	}
	name := nmConnectionName(cfg.Adapter)
	dev := runHostpos(ctx, "", 4*time.Second, "nmcli", "-t", "-f", "GENERAL.CONNECTION,GENERAL.STATE", "device",
		"show", cfg.Adapter)
	if dev.err != nil {
		return st, nil
	}
	fields := parseNMFieldLines(dev.stdout)
	if fields["GENERAL.CONNECTION"] != name || !nmStateConnected(fields["GENERAL.STATE"]) {
		return st, nil
	}
	st.Running = true
	st.Mode = "ap"
	prof := runHostpos(ctx, "", 4*time.Second, "nmcli", "-t", "-f",
		"802-11-wireless.ssid,802-11-wireless.band,802-11-wireless.channel,connection.timestamp",
		"connection", "show", "id", name)
	if prof.err == nil {
		pf := parseNMFieldLines(prof.stdout)
		st.SSID = pf["802-11-wireless.ssid"]
		st.Channel, _ = strconv.Atoi(pf["802-11-wireless.channel"])
		switch pf["802-11-wireless.band"] {
		case "a":
			st.Band = hotspot.Band5
		case "bg", "b", "g":
			st.Band = hotspot.Band24
		}
		if pf["802-11-wireless.band"] == "" && st.Channel > 0 {
			if st.Channel <= 14 {
				st.Band = hotspot.Band24
			} else {
				st.Band = hotspot.Band5
			}
		}
		if ts, err := strconv.ParseFloat(strings.Fields(pf["connection.timestamp"] + " 0")[0], 64); err == nil &&
			ts > 0 {
			started := time.Unix(int64(ts), 0)
			if !started.After(time.Now()) {
				st.Since = started
				st.UptimeSeconds = int64(time.Since(started).Seconds())
			}
		}
	}
	if st.Band == "" {
		st.Band = hotspot.Band24
	}
	if st.Channel > 0 {
		st.ChannelWidth = 20
		st.FrequencyMHz = channelFrequency(st.Band, st.Channel)
	}
	return st, nil
}

func nmStateConnected(state string) bool {
	f := strings.Fields(state)
	return len(f) > 0 && f[0] == "100"
}

func (n *networkManagerOS) Kick(ctx context.Context, adapter, mac string) error {
	norm, err := hotspot.NormalizeMAC(mac)
	if err != nil {
		return err
	}
	if !ifaceNameRE.MatchString(adapter) {
		return fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if !n.isActive(ctx, adapter) {
		return &hotspot.StateError{State: hotspot.StateUnavailable, Detail: "el hotspot no está activo"}
	}
	res := runHostpos(ctx, "", 3*time.Second, "iw", "dev", adapter, "station", "del", norm)
	if res.err != nil {
		msg := firstErrorLine(res.stderr)
		if msg == "" {
			msg = res.err.Error()
		}
		low := strings.ToLower(msg)
		if strings.Contains(low, "not permitted") || strings.Contains(low, "permission denied") ||
			strings.Contains(low, "operation not permitted") {
			return &hotspot.StateError{State: hotspot.StateNeedsPermissions,
				Detail: "expulsar clientes con iw requiere permisos administrativos: " + sanitizeErrorText(msg)}
		}
		return fmt.Errorf("hotspot: kick %s: %s", norm, sanitizeErrorText(msg))
	}
	return nil
}

func (n *networkManagerOS) isActive(ctx context.Context, adapter string) bool {
	st, err := n.Status(ctx, hotspot.Config{Adapter: adapter})
	return err == nil && st.Running
}

func (n *networkManagerOS) DisconnectAll(ctx context.Context, adapter string) error {
	if !n.isActive(ctx, adapter) {
		return &hotspot.StateError{State: hotspot.StateUnavailable, Detail: "el hotspot no está activo"}
	}
	stations, err := n.Stations(ctx, adapter, hotspot.Config{Adapter: adapter})
	if err != nil {
		return err
	}
	var firstErr error
	for _, st := range stations {
		if err := n.Kick(ctx, adapter, st.MAC); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (n *networkManagerOS) Stations(ctx context.Context, adapter string, cfg hotspot.Config) ([]hotspot.Station,
	error) {
	if !ifaceNameRE.MatchString(adapter) {
		return nil, fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	var stations []hotspot.Station
	if res := runHostpos(ctx, "", 3*time.Second, "iw", "dev", adapter, "station", "dump"); res.err == nil {
		stations = parseStationDump(res.stdout)
	}
	leases := readLeases("/var/lib/NetworkManager/dnsmasq-" + adapter + ".leases")
	hints := map[string]hotspot.Station{}
	if hres := runHostpos(ctx, "", 2*time.Second, "ip", "-4", "neigh", "show", "dev", adapter); hres.err == nil {
		for _, h := range parseNeighbors(hres.stdout) {
			hints[h.MAC] = h
		}
	}
	for i := range stations {
		mac := stations[i].MAC
		if lease, ok := leases[mac]; ok {
			if stations[i].IP == "" {
				stations[i].IP = lease.ip
			}
			if stations[i].Hostname == "" {
				stations[i].Hostname = lease.hostname
			}
		}
		if hint, ok := hints[mac]; ok && stations[i].IP == "" {
			stations[i].IP = hint.IP
		}
	}
	return stations, nil
}
