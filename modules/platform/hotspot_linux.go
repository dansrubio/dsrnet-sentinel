// modules/platform/hotspot_linux.go
// Linux backend for HostPOS WiFi: capability detection, hostapd, dnsmasq, nftables, tc and iw.
// Used by NewHotspotOS and modules/hotspot; depends on modules/hotspot, arp_linux.go, wifi_linux.go and os/exec.

//go:build linux

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

const (
	hostapdConfPath = "/etc/hostapd/hostpos-wifi.conf"
	hostapdPidPath  = "/run/hostpos-hostapd.pid"
	hostapdState    = "/run/hostpos-wifi.json"
	dnsmasqConfPath = "/etc/dnsmasq.d/hostpos-wifi.conf"
	dnsmasqPidPath  = "/run/hostpos-dnsmasq.pid"
	dnsmasqLeases   = "/var/lib/misc/hostpos-wifi.leases"
	hostapdCtrlDir  = "/var/run/hostapd"
	hostapdCliPath  = "/usr/sbin/hostapd_cli"
	hostapdDefaults = "/etc/hostapd/hostpos-wifi.conf"
)

var ifaceNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)

type linuxHotspotOS struct {
	mu     sync.Mutex
	vendor map[string]string
}

// NewHotspotOS returns the Linux implementation of the hotspot OS backend.
func NewHotspotOS() hotspot.OS { return newAutoHotspotOS() }

// ---- command helpers -------------------------------------------------------

type cmdResult struct {
	stdout string
	stderr string
	err    error
}

func lookPathExtended(name string) (string, bool) {
	if strings.ContainsRune(name, os.PathSeparator) {
		if st, err := os.Stat(name); err == nil && !st.IsDir() {
			return name, true
		}
		return "", false
	}
	for _, dir := range strings.Split(os.Getenv("PATH")+":/usr/sbin:/sbin:/usr/local/sbin:/usr/local/bin:/usr/bin:/bin", ":") {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, true
		}
	}
	return "", false
}

func runHostpos(ctx context.Context, stdin string, timeout time.Duration, name string, args ...string) cmdResult {
	path, ok := lookPathExtended(name)
	if !ok {
		return cmdResult{err: &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: name + " no está instalado"}}
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, path, args...)
	cmd.Env = commandEnv()
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return cmdResult{stdout: out.String(), stderr: errb.String(), err: err}
}

func privReady() error {
	if os.Geteuid() == 0 {
		return nil
	}
	res := runHostpos(context.Background(), "", 2*time.Second, "sudo", "-n", "true")
	if res.err != nil {
		return &hotspot.StateError{State: hotspot.StateNeedsPermissions, Detail: "se requiere ejecutar como root o tener sudo sin contraseña"}
	}
	return nil
}

func privRun(ctx context.Context, stdin string, timeout time.Duration, name string, args ...string) cmdResult {
	if os.Geteuid() != 0 {
		if _, ok := lookPathExtended("sudo"); !ok {
			return cmdResult{err: &hotspot.StateError{State: hotspot.StateNeedsPermissions, Detail: "sudo no está disponible"}}
		}
		return runHostpos(ctx, stdin, timeout, "sudo", append([]string{"-n", name}, args...)...)
	}
	return runHostpos(ctx, stdin, timeout, name, args...)
}

func privWriteFile(ctx context.Context, path string, data []byte, mode os.FileMode) error {
	if err := privReady(); err != nil {
		return err
	}
	if os.Geteuid() == 0 {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("hotspot: create config dir: %w", err)
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, data, mode); err != nil {
			return fmt.Errorf("hotspot: write config: %w", err)
		}
		return os.Rename(tmp, path)
	}
	res := privRun(ctx, string(data), 5*time.Second, "tee", path)
	if res.err != nil {
		return fmt.Errorf("hotspot: write %s: %w: %s", path, res.err, strings.TrimSpace(res.stderr))
	}
	_ = privRun(ctx, "", 5*time.Second, "chmod", strconv.FormatUint(uint64(mode.Perm()), 8), path)
	return nil
}

func pidFromFile(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 {
		return 0
	}
	return pid
}

func processAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

// ---- capability detection ---------------------------------------------------

func toolInfo(name string, versionArgs ...string) hotspot.ToolInfo {
	path, ok := lookPathExtended(name)
	if !ok {
		return hotspot.ToolInfo{Name: name}
	}
	ti := hotspot.ToolInfo{Name: name, Found: true, Path: path}
	if len(versionArgs) > 0 {
		res := runHostpos(context.Background(), "", 1500*time.Millisecond, path, versionArgs...)
		out := res.stdout
		if strings.TrimSpace(out) == "" {
			out = res.stderr
		}
		ti.Version = firstLine(out)
	}
	return ti
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 90 {
		s = s[:90]
	}
	return strings.TrimSpace(s)
}

func serviceState(name string) string {
	res := runHostpos(context.Background(), "", 1500*time.Millisecond, "systemctl", "is-active", name)
	state := strings.TrimSpace(res.stdout)
	if state == "" && res.err != nil {
		if _, ok := lookPathExtended("systemctl"); !ok {
			return "unknown"
		}
		if state == "" {
			state = "inactive"
		}
	}
	return state
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func osPrettyName() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			v := strings.TrimPrefix(line, "PRETTY_NAME=")
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

func driverOf(iface string) string {
	link, err := os.Readlink(filepath.Join("/sys/class/net", iface, "device", "driver"))
	if err != nil {
		return ""
	}
	return filepath.Base(link)
}

func adapterMetadata(a *hotspot.Adapter, iface string) {
	base := filepath.Join("/sys/class/net", iface)
	a.State = readTrim(filepath.Join(base, "operstate"))
	if a.State == "" {
		a.State = "unknown"
	}
	a.MAC = strings.ToLower(readTrim(filepath.Join(base, "address")))
	a.Driver = driverOf(iface)
	if a.Driver != "" {
		a.DriverVersion = readTrim(filepath.Join("/sys/module", a.Driver, "version"))
	}
	devPath := filepath.Join(base, "device")
	vendorID := strings.ToLower(strings.TrimSpace(readTrim(filepath.Join(devPath, "vendor"))))
	deviceID := strings.ToLower(strings.TrimSpace(readTrim(filepath.Join(devPath, "device"))))
	modalias := readTrim(filepath.Join(devPath, "modalias"))
	if vendorID != "" {
		a.Vendor = pciVendorName(vendorID)
		if a.Vendor == "" {
			a.Vendor = "PCI " + vendorID
		}
	}
	if deviceID != "" {
		a.Model = "PCI " + vendorID + ":" + deviceID
	}
	if modalias != "" {
		a.Chipset = modalias
	}
}

func pciVendorName(id string) string {
	switch strings.TrimPrefix(strings.ToLower(id), "0x") {
	case "8086":
		return "Intel"
	case "10ec":
		return "Realtek"
	case "14e4":
		return "Broadcom"
	case "168c":
		return "Qualcomm Atheros"
	case "14c3":
		return "MediaTek"
	case "1814":
		return "Ralink"
	case "11ab":
		return "Marvell"
	}
	return ""
}

func wirelessInterfacesSorted() []string {
	names := wirelessInterfaceNames()
	sort.Strings(names)
	return names
}

func (l *linuxHotspotOS) DetectCapabilities(ctx context.Context, cfg hotspot.Config) (hotspot.Capabilities, error) {
	caps := hotspot.Capabilities{
		OS:       osPrettyName(),
		Kernel:   readTrim("/proc/sys/kernel/osrelease"),
		IsRoot:   os.Geteuid() == 0,
		Tools:    map[string]hotspot.ToolInfo{},
		Services: map[string]string{},
	}
	priv := privReady() == nil
	caps.PasswordlessSudo = priv && !caps.IsRoot
	caps.CanPrivilege = priv
	caps.Tools["hostapd"] = toolInfo("hostapd", "-v")
	caps.Tools["hostapd_cli"] = toolInfo("hostapd_cli", "-v")
	caps.Tools["dnsmasq"] = toolInfo("dnsmasq", "--version")
	caps.Tools["tc"] = toolInfo("tc", "-V")
	caps.Tools["nft"] = toolInfo("nft", "--version")
	caps.Tools["iw"] = toolInfo("iw", "--version")
	caps.Tools["ip"] = toolInfo("ip", "-V")
	caps.Tools["nmcli"] = toolInfo("nmcli", "-v")
	caps.Services["hostapd"] = serviceState("hostapd")
	caps.Services["dnsmasq"] = serviceState("dnsmasq")
	caps.Services["NetworkManager"] = serviceState("NetworkManager")

	adapterNames := wirelessInterfacesSorted()
	for _, iface := range adapterNames {
		adapter := hotspot.Adapter{
			Name: iface, Features: map[string]hotspot.Feature{},
			InterfaceType: "wifi",
		}
		adapterMetadata(&adapter, iface)
		if caps.Tools["iw"].Found {
			if info, ok, err := l.iwDevInfo(ctx, iface); err == nil && ok {
				adapter.PHY = info.phy
				if info.typeName != "" {
					adapter.InterfaceType = info.typeName
				}
			}
		}
		if adapter.PHY != "" && caps.Tools["iw"].Found {
			res := runHostpos(ctx, "", 3*time.Second, "iw", "phy", adapter.PHY, "info")
			if res.err == nil {
				phy := parseIWPhyInfo(res.stdout)
				applyPhyToAdapter(&adapter, phy, caps)
			} else {
				adapter.Features[hotspot.FeatAP] = hotspot.Feature{
					State: hotspot.StateUnavailable, Detail: "no se pudo leer iw phy " + adapter.PHY,
				}
			}
		} else if !caps.Tools["iw"].Found {
			adapter.Features[hotspot.FeatAP] = hotspot.Feature{
				State: hotspot.StateNeedsConfig, Detail: "iw no está instalado para inspeccionar el adaptador",
			}
		}
		caps.Adapters = append(caps.Adapters, adapter)
	}
	if cfg.Adapter != "" {
		caps.SelectedAdapter = cfg.Adapter
	}
	return caps, nil
}

func applyPhyToAdapter(a *hotspot.Adapter, phy phyInfo, caps hotspot.Capabilities) {
	a.SupportedModes = append([]string(nil), phy.modes...)
	a.MaxAPInterfaces = phy.maxAPInterfaces
	hasAP := false
	for _, m := range phy.modes {
		if m == "AP" {
			hasAP = true
			break
		}
	}
	a.SupportsAP = hasAP && phy.supportsStartAP
	a.Bands = append([]hotspot.BandCapability(nil), phy.bands...)
	a.TxPowerConfigurable = phy.txPowerConfigurable
	if !hasAP || !phy.supportsStartAP {
		detail := "el controlador no anuncia modo AP"
		if hasAP {
			detail = "el controlador no anuncia el comando start_ap"
		}
		a.Features[hotspot.FeatAP] = hotspot.Feature{State: hotspot.StateUnsupported, Detail: detail}
	} else {
		a.Features[hotspot.FeatAP] = hotspot.Feature{State: hotspot.StateAvailable}
		a.Features[hotspot.FeatWPA2] = hotspot.Feature{State: hotspot.StateAvailable}
		// SAE/WPA3 requires hostapd support; its service feature is propagated by the manager.
		a.Features[hotspot.FeatWPA3] = hotspot.Feature{State: hotspot.StateAvailable}
		a.Features[hotspot.FeatMixed] = hotspot.Feature{State: hotspot.StateAvailable}
		a.Features[hotspot.FeatOpen] = hotspot.Feature{State: hotspot.StateAvailable}
		a.Features[hotspot.FeatAccessControl] = hotspot.Feature{State: hotspot.StateAvailable}
		a.Features[hotspot.FeatClientIsolation] = hotspot.Feature{State: hotspot.StateAvailable}
		a.Features[hotspot.FeatRSSI] = hotspot.Feature{State: hotspot.StateAvailable}
	}
	checkBand := func(band string, key string) hotspot.Feature {
		bc, ok := a.BandCapability(band)
		if !ok {
			return hotspot.Feature{State: hotspot.StateUnsupported, Detail: "banda " + band + " GHz no soportada"}
		}
		usable := 0
		for _, ch := range bc.Channels {
			if !ch.Disabled && !ch.NoIR {
				usable++
			}
		}
		if usable == 0 {
			detail := "todos los canales de " + band + " GHz están deshabilitados o sin radiación (No-IR)"
			if band == hotspot.Band5 {
				detail = "ningún canal de 5 GHz es utilizable ahora mismo (No-IR / radar / deshabilitado)"
			}
			return hotspot.Feature{State: hotspot.StateUnavailable, Detail: detail}
		}
		return hotspot.Feature{State: hotspot.StateAvailable}
	}
	a.Features[hotspot.FeatBand24] = checkBand(hotspot.Band24, hotspot.FeatBand24)
	a.Features[hotspot.FeatBand5] = checkBand(hotspot.Band5, hotspot.FeatBand5)
	dual := hotspot.Feature{State: hotspot.StateUnsupported, Detail: "el adaptador no combina dos AP en dos canales simultáneos"}
	if a.SupportsDualBand {
		if a.Features[hotspot.FeatBand24].Available() && a.Features[hotspot.FeatBand5].Available() {
			dual = hotspot.Feature{State: hotspot.StateAvailable}
		} else {
			dual = hotspot.Feature{State: hotspot.StateUnavailable, Detail: "Dual Band requiere canales utilizables en 2.4 y 5 GHz"}
		}
	}
	a.Features[hotspot.FeatDualBand] = dual
	tx := hotspot.Feature{State: hotspot.StateUnsupported, Detail: "el controlador no permite cambiar la potencia por interfaz"}
	if a.TxPowerConfigurable && caps.Tools["iw"].Found {
		if caps.CanPrivilege {
			tx = hotspot.Feature{State: hotspot.StateAvailable}
		} else {
			tx = hotspot.Feature{State: hotspot.StateNeedsPermissions, Detail: "cambiar la potencia con iw requiere permisos de administrador"}
		}
	} else if a.TxPowerConfigurable {
		tx = hotspot.Feature{State: hotspot.StateNeedsConfig, Detail: "se necesita iw para cambiar la potencia de transmisión"}
	}
	a.Features[hotspot.FeatTxPower] = tx
	for _, bc := range a.Bands {
		_ = bc
	}
}

// iwDevInfoResult is the minimal `iw dev <iface> info` data used for adapter selection.
type iwDevInfoResult struct {
	phy      string
	typeName string
}

func (l *linuxHotspotOS) iwDevInfo(ctx context.Context, iface string) (iwDevInfoResult, bool, error) {
	res := runHostpos(ctx, "", 2*time.Second, "iw", "dev", iface, "info")
	if res.err != nil {
		return iwDevInfoResult{}, false, res.err
	}
	return parseIWDevInfo(res.stdout), true, nil
}

func parseIWDevInfo(out string) iwDevInfoResult {
	var r iwDevInfoResult
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "wiphy" {
			r.phy = "phy" + f[1]
		}
		if len(f) >= 2 && f[0] == "type" {
			r.typeName = f[1]
		}
	}
	return r
}

// parseIWPhyInfo extracts interface modes, bands, channels, widths, standards and combinations.
func parseIWPhyInfo(out string) phyInfo {
	info := phyInfo{widthsByBand: map[string]bool{}, vhtWidthHint: map[string]bool{}, channelWidthLine: map[string]string{}}
	section := ""
	curBand := ""
	curCap := ""
	var comboLines []string
	var currentCombo *ifaceCombo
	flushCombo := func() {
		if currentCombo != nil && currentCombo.text != "" {
			comboLines = append(comboLines, currentCombo.text)
		}
		currentCombo = nil
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if line == "Supported interface modes:" {
			section = "modes"
			continue
		}
		if strings.HasPrefix(line, "Band ") {
			section = "band"
			curBand = ""
			curCap = ""
			bandFields := strings.Fields(line)
			if len(bandFields) < 2 {
				continue
			}
			switch strings.TrimSuffix(bandFields[1], ":") {
			case "1":
				curBand = hotspot.Band24
			case "2":
				curBand = hotspot.Band5
			case "4":
				curBand = "6"
			}
			continue
		}
		if strings.HasPrefix(line, "Capabilities:") {
			curCap = "capabilities"
			continue
		}
		if strings.HasPrefix(line, "Supported commands:") {
			section = "commands"
			continue
		}
		if strings.HasPrefix(line, "valid interface combinations:") {
			section = "combos"
			continue
		}
		if strings.HasPrefix(line, "Supported TX frame types:") ||
			strings.HasPrefix(line, "Supported RX frame types:") ||
			strings.HasPrefix(line, "Device supports") ||
			strings.HasPrefix(line, "Maximum associated stations") ||
			strings.HasPrefix(line, "Fragmentation threshold") {
			section = "misc"
			flushCombo()
		}
		switch section {
		case "modes":
			if strings.HasPrefix(line, "*") {
				m := strings.TrimSpace(strings.TrimPrefix(line, "*"))
				if m != "" {
					info.modes = append(info.modes, m)
				}
			} else {
				section = ""
			}
		case "commands":
			if strings.HasPrefix(line, "start_ap") || strings.Contains(line, " start_ap") {
				info.supportsStartAP = true
			}
			if strings.HasPrefix(line, "Supported") && !strings.HasPrefix(line, "Supported commands:") {
				section = ""
			}
		case "band":
			if curCap == "capabilities" {
				if strings.Contains(line, "HT20/HT40") || strings.Contains(line, "HT20") {
					info.markStandard(curBand, hotspot.StandardN)
					info.ensureBand(curBand, freqLabel(curBand))
					for i := range info.bands {
						if info.bands[i].Band == curBand {
							info.bands[i].WidthsMHz = appendUniqueInt(info.bands[i].WidthsMHz, 20)
							info.bands[i].WidthsMHz = appendUniqueInt(info.bands[i].WidthsMHz, 40)
						}
					}
				}
				if strings.Contains(line, "VHT Capabilities") {
					info.markStandard(curBand, hotspot.StandardAC)
					info.vhtWidthHint[curBand] = true
				}
				if strings.Contains(line, "HE Iftypes") || strings.Contains(line, "HE Capabilities") {
					info.markStandard(curBand, hotspot.StandardAX)
				}
				if strings.Contains(line, "Supported Channel Width:") {
					info.channelWidthLine[curBand] = line
				}
				if strings.HasPrefix(line, "*") || strings.Contains(line, "Frequencies:") {
					curCap = ""
				} else {
					continue
				}
			}
			if strings.HasPrefix(line, "*") {
				if ch, ok := parseFreqLine(line); ok {
					b := bandFromFreqLine(line)
					if b == "" {
						b = curBand
					}
					info.addChannel(b, ch)
				}
			}
		case "combos":
			if strings.HasPrefix(line, "*") {
				flushCombo()
				currentCombo = &ifaceCombo{text: line}
			} else if currentCombo != nil {
				currentCombo.text += " " + line
			}
		}
		if strings.Contains(line, "per-vif TX power setting") {
			info.txPowerConfigurable = true
		}
		if strings.HasPrefix(line, "Maximum associated stations in AP mode:") {
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Maximum associated stations in AP mode:"))); err == nil {
				info.maxStations = n
			}
		}
	}
	flushCombo()
	// Finalise VHT widths and band capability metadata from collected flags.
	for bi := range info.bands {
		b := &info.bands[bi]
		if info.vhtWidthHint[b.Band] {
			b.WidthsMHz = appendUniqueInt(b.WidthsMHz, 80)
		}
		if len(b.WidthsMHz) > 0 {
			sort.Ints(b.WidthsMHz)
		}
		if len(b.Standards) > 0 {
			sort.Strings(b.Standards)
		}
	}
	for _, c := range comboLines {
		info.combos = append(info.combos, parseComboLine(c))
	}
	for _, c := range info.combos {
		if c.ap > info.maxAPInterfaces {
			info.maxAPInterfaces = c.ap
		}
		if c.ap >= 2 && c.channels >= 2 {
			info.dualBandCapable = true
		}
	}
	if info.maxStations > 0 {
		// keep for diagnostics; the AP limit is exposed via adapter metadata
	}
	return info
}

type phyInfo struct {
	modes               []string
	supportsStartAP     bool
	bands               []hotspot.BandCapability
	maxAPInterfaces     int
	dualBandCapable     bool
	txPowerConfigurable bool
	maxStations         int
	widthsByBand        map[string]bool
	vhtWidthHint        map[string]bool
	channelWidthLine    map[string]string
	combos              []ifaceCombo
}

type ifaceCombo struct {
	text     string
	ap       int
	channels int
}

func parseComboLine(text string) ifaceCombo {
	c := ifaceCombo{text: text}
	for start := 0; start < len(text); {
		i := strings.Index(text[start:], "#{")
		if i < 0 {
			break
		}
		i += start
		rest := text[i+2:]
		end := strings.Index(rest, "}")
		if end < 0 {
			break
		}
		names := rest[:end]
		tail := rest[end+1:]
		limit := 0
		if le := strings.Index(tail, "<="); le >= 0 {
			limit = leadingInt(strings.TrimSpace(tail[le+2:]))
		}
		for _, n := range strings.Split(names, ",") {
			if strings.TrimSpace(n) == "AP" {
				if limit > c.ap {
					c.ap = limit
				}
			}
		}
		start = i + 2 + end + 1
	}
	if i := strings.Index(text, "#channels"); i >= 0 {
		tail := text[i:]
		if le := strings.Index(tail, "<="); le >= 0 {
			c.channels = leadingInt(strings.TrimSpace(tail[le+2:]))
		}
	}
	return c
}

func leadingInt(s string) int {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

func (p *phyInfo) ensureBand(band, freq string) *hotspot.BandCapability {
	for i := range p.bands {
		if p.bands[i].Band == band {
			return &p.bands[i]
		}
	}
	p.bands = append(p.bands, hotspot.BandCapability{Band: band, Frequency: freq})
	return &p.bands[len(p.bands)-1]
}

func (p *phyInfo) markStandard(band, std string) {
	if band == "" {
		return
	}
	b := p.ensureBand(band, freqLabel(band))
	b.Standards = appendUniqueString(b.Standards, std)
	if p.widthsByBand == nil {
		p.widthsByBand = map[string]bool{}
	}
	_ = p.widthsByBand
}

func (p *phyInfo) addChannel(band string, ch hotspot.ChannelInfo) {
	if band == "" {
		return
	}
	b := p.ensureBand(band, freqLabel(band))
	for _, existing := range b.Channels {
		if existing.Number == ch.Number {
			return
		}
	}
	b.Channels = append(b.Channels, ch)
}

func appendUniqueString(list []string, v string) []string {
	for _, s := range list {
		if s == v {
			return list
		}
	}
	return append(list, v)
}

func appendUniqueInt(list []int, v int) []int {
	for _, n := range list {
		if n == v {
			return list
		}
	}
	return append(list, v)
}

func freqLabel(band string) string {
	switch band {
	case hotspot.Band24:
		return "2.4 GHz"
	case hotspot.Band5:
		return "5 GHz"
	}
	return "6 GHz"
}

func bandFromFreqLine(line string) string {
	mhz := 0
	f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "*"))
	if len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil {
			mhz = int(v)
		}
	}
	return hotspot.BandForFrequency(mhz)
}

func parseFreqLine(line string) (hotspot.ChannelInfo, bool) {
	var ch hotspot.ChannelInfo
	f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "*"))
	if len(f) < 3 {
		return ch, false
	}
	freq, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return ch, false
	}
	// Channel number is inside square brackets: [1]
	lb, rb := strings.Index(line, "["), strings.Index(line, "]")
	if lb < 0 || rb <= lb {
		return ch, false
	}
	num, err := strconv.Atoi(strings.TrimSpace(line[lb+1 : rb]))
	if err != nil {
		return ch, false
	}
	ch.Number = num
	ch.FrequencyMHz = int(freq)
	ch.Disabled = strings.Contains(line, "(disabled)")
	ch.NoIR = strings.Contains(line, "(no IR)") || strings.Contains(line, "no IR")
	ch.MaxWidthMHz = 20
	if idx := strings.Index(line, "("); idx >= 0 {
		rest := line[idx:]
		if dbmIdx := strings.Index(rest, "dBm)"); dbmIdx > 0 {
			p := strings.TrimSpace(rest[1:dbmIdx])
			if pv, err := strconv.ParseFloat(p, 64); err == nil {
				// Store max power in band capability later; channel keeps only geometry.
				_ = pv
			}
		}
	}
	return ch, true
}

// channelWidthDefaults sets widths for each band from observed capability markers.
func fillBandWidths(bands []hotspot.BandCapability, widths map[string][]int) {
	for i := range bands {
		if w, ok := widths[bands[i].Band]; ok {
			bands[i].WidthsMHz = append([]int(nil), w...)
		}
	}
}

// ---- status and service control --------------------------------------------

type runtimeMeta struct {
	Adapter   string    `json:"adapter"`
	StartedAt time.Time `json:"started_at"`
	Backend   string    `json:"backend"`
}

func (l *linuxHotspotOS) runningPID() int {
	pid := pidFromFile(hostapdPidPath)
	if pid != 0 && processAlive(pid) {
		return pid
	}
	return 0
}

func (l *linuxHotspotOS) Status(ctx context.Context, cfg hotspot.Config) (hotspot.RuntimeStatus, error) {
	st := hotspot.RuntimeStatus{Adapter: cfg.Adapter}
	if state := readTrim(filepath.Join("/sys/class/net", cfg.Adapter, "operstate")); state != "" {
		st.InterfaceUp = state == "up" || state == "unknown"
	}
	pid := l.runningPID()
	st.Running = pid != 0
	st.Backend = "hostapd"
	if !st.Running {
		return st, nil
	}
	meta := runtimeMeta{}
	if b, err := os.ReadFile(hostapdState); err == nil {
		_ = json.Unmarshal(b, &meta)
	}
	if meta.Adapter == "" {
		meta.Adapter = cfg.Adapter
	}
	if st.Adapter == "" {
		st.Adapter = meta.Adapter
	}
	started := meta.StartedAt
	if started.IsZero() {
		if fi, err := os.Stat(hostapdPidPath); err == nil {
			started = fi.ModTime()
		}
	}
	if !started.IsZero() {
		st.Since = started
		st.UptimeSeconds = int64(time.Since(started).Seconds())
		if st.UptimeSeconds < 0 {
			st.UptimeSeconds = 0
		}
	}
	if conf, ok := l.readActiveHostapd(meta.Adapter, cfg); ok {
		st.SSID = conf.ssid
		st.Channel = conf.channel
		st.FrequencyMHz = conf.frequency
		st.Band = conf.band
		st.ChannelWidth = conf.width
	}
	return st, nil
}

type hostapdRuntimeConf struct {
	interfaceName string
	ssid          string
	channel       int
	frequency     int
	band          string
	width         int
}

func (l *linuxHotspotOS) readActiveHostapd(adapter string, cfg hotspot.Config) (hostapdRuntimeConf, bool) {
	b, err := os.ReadFile(hostapdConfPath)
	if err != nil {
		return hostapdRuntimeConf{}, false
	}
	kv := parseHostapdConf(string(b))
	c := hostapdRuntimeConf{
		interfaceName: kv["interface"],
		ssid:          kv["ssid"],
		width:         20,
	}
	if c.interfaceName == "" {
		c.interfaceName = adapter
	}
	c.channel, _ = strconv.Atoi(kv["channel"])
	if c.channel == 0 {
		c.channel = cfg.Channel24
	}
	hw := kv["hw_mode"]
	if hw == "a" {
		c.band = hotspot.Band5
	} else {
		c.band = hotspot.Band24
	}
	if w, err := strconv.Atoi(kv["vht_oper_chwidth"]); err == nil && w > 0 {
		c.width = 80
	} else if strings.Contains(kv["ht_capab"], "HT40") {
		c.width = 40
	}
	c.frequency = channelFrequency(c.band, c.channel)
	return c, true
}

func parseHostapdConf(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.IndexByte(line, '='); i > 0 {
			out[strings.TrimSpace(line[:i])] = strings.TrimSpace(line[i+1:])
		}
	}
	return out
}

func channelFrequency(band string, channel int) int {
	if channel <= 0 {
		return 0
	}
	if band == hotspot.Band5 {
		return 5000 + channel*5
	}
	if channel == 14 {
		return 2484
	}
	return 2407 + channel*5
}

func (l *linuxHotspotOS) Start(ctx context.Context, cfg hotspot.Config) error {
	if !cfg.WPSOff {
		return &hotspot.StateError{State: hotspot.StateUnsupported, Detail: "WPS debe estar desactivado"}
	}
	if _, ok := lookPathExtended("hostapd"); !ok {
		return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "hostapd no está instalado; instálalo para iniciar el punto de acceso"}
	}
	if err := privReady(); err != nil {
		return err
	}
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return fmt.Errorf("%w: invalid adapter name", hotspot.ErrInvalid)
	}
	if !containsString(wirelessInterfacesSorted(), cfg.Adapter) {
		return &hotspot.StateError{State: hotspot.StateUnavailable, Detail: "la interfaz inalámbrica " + cfg.Adapter + " no está disponible"}
	}
	conf, err := BuildHostapdConfig(cfg)
	if err != nil {
		return err
	}
	if l.runningPID() != 0 {
		if err := l.Stop(ctx, cfg); err != nil {
			return err
		}
	}
	// Bring the interface up before starting the daemon.
	if res := privRun(ctx, "", 5*time.Second, "ip", "link", "set", "dev", cfg.Adapter, "up"); res.err != nil {
		return fmt.Errorf("hotspot: bring interface up: %w: %s", res.err, strings.TrimSpace(res.stderr))
	}
	prev, _ := os.ReadFile(hostapdConfPath)
	restore := func() {
		if len(prev) > 0 {
			_ = privWriteFile(ctx, hostapdConfPath, prev, 0o600)
		}
	}
	if err := privWriteFile(ctx, hostapdConfPath, []byte(conf), 0o600); err != nil {
		return err
	}
	res := privRun(ctx, "", 8*time.Second, "hostapd", "-B", "-P", hostapdPidPath, hostapdConfPath)
	if res.err != nil {
		restore()
		msg := strings.TrimSpace(res.stderr)
		if msg == "" {
			msg = res.err.Error()
		}
		return fmt.Errorf("hotspot: hostapd failed to start: %s", sanitizeErrorText(msg))
	}
	deadline := time.Now().Add(3 * time.Second)
	for l.runningPID() == 0 && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			restore()
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if l.runningPID() == 0 {
		restore()
		return &hotspot.StateError{State: hotspot.StateUnavailable, Detail: "hostapd no llegó a iniciar el punto de acceso (revisa el canal y el controlador)"}
	}
	meta := runtimeMeta{Adapter: cfg.Adapter, StartedAt: time.Now(), Backend: "hostapd"}
	if b, err := json.Marshal(meta); err == nil {
		_ = privWriteFile(ctx, hostapdState, b, 0o644)
	}
	return nil
}

func sanitizeErrorText(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", "; "))
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func (l *linuxHotspotOS) Stop(ctx context.Context, cfg hotspot.Config) error {
	pid := l.runningPID()
	if pid != 0 {
		if err := privReady(); err != nil {
			return err
		}
		if res := privRun(ctx, "", 5*time.Second, "kill", "-TERM", strconv.Itoa(pid)); res.err != nil && processAlive(pid) {
			return fmt.Errorf("hotspot: stop hostapd: %w: %s", res.err, strings.TrimSpace(res.stderr))
		}
		deadline := time.Now().Add(3 * time.Second)
		for processAlive(pid) && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
		if processAlive(pid) {
			_ = privRun(ctx, "", 3*time.Second, "kill", "-KILL", strconv.Itoa(pid))
		}
	}
	l.stopDNSMasq(ctx)
	// Remove our firewall tables; ignore errors when nft is absent.
	if _, ok := lookPathExtended("nft"); ok && privReady() == nil {
		_ = privRun(ctx, "", 3*time.Second, "nft", "delete", "table", "inet", "hostpos_wifi")
		_ = privRun(ctx, "", 3*time.Second, "nft", "delete", "table", "inet", "hostpos_netctl")
	}
	if _, err := os.Stat(hostapdPidPath); err == nil {
		if os.Geteuid() == 0 {
			_ = os.Remove(hostapdPidPath)
		} else {
			_ = privRun(ctx, "", 2*time.Second, "rm", "-f", hostapdPidPath)
		}
	}
	return nil
}

// ---- config builders --------------------------------------------------------

// BuildHostapdConfig renders a validated hostapd configuration from cfg.
func BuildHostapdConfig(cfg hotspot.Config) (string, error) {
	if err := hotspot.ValidateSSID(cfg.SSID); err != nil {
		return "", err
	}
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return "", fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	band := cfg.Band
	channel := cfg.Channel24
	width := cfg.Width24
	hwMode := "g"
	if band == hotspot.Band5 {
		channel, width, hwMode = cfg.Channel5, cfg.Width5, "a"
	}
	if band == hotspot.BandAuto {
		// Prefer 5 GHz when a concrete channel was configured for it and none for 2.4.
		if channel == 0 && cfg.Channel5 != 0 {
			band, channel, width, hwMode = hotspot.Band5, cfg.Channel5, cfg.Width5, "a"
		} else if channel == 0 {
			channel, width = 6, 20
		}
	}
	if band == hotspot.BandDual {
		return "", &hotspot.StateError{State: hotspot.StateUnsupported, Detail: "el backend hostapd de HostPOS WiFi configura una radio por interfaz; Dual Band requiere dos interfaces AP"}
	}
	if width == 0 {
		width = 20
	}
	if channel < 0 || channel > 233 || (channel != 0 && (channel < 1 || channel > 233)) {
		return "", fmt.Errorf("%w: invalid channel %d", hotspot.ErrInvalid, channel)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated by HostPOS WiFi. Manual changes will be overwritten.\n")
	fmt.Fprintf(&b, "interface=%s\n", cfg.Adapter)
	fmt.Fprintf(&b, "driver=nl80211\n")
	fmt.Fprintf(&b, "ssid=%s\n", cfg.SSID)
	fmt.Fprintf(&b, "hw_mode=%s\n", hwMode)
	if channel == 0 {
		fmt.Fprintf(&b, "channel=0\nacs_num_scans=5\n")
	} else {
		fmt.Fprintf(&b, "channel=%d\n", channel)
	}
	if cfg.Hidden {
		fmt.Fprintf(&b, "ignore_broadcast_ssid=1\n")
	}
	std := cfg.Standard
	if std == hotspot.StandardAuto {
		if band == hotspot.Band5 {
			std = hotspot.StandardAC
		} else {
			std = hotspot.StandardN
		}
	}
	if std == hotspot.StandardN || std == hotspot.StandardAC || std == hotspot.StandardAX {
		fmt.Fprintf(&b, "ieee80211n=1\n")
	}
	if std == hotspot.StandardAC || std == hotspot.StandardAX {
		fmt.Fprintf(&b, "ieee80211ac=1\n")
	}
	if std == hotspot.StandardAX {
		fmt.Fprintf(&b, "ieee80211ax=1\n")
	}
	if width >= 40 && std != hotspot.StandardAuto && channel != 0 {
		sign := "+"
		if channel%4 == 1 || channel >= 36 && channel%8 == 5 {
			sign = "-"
		}
		fmt.Fprintf(&b, "ht_capab=[HT40%s]\n", sign)
	}
	if width >= 80 && (band == hotspot.Band5 || band == hotspot.BandAuto) && channel != 0 {
		seg := channel + 6
		fmt.Fprintf(&b, "vht_oper_chwidth=1\nvht_oper_centr_freq_seg0_idx=%d\n", seg)
	}
	fmt.Fprintf(&b, "wmm_enabled=1\n")
	fmt.Fprintf(&b, "macaddr_acl=0\n")
	if cfg.ClientIsolation {
		fmt.Fprintf(&b, "ap_isolate=1\n")
	} else {
		fmt.Fprintf(&b, "ap_isolate=0\n")
	}
	fmt.Fprintf(&b, "auth_algs=1\n")
	fmt.Fprintf(&b, "wps_state=0\n")
	fmt.Fprintf(&b, "ctrl_interface=%s\n", hostapdCtrlDir)
	fmt.Fprintf(&b, "utf8_ssid=1\n")
	switch cfg.Security {
	case hotspot.SecOpen:
		fmt.Fprintf(&b, "wpa=0\n")
	case hotspot.SecWPA2:
		if err := hotspot.ValidatePassphrase(cfg.Security, cfg.SSID, cfg.Passphrase); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "wpa=2\nwpa_key_mgmt=WPA-PSK\nrsn_pairwise=CCMP\nwpa_passphrase=%s\n", cfg.Passphrase)
	case hotspot.SecWPA3:
		if err := hotspot.ValidatePassphrase(cfg.Security, cfg.SSID, cfg.Passphrase); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "wpa=2\nwpa_key_mgmt=SAE\nieee80211w=2\nrsn_pairwise=CCMP\nwpa_passphrase=%s\n", cfg.Passphrase)
	case hotspot.SecMixed:
		if err := hotspot.ValidatePassphrase(cfg.Security, cfg.SSID, cfg.Passphrase); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "wpa=2\nwpa_key_mgmt=WPA-PSK SAE\nieee80211w=1\nrsn_pairwise=CCMP\nwpa_passphrase=%s\n", cfg.Passphrase)
	default:
		return "", fmt.Errorf("%w: unsupported security mode %q", hotspot.ErrInvalid, cfg.Security)
	}
	return b.String(), nil
}

// BuildDNSMasqConfig renders the DHCP/DNS configuration for the AP interface.
func BuildDNSMasqConfig(cfg hotspot.Config, reservations []hotspot.Reservation) (string, error) {
	v := hotspot.ValidateDHCP(cfg.DHCP)
	if !v.OK() {
		return "", fmt.Errorf("%w: %s", hotspot.ErrInvalid, strings.Join(v.Errors, "; "))
	}
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return "", fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated by HostPOS WiFi.\n")
	fmt.Fprintf(&b, "interface=%s\n", cfg.Adapter)
	fmt.Fprintf(&b, "dhcp-range=%s,%s,%s,%d\n", cfg.DHCP.RangeStart, cfg.DHCP.RangeEnd, cfg.DHCP.SubnetMask, cfg.DHCP.LeaseMinutes)
	fmt.Fprintf(&b, "dhcp-option=option:router,%s\n", cfg.DHCP.Gateway)
	dns := cfg.DHCP.DNS1
	if strings.TrimSpace(cfg.DHCP.DNS2) != "" {
		dns += "," + cfg.DHCP.DNS2
	}
	fmt.Fprintf(&b, "dhcp-option=option:dns-server,%s\n", dns)
	fmt.Fprintf(&b, "dhcp-leasefile=%s\n", dnsmasqLeases)
	fmt.Fprintf(&b, "dhcp-authoritative\nbind-dynamic\nno-resolv\n")
	fmt.Fprintf(&b, "server=%s\n", cfg.DHCP.DNS1)
	if strings.TrimSpace(cfg.DHCP.DNS2) != "" {
		fmt.Fprintf(&b, "server=%s\n", cfg.DHCP.DNS2)
	}
	fmt.Fprintf(&b, "local=/hostpos.lan/\ndomain=hostpos.lan\n")
	for _, r := range reservations {
		mac, err := hotspot.NormalizeMAC(r.MAC)
		if err != nil || !hotspot.IsValidIPv4(r.IP) {
			continue
		}
		if safeConfigValue(r.Name) {
			fmt.Fprintf(&b, "dhcp-host=%s,%s,%s\n", mac, r.IP, strings.ReplaceAll(strings.TrimSpace(r.Name), ",", "_"))
		} else {
			fmt.Fprintf(&b, "dhcp-host=%s,%s\n", mac, r.IP)
		}
	}
	return b.String(), nil
}

func safeConfigValue(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '\n' || r == '\r' {
			return false
		}
	}
	return strings.TrimSpace(s) != ""
}

// BuildAccessPolicyScript renders the nftables rules for access control and isolation.
func BuildAccessPolicyScript(cfg hotspot.Config, allow, deny []string, whitelistOn bool) (string, error) {
	if !ifaceNameRE.MatchString(cfg.Adapter) {
		return "", fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	safeMACs := func(list []string) []string {
		out := make([]string, 0, len(list))
		seen := map[string]bool{}
		for _, m := range list {
			norm, err := hotspot.NormalizeMAC(m)
			if err != nil || seen[norm] {
				continue
			}
			seen[norm] = true
			out = append(out, norm)
		}
		return out
	}
	allow, deny = safeMACs(allow), safeMACs(deny)
	denySet := map[string]bool{}
	for _, mac := range deny {
		denySet[mac] = true
	}
	filteredAllow := make([]string, 0, len(allow))
	for _, mac := range allow {
		if !denySet[mac] {
			filteredAllow = append(filteredAllow, mac)
		}
	}
	allow = filteredAllow
	var b strings.Builder
	b.WriteString("table inet hostpos_wifi {\n")
	if len(deny) > 0 {
		fmt.Fprintf(&b, "  set deny { type ether_addr; elements = { %s } }\n", strings.Join(deny, ", "))
	}
	if whitelistOn && len(allow) > 0 {
		fmt.Fprintf(&b, "  set allow { type ether_addr; elements = { %s } }\n", strings.Join(allow, ", "))
	}
	fmt.Fprintf(&b, "  chain input {\n    type filter hook input priority -10; policy accept;\n")
	if len(deny) > 0 {
		fmt.Fprintf(&b, "    iifname \"%s\" ether saddr @deny drop\n", cfg.Adapter)
	}
	if whitelistOn {
		if len(allow) > 0 {
			fmt.Fprintf(&b, "    iifname \"%s\" ether saddr != @allow drop\n", cfg.Adapter)
		} else {
			fmt.Fprintf(&b, "    iifname \"%s\" drop\n", cfg.Adapter)
		}
	}
	b.WriteString("  }\n")
	fmt.Fprintf(&b, "  chain forward {\n    type filter hook forward priority -10; policy accept;\n")
	if len(deny) > 0 {
		fmt.Fprintf(&b, "    iifname \"%s\" ether saddr @deny drop\n", cfg.Adapter)
	}
	if whitelistOn {
		if len(allow) > 0 {
			fmt.Fprintf(&b, "    iifname \"%s\" ether saddr != @allow drop\n", cfg.Adapter)
		} else {
			fmt.Fprintf(&b, "    iifname \"%s\" drop\n", cfg.Adapter)
		}
	}
	if cfg.ClientIsolation {
		fmt.Fprintf(&b, "    iifname \"%s\" oifname \"%s\" drop\n", cfg.Adapter, cfg.Adapter)
	}
	if !cfg.AllowInternet || cfg.LocalOnly {
		if cidr := localCIDR(cfg.DHCP.Gateway, cfg.DHCP.SubnetMask); cidr != "" {
			fmt.Fprintf(&b, "    iifname \"%s\" ip daddr %s accept\n", cfg.Adapter, cidr)
			fmt.Fprintf(&b, "    iifname \"%s\" ip daddr != %s drop\n", cfg.Adapter, cidr)
		} else {
			fmt.Fprintf(&b, "    iifname \"%s\" ip protocol != udp drop\n", cfg.Adapter)
		}
	}
	b.WriteString("  }\n}\n")
	return b.String(), nil
}

func localCIDR(gateway, mask string) string {
	ip := net.ParseIP(strings.TrimSpace(gateway)).To4()
	m := net.ParseIP(strings.TrimSpace(mask)).To4()
	if ip == nil || m == nil {
		return ""
	}
	n := &net.IPNet{IP: ip.Mask(net.IPMask(m)), Mask: net.IPMask(m)}
	return n.String()
}

// BuildInternetBlockScript renders the emergency internet-block table.
func BuildInternetBlockScript(adapter string, block bool) (string, error) {
	if !ifaceNameRE.MatchString(adapter) {
		return "", fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if !block {
		return "", nil
	}
	return fmt.Sprintf("table inet hostpos_netctl {\n  chain block {\n    type filter hook forward priority -20; policy accept;\n    iifname \"%s\" drop\n  }\n}\n", adapter), nil
}

// ---- runtime operations ----------------------------------------------------

func (l *linuxHotspotOS) Kick(ctx context.Context, adapter, mac string) error {
	norm, err := hotspot.NormalizeMAC(mac)
	if err != nil {
		return err
	}
	if !ifaceNameRE.MatchString(adapter) {
		return fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if l.runningPID() == 0 {
		return &hotspot.StateError{State: hotspot.StateUnavailable, Detail: "el hotspot no está activo"}
	}
	if err := privReady(); err != nil {
		return err
	}
	if _, ok := lookPathExtended("hostapd_cli"); ok {
		res := privRun(ctx, "", 3*time.Second, "hostapd_cli", "-p", hostapdCtrlDir, "-i", adapter, "deauthenticate", norm)
		if res.err == nil {
			return nil
		}
	}
	if _, ok := lookPathExtended("iw"); ok {
		res := privRun(ctx, "", 3*time.Second, "iw", "dev", adapter, "station", "del", norm)
		if res.err == nil {
			return nil
		}
		return fmt.Errorf("hotspot: kick %s: %w: %s", norm, res.err, sanitizeErrorText(res.stderr))
	}
	return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "se necesita hostapd_cli o iw para expulsar dispositivos"}
}

func (l *linuxHotspotOS) DisconnectAll(ctx context.Context, adapter string) error {
	if l.runningPID() == 0 {
		return &hotspot.StateError{State: hotspot.StateUnavailable, Detail: "el hotspot no está activo"}
	}
	stations, err := l.Stations(ctx, adapter, hotspot.Config{Adapter: adapter})
	if err != nil {
		return err
	}
	var firstErr error
	for _, st := range stations {
		if err := l.Kick(ctx, adapter, st.MAC); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (l *linuxHotspotOS) Stations(ctx context.Context, adapter string, cfg hotspot.Config) ([]hotspot.Station, error) {
	if l.runningPID() == 0 {
		return nil, nil
	}
	if !ifaceNameRE.MatchString(adapter) {
		return nil, fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	var stations []hotspot.Station
	if res := runHostpos(ctx, "", 3*time.Second, "iw", "dev", adapter, "station", "dump"); res.err == nil {
		stations = parseStationDump(res.stdout)
	}
	leases := readLeases(dnsmasqLeases)
	for i := range stations {
		if lease, ok := leases[stations[i].MAC]; ok {
			if stations[i].IP == "" {
				stations[i].IP = lease.ip
			}
			if stations[i].Hostname == "" {
				stations[i].Hostname = lease.hostname
			}
		}
	}
	return stations, nil
}

type dhcpLease struct {
	ip, hostname string
}

func readLeases(path string) map[string]dhcpLease {
	out := map[string]dhcpLease{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		mac, err := hotspot.NormalizeMAC(f[1])
		if err != nil || !hotspot.IsValidIPv4(f[2]) {
			continue
		}
		host := ""
		if len(f) >= 4 && f[3] != "*" {
			host = f[3]
		}
		out[mac] = dhcpLease{ip: f[2], hostname: host}
	}
	return out
}

// parseStationDump parses `iw dev <iface> station dump` output into stations.
func parseStationDump(out string) []hotspot.Station {
	var stations []hotspot.Station
	var cur *hotspot.Station
	flush := func() {
		if cur != nil && cur.MAC != "" {
			stations = append(stations, *cur)
		}
		cur = nil
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "Station ") {
			flush()
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			mac, err := hotspot.NormalizeMAC(f[1])
			if err != nil {
				cur = nil
				continue
			}
			cur = &hotspot.Station{MAC: mac}
			continue
		}
		if cur == nil {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch key {
		case "signal":
			f := strings.Fields(val)
			if len(f) > 0 {
				if dbm, err := strconv.Atoi(f[0]); err == nil {
					cur.SignalDBM = dbm
					cur.HasSignal = true
				}
			}
		case "connected time":
			if ms := parseDurationMS(val); ms >= 0 {
				cur.ConnectedMS = ms
			}
		case "inactive time":
			if ms := parseDurationMS(val); ms >= 0 {
				cur.InactiveMS = ms
			}
		case "rx bytes":
			if n, err := strconv.ParseUint(strings.Fields(val)[0], 10, 64); err == nil {
				cur.RxBytes = n
			}
		case "tx bytes":
			if n, err := strconv.ParseUint(strings.Fields(val)[0], 10, 64); err == nil {
				cur.TxBytes = n
			}
		}
	}
	flush()
	return stations
}

func parseDurationMS(v string) int64 {
	f := strings.Fields(strings.TrimSpace(v))
	if len(f) == 0 {
		return -1
	}
	var total float64
	neg := false
	for i := 0; i < len(f); i += 2 {
		if i+1 >= len(f) {
			break
		}
		num, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			continue
		}
		unit := strings.ToLower(f[i+1])
		switch {
		case strings.HasPrefix(unit, "ms"):
			total += num
		case strings.HasPrefix(unit, "s"):
			total += num * 1000
		case strings.HasPrefix(unit, "m"):
			total += num * 60 * 1000
		case strings.HasPrefix(unit, "h"):
			total += num * 3600 * 1000
		case strings.HasPrefix(unit, "d"):
			total += num * 86400 * 1000
		}
	}
	_ = neg
	return int64(total)
}

func (l *linuxHotspotOS) DeviceHints(ctx context.Context, adapter string, cfg hotspot.Config) ([]hotspot.Station, error) {
	if !ifaceNameRE.MatchString(adapter) {
		return nil, fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	res := runHostpos(ctx, "", 2*time.Second, "ip", "-4", "neigh", "show", "dev", adapter)
	if res.err != nil {
		return nil, nil
	}
	return parseNeighbors(res.stdout), nil
}

func parseNeighbors(out string) []hotspot.Station {
	var stations []hotspot.Station
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || seen[f[0]] {
			continue
		}
		ip, lladdr := f[0], ""
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "lladdr" {
				lladdr = f[i+1]
				break
			}
		}
		if !hotspot.IsValidIPv4(ip) || !hotspot.IsValidMAC(lladdr) {
			continue
		}
		mac, err := hotspot.NormalizeMAC(lladdr)
		if err != nil {
			continue
		}
		seen[ip] = true
		stations = append(stations, hotspot.Station{MAC: mac, IP: ip})
	}
	return stations
}

// ---- bandwidth shaping with tc ---------------------------------------------

type tcDevicePlan struct {
	IP   string
	Down int
	Up   int
}

// BuildTCPlan translates hotspot limits and station IPs into validated tc shaping actions.
func buildTCPlan(adapter string, cfg hotspot.BandwidthConfig, stations []hotspot.Station) ([][]string, [][]string, []tcDevicePlan, error) {
	if !ifaceNameRE.MatchString(adapter) {
		return nil, nil, nil, fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	var devices []tcDevicePlan
	for _, st := range stations {
		mac, err := hotspot.NormalizeMAC(st.MAC)
		if err != nil || !hotspot.IsValidIPv4(st.IP) {
			continue
		}
		limit, ok := cfg.Limits[mac]
		if !ok {
			continue
		}
		if limit.DownKbps <= 0 && limit.UpKbps <= 0 {
			continue
		}
		devices = append(devices, tcDevicePlan{IP: strings.TrimSpace(st.IP), Down: limit.DownKbps, Up: limit.UpKbps})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].IP < devices[j].IP })
	if cfg.GlobalDownKbps <= 0 && cfg.GlobalUpKbps <= 0 && len(devices) == 0 {
		return nil, nil, nil, nil
	}
	var egress, ingress [][]string
	defaultRate := 10000000
	if cfg.GlobalDownKbps > 0 {
		defaultRate = cfg.GlobalDownKbps
	}
	egress = append(egress,
		[]string{"qdisc", "replace", "dev", adapter, "root", "handle", "1:", "htb", "default", "30"},
		[]string{"class", "replace", "dev", adapter, "parent", "1:", "classid", "1:1", "htb", "rate", strconv.Itoa(defaultRate) + "kbit", "ceil", strconv.Itoa(defaultRate) + "kbit"},
		[]string{"class", "replace", "dev", adapter, "parent", "1:1", "classid", "1:30", "htb", "rate", strconv.Itoa(defaultRate) + "kbit", "ceil", strconv.Itoa(defaultRate) + "kbit"},
	)
	for i, d := range devices {
		if d.Down <= 0 {
			continue
		}
		classid := fmt.Sprintf("1:%d", 100+i)
		egress = append(egress,
			[]string{"class", "replace", "dev", adapter, "parent", "1:1", "classid", classid, "htb",
				"rate", strconv.Itoa(d.Down) + "kbit", "ceil", strconv.Itoa(d.Down) + "kbit"},
			[]string{"filter", "replace", "dev", adapter, "parent", "1:", "protocol", "ip", "prio", strconv.Itoa(i + 1),
				"u32", "match", "ip", "dst", d.IP + "/32", "flowid", classid},
		)
	}
	ingress = append(ingress, []string{"qdisc", "add", "dev", adapter, "handle", "ffff:", "ingress"})
	prio := 1
	for _, d := range devices {
		if d.Up <= 0 {
			continue
		}
		ingress = append(ingress, []string{"filter", "add", "dev", adapter, "parent", "ffff:", "protocol", "ip", "pref", strconv.Itoa(prio),
			"u32", "match", "ip", "src", d.IP + "/32", "police", "rate", strconv.Itoa(d.Up) + "kbit", "burst", "64k", "drop", "flowid", ":1"})
		prio++
	}
	if cfg.GlobalUpKbps > 0 {
		ingress = append(ingress, []string{"filter", "add", "dev", adapter, "parent", "ffff:", "protocol", "ip", "pref", "100",
			"u32", "match", "u32", "0", "0", "police", "rate", strconv.Itoa(cfg.GlobalUpKbps) + "kbit", "burst", "64k", "drop", "flowid", ":1"})
	}
	if len(ingress) == 1 {
		ingress = nil
	}
	return egress, ingress, devices, nil
}

func runTC(ctx context.Context, args []string) error {
	res := privRun(ctx, "", 4*time.Second, "tc", args...)
	if res.err != nil {
		msg := strings.TrimSpace(res.stderr)
		if msg == "" {
			msg = res.err.Error()
		}
		return fmt.Errorf("hotspot: tc %s: %s", args[0], sanitizeErrorText(msg))
	}
	return nil
}

func (l *linuxHotspotOS) ClearBandwidth(ctx context.Context, adapter string) error {
	if !ifaceNameRE.MatchString(adapter) {
		return fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if _, ok := lookPathExtended("tc"); !ok {
		return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "tc (iproute2) no está instalado"}
	}
	if err := privReady(); err != nil {
		return err
	}
	_ = runTC(ctx, []string{"qdisc", "del", "dev", adapter, "root"})
	_ = runTC(ctx, []string{"qdisc", "del", "dev", adapter, "ingress"})
	return nil
}

func (l *linuxHotspotOS) ApplyBandwidth(ctx context.Context, adapter string, cfg hotspot.BandwidthConfig) error {
	if !ifaceNameRE.MatchString(adapter) {
		return fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if !cfg.Enabled {
		return l.ClearBandwidth(ctx, adapter)
	}
	if _, ok := lookPathExtended("tc"); !ok {
		return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "tc (iproute2) no está instalado"}
	}
	if err := privReady(); err != nil {
		return err
	}
	stations, _ := l.Stations(ctx, adapter, hotspot.Config{Adapter: adapter})
	egress, ingress, _, err := buildTCPlan(adapter, cfg, stations)
	if err != nil {
		return err
	}
	_ = runTC(ctx, []string{"qdisc", "del", "dev", adapter, "root"})
	_ = runTC(ctx, []string{"qdisc", "del", "dev", adapter, "ingress"})
	if len(egress) > 0 {
		for _, args := range egress {
			if err := runTC(ctx, args); err != nil {
				return err
			}
		}
	}
	if len(ingress) > 0 {
		for _, args := range ingress {
			if err := runTC(ctx, args); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- DHCP / DNS with dnsmasq ------------------------------------------------

func (l *linuxHotspotOS) ApplyDHCP(ctx context.Context, cfg hotspot.Config, reservations []hotspot.Reservation) error {
	if _, ok := lookPathExtended("dnsmasq"); !ok {
		return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "dnsmasq no está instalado"}
	}
	if err := privReady(); err != nil {
		return err
	}
	conf, err := BuildDNSMasqConfig(cfg, reservations)
	if err != nil {
		return err
	}
	if err := privWriteFile(ctx, dnsmasqConfPath, []byte(conf), 0o644); err != nil {
		return err
	}
	if res := privRun(ctx, "", 4*time.Second, "dnsmasq", "--test", "--conf-file="+dnsmasqConfPath); res.err != nil {
		return fmt.Errorf("hotspot: dnsmasq configuration rejected: %s", sanitizeErrorText(firstErrorLine(res.stderr)))
	}
	l.stopDNSMasq(ctx)
	res := privRun(ctx, "", 5*time.Second, "dnsmasq", "--conf-file="+dnsmasqConfPath,
		"--pid-file="+dnsmasqPidPath, "--dhcp-leasefile="+dnsmasqLeases)
	if res.err != nil {
		return fmt.Errorf("hotspot: start dnsmasq: %s", sanitizeErrorText(res.stderr))
	}
	return nil
}

func firstErrorLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return s
}

func (l *linuxHotspotOS) stopDNSMasq(ctx context.Context) {
	pid := pidFromFile(dnsmasqPidPath)
	if pid != 0 && processAlive(pid) {
		_ = privRun(ctx, "", 3*time.Second, "kill", "-TERM", strconv.Itoa(pid))
		deadline := time.Now().Add(1500 * time.Millisecond)
		for processAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if processAlive(pid) {
			_ = privRun(ctx, "", 2*time.Second, "kill", "-KILL", strconv.Itoa(pid))
		}
	}
}

// ---- firewall access policy -------------------------------------------------

func (l *linuxHotspotOS) needsNFTRules(cfg hotspot.Config, allow, deny []string, whitelistOn bool) bool {
	return len(allow) > 0 || len(deny) > 0 || whitelistOn || cfg.ClientIsolation || !cfg.AllowInternet || cfg.LocalOnly
}

func (l *linuxHotspotOS) ApplyAccessPolicy(ctx context.Context, cfg hotspot.Config, allow, deny []string, whitelistOn bool) error {
	if !l.needsNFTRules(cfg, allow, deny, whitelistOn) {
		if _, ok := lookPathExtended("nft"); !ok {
			return nil
		}
		if privReady() != nil {
			return nil
		}
		_ = privRun(ctx, "", 3*time.Second, "nft", "delete", "table", "inet", "hostpos_wifi")
		return nil
	}
	if _, ok := lookPathExtended("nft"); !ok {
		return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "nftables (nft) no está instalado"}
	}
	if err := privReady(); err != nil {
		return err
	}
	script, err := BuildAccessPolicyScript(cfg, allow, deny, whitelistOn)
	if err != nil {
		return err
	}
	_ = privRun(ctx, "", 3*time.Second, "nft", "delete", "table", "inet", "hostpos_wifi")
	res := privRun(ctx, script, 5*time.Second, "nft", "-f", "-")
	if res.err != nil {
		return fmt.Errorf("hotspot: apply nftables policy: %s", sanitizeErrorText(res.stderr))
	}
	return nil
}

func (l *linuxHotspotOS) ApplyInternetAccess(ctx context.Context, adapter string, allowInternet, localOnly bool) error {
	if !ifaceNameRE.MatchString(adapter) {
		return fmt.Errorf("%w: invalid interface name", hotspot.ErrInvalid)
	}
	if allowInternet && !localOnly {
		if _, ok := lookPathExtended("nft"); !ok {
			return nil
		}
		if privReady() != nil {
			return nil
		}
		_ = privRun(ctx, "", 3*time.Second, "nft", "delete", "table", "inet", "hostpos_netctl")
		return nil
	}
	if _, ok := lookPathExtended("nft"); !ok {
		return &hotspot.StateError{State: hotspot.StateNeedsConfig, Detail: "nftables (nft) no está instalado"}
	}
	if err := privReady(); err != nil {
		return err
	}
	script, err := BuildInternetBlockScript(adapter, true)
	if err != nil {
		return err
	}
	_ = privRun(ctx, "", 3*time.Second, "nft", "delete", "table", "inet", "hostpos_netctl")
	res := privRun(ctx, script, 5*time.Second, "nft", "-f", "-")
	if res.err != nil {
		return fmt.Errorf("hotspot: apply internet access policy: %s", sanitizeErrorText(res.stderr))
	}
	return nil
}

// ---- OUI vendor lookup ------------------------------------------------------

func (l *linuxHotspotOS) Vendor(ctx context.Context, mac string) string {
	_ = ctx
	norm, err := hotspot.NormalizeMAC(mac)
	if err != nil {
		return ""
	}
	oui := strings.ToUpper(strings.ReplaceAll(hotspot.OUIOf(norm), ":", ""))
	l.mu.Lock()
	if l.vendor == nil {
		l.vendor = loadOUIMap()
	}
	name := l.vendor[oui]
	l.mu.Unlock()
	return name
}

func loadOUIMap() map[string]string {
	out := map[string]string{}
	for _, path := range []string{"/usr/share/hwdata/oui.txt", "/usr/share/arp-scan/ieee-oui.txt"} {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			parseOUILine(line, out)
		}
	}
	return out
}

func parseOUILine(line string, out map[string]string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return
	}
	// hwdata oui.txt: "28-6F-B9   (hex)		Intel Corporate"
	replacer := strings.NewReplacer("-", "", ":", "", ".", "", " ", "")
	if i := strings.Index(line, "(hex)"); i >= 3 {
		prefix := strings.ToUpper(replacer.Replace(strings.TrimSpace(line[:i])))
		name := strings.TrimSpace(line[i+5:])
		if len(prefix) == 6 && isHex(prefix) && name != "" {
			out[prefix] = name
		}
		return
	}
	// arp-scan ieee-oui.txt: "286FB9	Intel Corporate"
	f := strings.SplitN(line, "\t", 2)
	if len(f) == 2 {
		prefix := strings.TrimSpace(f[0])
		name := strings.TrimSpace(f[1])
		if len(prefix) == 6 && isHex(prefix) && name != "" {
			out[strings.ToUpper(prefix)] = name
		}
		return
	}
	// Generic whitespace format: first token is six hex digits.
	fields := strings.Fields(line)
	if len(fields) >= 2 && len(fields[0]) == 6 && isHex(fields[0]) {
		out[strings.ToUpper(fields[0])] = strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
	}
}

func isHex(s string) bool {
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}

// ensure errors import is used for future sentinel compatibility
var _ = errors.Is
