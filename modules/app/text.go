// modules/app/text.go
// Language-aware display texts for the native GUI: relative times, numbers, event, Wi-Fi and security titles.
// Used by the window sections; depends on i18n.go, modules/domain, modules/dashboard,
// modules/packets, modules/security and the standard library.
package main

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
	"github.com/dansrubio/dsrnet-sentinel/modules/security"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
)

// relative renders "X ago" for the span between t and now.
func (l lang) relative(now, t time.Time) string {
	d := now.Sub(t)
	var n int
	var es, en string
	switch {
	case d < time.Second:
		if l == langEN {
			return "just now"
		}
		return "ahora mismo"
	case d < time.Minute:
		n, es, en = int(d.Seconds()), "segundo", "second"
	case d < time.Hour:
		n, es, en = int(d.Minutes()), "minuto", "minute"
	case d < 24*time.Hour:
		n, es, en = int(d.Hours()), "hora", "hour"
	default:
		n, es, en = int(d.Hours()/24), "día", "day"
	}
	unit, plural := es, ""
	if l == langEN {
		unit = en
	}
	if n != 1 {
		plural = "s"
	}
	if l == langEN {
		return fmt.Sprintf("%d %s%s ago", n, unit, plural)
	}
	return fmt.Sprintf("hace %d %s%s", n, unit, plural)
}

// dateTime renders t in local time: "dd/mm/yyyy hh:mm" in Spanish, ISO order
// in English to avoid day/month ambiguity.
func (l lang) dateTime(t time.Time) string {
	if l == langEN {
		return t.Local().Format("2006-01-02 15:04")
	}
	return t.Local().Format("02/01/2006 15:04")
}

// decimal formats v with one decimal and the language's decimal mark.
func (l lang) decimal(v float64) string {
	return l.decimalN(v, 1)
}

// decimalN formats v with n decimals and the language's decimal mark.
func (l lang) decimalN(v float64, n int) string {
	s := fmt.Sprintf("%.*f", n, v)
	if l == langEN {
		return s
	}
	return strings.ReplaceAll(s, ".", ",")
}

// eventTitles maps a stored event type to its {Spanish, English} title.
var eventTitles = map[string][2]string{
	"internet_down":      {"Sin conexión a internet", "Internet connection down"},
	"high_latency":       {"Latencia alta", "High latency"},
	"dns_failure":        {"Fallo de DNS", "DNS failure"},
	"device_new":         {"Dispositivo detectado", "Device detected"},
	"device_appeared":    {"Dispositivo detectado", "Device detected"},
	"device_disappeared": {"Dispositivo desconectado", "Device disconnected"},
	"public_ip_changed":  {"Cambio de IP pública", "Public IP changed"},
	"link_down":          {"Enlace caído", "Link down"},
	"link_flap":          {"Enlace inestable", "Unstable link"},
}

// severityTitles maps a stored severity to its {Spanish, English} title.
var severityTitles = map[string][2]string{
	"info":     {"Información", "Information"},
	"warning":  {"Aviso", "Warning"},
	"error":    {"Error", "Error"},
	"critical": {"Crítico", "Critical"},
}

// pick returns the title of key in l, or key itself when it is unknown.
func (l lang) pick(titles map[string][2]string, key string) string {
	t, ok := titles[key]
	switch {
	case !ok:
		return key
	case l == langEN:
		return t[1]
	}
	return t[0]
}

func (l lang) eventTitle(typ string) string { return l.pick(eventTitles, typ) }

func (l lang) severityTitle(sev string) string { return l.pick(severityTitles, sev) }

// joinNonEmpty joins the non-empty parts with sep.
func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// hostOnly strips the CIDR prefix length from an interface address, leaving
// just the IP that is copied to the clipboard.
func hostOnly(addr string) string {
	addr = strings.TrimSpace(addr)
	if i := strings.IndexByte(addr, '/'); i >= 0 {
		addr = addr[:i]
	}
	return addr
}

// ifaceState names the operational state of an interface: up, no link or down.
func (l lang) ifaceState(info *domain.InterfaceInfo) string {
	switch {
	case info.Up && info.Running:
		return l.t("iface.up")
	case info.Up:
		return l.t("iface.noLink")
	default:
		return l.t("iface.down")
	}
}

// ifaceSummary renders the state and gateways of an interface for compact
// group cards, for example "Up · GW 192.168.1.1".
func (l lang) ifaceSummary(info *domain.InterfaceInfo) string {
	if info == nil {
		return ""
	}
	parts := []string{l.ifaceState(info)}
	if len(info.Gateways) > 0 {
		parts = append(parts, l.t("iface.gateway")+" "+strings.Join(info.Gateways, ", "))
	}
	return strings.Join(parts, " · ")
}

// ifaceForIP returns the interface whose addresses contain ip, or "".
func ifaceForIP(ip string, ifaces []dashboard.IfaceRow) string {
	if ip == "" {
		return ""
	}
	target := net.ParseIP(ip)
	for _, row := range ifaces {
		if row.Info == nil {
			continue
		}
		for _, raw := range row.Info.Addrs {
			host := hostOnly(raw)
			if host == ip {
				return row.Iface
			}
			if target != nil {
				if parsed := net.ParseIP(host); parsed != nil && parsed.Equal(target) {
					return row.Iface
				}
			}
		}
	}
	return ""
}

// deviceTitle picks the best display name for a LAN device.
func (l lang) deviceTitle(d dashboard.DeviceRow) string {
	switch {
	case d.Hostname != "":
		return d.Hostname
	case d.IP != "":
		return d.IP
	case d.MAC != "":
		return d.MAC
	case d.Model != "":
		return d.Model
	default:
		return l.t("devices.unknown")
	}
}

// deviceMeta renders the advertised model and vendor of a device, or "".
func (l lang) deviceMeta(d dashboard.DeviceRow) string {
	parts := make([]string, 0, 2)
	if d.Model != "" {
		parts = append(parts, l.t("devices.model")+": "+d.Model)
	}
	if d.Vendor != "" {
		parts = append(parts, l.t("devices.vendor")+": "+d.Vendor)
	}
	return strings.Join(parts, " · ")
}

// deviceDetail renders the identifying fields and last-seen time of a device.
func (l lang) deviceDetail(d dashboard.DeviceRow, iface string, now time.Time) string {
	parts := []string{d.IP, d.MAC, iface}
	if !d.LastSeen.IsZero() {
		parts = append(parts, l.t("devices.seen", l.relative(now, d.LastSeen)))
	}
	return joinNonEmpty(" · ", parts...)
}

// deviceSummary renders the multi-line text copied from a device card.
func (l lang) deviceSummary(d dashboard.DeviceRow, iface string, now time.Time) string {
	lines := []string{l.deviceTitle(d)}
	add := func(label, value string) {
		if value != "" {
			lines = append(lines, label+": "+value)
		}
	}
	add(l.t("devices.fieldIP"), d.IP)
	add("MAC", d.MAC)
	add(l.t("devices.model"), d.Model)
	add(l.t("devices.vendor"), d.Vendor)
	add(l.t("devices.iface"), iface)
	if !d.LastSeen.IsZero() {
		add(l.t("devices.seenField"), l.relative(now, d.LastSeen))
	}
	return strings.Join(lines, "\n")
}

// ifaceDetail renders the state, MAC, MTU and addresses of an interface.
// A nil info gives "".
func (l lang) ifaceDetail(info *domain.InterfaceInfo) string {
	if info == nil {
		return ""
	}
	state := l.ifaceState(info)
	mac := ""
	if info.MAC != "" {
		mac = "MAC " + info.MAC
	}
	gw := ""
	if len(info.Gateways) > 0 {
		gw = l.t("iface.gateway") + " " + strings.Join(info.Gateways, ", ")
	}
	head := joinNonEmpty(" · ", state, mac, fmt.Sprintf("MTU %d", info.MTU), gw)
	return joinNonEmpty("\n", head, strings.Join(info.Addrs, ", "))
}

// connectionTitle renders protocol, state and endpoints of a socket, for
// example "tcp · LISTEN · 127.0.0.1:22" or "tcp · ESTABLISHED · a → b".
func (l lang) connectionTitle(c domain.Connection) string {
	local := net.JoinHostPort(c.LocalIP, strconv.Itoa(c.LocalPort))
	endpoint := local
	if c.RemotePort != 0 {
		endpoint = local + " → " + net.JoinHostPort(c.RemoteIP, strconv.Itoa(c.RemotePort))
	}
	return joinNonEmpty(" · ", c.Protocol, c.State, endpoint)
}

// connectionDetail renders the owning process and the UID of a socket.
func (l lang) connectionDetail(c domain.Connection) string {
	owner := l.t("connections.noProcess")
	if c.PID > 0 {
		owner = joinNonEmpty(" · ", fmt.Sprintf("PID %d", c.PID), c.Process)
	}
	return joinNonEmpty(" · ", owner, fmt.Sprintf("UID %d", c.UID))
}

// wifiSecurity translates a machine security token into its display text.
func (l lang) wifiSecurity(code string) string {
	key := code
	switch code {
	case "wpa2/wpa3":
		key = "wpa2wpa3"
	case "open", "wep", "wpa", "wpa2", "wpa3", "owe", "enterprise":
	default:
		if code == "" {
			return "—"
		}
		return code
	}
	return l.t("wifi.sec." + key)
}

// wifiIfaceState names the link state of a wireless interface.
func (l lang) wifiIfaceState(w domain.WifiInterface) string {
	switch {
	case w.Connected:
		return l.t("wifi.state.connected")
	case w.Up:
		return l.t("wifi.state.disconnected")
	default:
		return l.t("wifi.state.down")
	}
}

// wifiIfaceDetail renders the current link details of a wireless interface.
func (l lang) wifiIfaceDetail(w domain.WifiInterface, rxRate, txRate string) string {
	var lines []string
	if w.Connected {
		ssid := w.SSID
		if ssid == "" {
			ssid = l.t("wifi.hiddenSSID")
		}
		lines = append(lines, l.t("wifi.ssid", ssid))
		if w.BSSID != "" {
			lines = append(lines, l.t("wifi.bssid", w.BSSID))
		}
	}
	var radio []string
	switch {
	case w.Channel > 0 && w.FrequencyMHz > 0:
		radio = append(radio, l.t("wifi.channelFreq", w.Channel, w.FrequencyMHz))
	case w.FrequencyMHz > 0:
		radio = append(radio, l.t("wifi.frequency", w.FrequencyMHz))
	}
	switch {
	case w.SignalDBM != 0 && w.Quality >= 0:
		radio = append(radio, l.t("wifi.signal", w.SignalDBM, w.Quality))
	case w.SignalDBM != 0:
		radio = append(radio, l.t("wifi.signalDBM", w.SignalDBM))
	case w.Quality >= 0:
		radio = append(radio, l.t("wifi.signalQuality", w.Quality))
	}
	if w.Connected && w.Security != "" {
		radio = append(radio, l.t("wifi.securityLine", l.wifiSecurity(w.Security)))
	}
	if len(radio) > 0 {
		lines = append(lines, strings.Join(radio, " · "))
	}
	if w.Connected && w.BitrateMbps > 0 {
		lines = append(lines, l.t("wifi.bitrateLine", l.decimal(w.BitrateMbps)))
	}
	if w.MAC != "" {
		lines = append(lines, l.t("wifi.macLine", w.MAC))
	}
	if rxRate != "" || txRate != "" {
		lines = append(lines, l.t("wifi.ratesLine", rxRate, txRate))
	}
	return strings.Join(lines, "\n")
}

// wifiNetworkTitle renders the SSID of a scanned network, marking the connected one.
func (l lang) wifiNetworkTitle(n domain.WifiNetwork, connected bool) string {
	ssid := n.SSID
	if ssid == "" {
		ssid = l.t("wifi.hiddenSSID")
	}
	if connected {
		return l.t("wifi.networkConnected", ssid)
	}
	return ssid
}

// wifiNetworkDetail renders the BSSID, radio and security of a scanned network.
func (l lang) wifiNetworkDetail(n domain.WifiNetwork) string {
	parts := make([]string, 0, 4)
	if n.BSSID != "" {
		parts = append(parts, n.BSSID)
	}
	switch {
	case n.Channel > 0 && n.FrequencyMHz > 0:
		parts = append(parts, l.t("wifi.channelFreq", n.Channel, n.FrequencyMHz))
	case n.FrequencyMHz > 0:
		parts = append(parts, l.t("wifi.frequency", n.FrequencyMHz))
	}
	switch {
	case n.SignalDBM != 0 && n.Quality >= 0:
		parts = append(parts, l.t("wifi.signal", n.SignalDBM, n.Quality))
	case n.SignalDBM != 0:
		parts = append(parts, l.t("wifi.signalDBM", n.SignalDBM))
	case n.Quality >= 0:
		parts = append(parts, l.t("wifi.signalQuality", n.Quality))
	}
	parts = append(parts, l.wifiSecurity(n.Security))
	return strings.Join(parts, " · ")
}

// securityFindingTitle translates the title of an observation code.
func (l lang) securityFindingTitle(f security.Finding) string {
	return l.t("security.finding." + f.Code)
}

// securityFindingDetail renders the explicit facts behind an observation.
func (l lang) securityFindingDetail(f security.Finding) string {
	endpoints := strings.Join(f.Endpoints, ", ")
	switch f.Code {
	case "wildcard_listener":
		return l.t("security.detail.wildcard_listener", f.Count, endpoints)
	case "inbound_public":
		return l.t("security.detail.inbound_public", f.Count, endpoints)
	case "sensitive_port":
		ports := make([]string, 0, len(f.Ports))
		for _, port := range f.Ports {
			ports = append(ports, strconv.Itoa(port))
		}
		return l.t("security.detail.sensitive_port", f.Count, strings.Join(ports, ", "), endpoints)
	case "many_destinations":
		return l.t("security.detail.many_destinations", f.Process, f.Count, f.Destinations)
	case "unknown_owner":
		return l.t("security.detail.unknown_owner", f.Count)
	default:
		return endpoints
	}
}

// securityConnTitle renders the direction and socket endpoints of a connection.
func (l lang) securityConnTitle(d security.Direction, c domain.Connection) string {
	dir := "other"
	switch d {
	case security.DirectionListen, security.DirectionInbound,
		security.DirectionOutbound, security.DirectionLocal:
		dir = string(d)
	}
	return joinNonEmpty(" · ", l.t("security.dir."+dir), l.connectionTitle(c))
}

// processTitle renders the command name and PID of a process, for example
// "firefox · PID 1234".
func (l lang) processTitle(p domain.Process) string {
	return l.t("processes.title", p.Name, p.PID)
}

// processDetail renders CPU usage, network and disk traffic, threads and open
// sockets of a process; resident memory is shown separately as a simple
// number in the process row. Unknown socket counts are omitted as unknown.
func (l lang) processDetail(p domain.Process) string {
	conns := l.t("processes.connsUnknown")
	if p.Connections >= 0 {
		conns = l.t("processes.conns", p.Connections)
	}
	return joinNonEmpty(" · ",
		l.t("processes.cpuUsage", l.decimal(p.CPUPercent), l.decimal(p.CPUTime.Seconds())),
		l.t("processes.net", dashboard.FormatBytes(p.NetBytes)),
		l.t("processes.disk", dashboard.FormatBytes(p.DiskBytes)),
		l.t("processes.threads", p.Threads),
		conns,
	)
}

// routeTitle renders family, destination, next hop and interface of a route,
// for example "IPv4 · 0.0.0.0/0 → 192.168.1.1 · enp1s0".
func (l lang) routeTitle(r domain.Route) string {
	dest := r.Destination
	if r.Gateway != "" {
		dest += " → " + r.Gateway
	}
	return joinNonEmpty(" · ", r.Family, dest, r.Interface)
}

// neighborStateTitles maps a neighbour state to its {Spanish, English} title.
var neighborStateTitles = map[string][2]string{
	"REACHABLE":  {"Alcanzable", "Reachable"},
	"STALE":      {"Obsoleta", "Stale"},
	"DELAY":      {"En retardo", "Delayed"},
	"PROBE":      {"Sondeando", "Probing"},
	"PERMANENT":  {"Permanente", "Permanent"},
	"INCOMPLETE": {"Incompleta", "Incomplete"},
	"FAILED":     {"Fallida", "Failed"},
	"NOARP":      {"Sin ARP", "No ARP"},
	"NONE":       {"Desconocido", "Unknown"},
}

// neighborStateHints explains each neighbour state in plain language.
var neighborStateHints = map[string][2]string{
	"REACHABLE":  {"respuesta confirmada recientemente", "recently confirmed"},
	"STALE":      {"entrada antigua; se confirmará al usarla", "old entry; confirmed when used"},
	"DELAY":      {"comprobando si sigue activa", "checking whether it is still active"},
	"PROBE":      {"esperando respuesta", "waiting for a response"},
	"PERMANENT":  {"entrada fija de configuración", "static configuration entry"},
	"INCOMPLETE": {"falta la dirección MAC", "missing the MAC address"},
	"FAILED":     {"no hubo respuesta", "no response"},
	"NOARP":      {"no usa ARP", "does not use ARP"},
	"NONE":       {"estado desconocido", "unknown state"},
}

// routeDetail renders the metric, whether the route uses a gateway or is
// on-link, and whether it rejects traffic.
func (l lang) routeDetail(r domain.Route) string {
	kind := l.t("routes.direct")
	if r.Gateway != "" {
		kind = l.t("routes.gateway")
	}
	parts := []string{l.t("routes.metric", r.Metric), kind}
	if r.Reject {
		parts = append(parts, l.t("routes.reject"))
	}
	return strings.Join(parts, " · ")
}

// neighborTitle renders family, IP, MAC (when resolved) and interface of a
// neighbour entry, for example "IPv4 · 192.168.1.1 · 34:e8:... · enp1s0".
func (l lang) neighborTitle(n domain.Neighbor) string {
	parts := []string{n.Family, n.IP}
	if n.MAC != "" {
		parts = append(parts, n.MAC)
	}
	parts = append(parts, n.Interface)
	return joinNonEmpty(" · ", parts...)
}

// neighborDetail renders the neighbour state with a plain-language hint and
// notes an unknown MAC when the state does not already explain it.
func (l lang) neighborDetail(n domain.Neighbor) string {
	state := l.pick(neighborStateTitles, n.State)
	hint := l.pick(neighborStateHints, n.State)
	parts := []string{state}
	if hint != "" && hint != n.State {
		parts = append(parts, hint)
	}
	if n.MAC == "" && n.State != "INCOMPLETE" {
		parts = append(parts, l.t("neighbors.noMAC"))
	}
	return strings.Join(parts, " · ")
}

// packetTitle renders the one-line summary of a decoded packet: protocol and
// TCP flags plus endpoints, or a localized ARP request/reply sentence.
func (l lang) packetTitle(p packets.Packet) string {
	switch p.Protocol {
	case "ARP":
		switch p.ARPOp {
		case 1:
			return l.t("packets.arpRequest", p.DstIP, p.SrcIP)
		case 2:
			return l.t("packets.arpReply", p.SrcIP, p.SrcMAC)
		}
		return joinNonEmpty(" · ", "ARP", p.SrcIP+" → "+p.DstIP)
	case "TCP", "UDP":
		proto := p.Protocol
		if p.TCPFlags != "" {
			proto += " [" + p.TCPFlags + "]"
		}
		src := net.JoinHostPort(p.SrcIP, strconv.Itoa(p.SrcPort))
		dst := net.JoinHostPort(p.DstIP, strconv.Itoa(p.DstPort))
		return joinNonEmpty(" · ", proto, src+" → "+dst)
	default:
		if p.SrcIP != "" || p.DstIP != "" {
			return joinNonEmpty(" · ", p.Protocol, p.SrcIP+" → "+p.DstIP)
		}
		return p.Protocol
	}
}

// packetDetail renders the interface, length, ICMP type/code, relevant MAC
// addresses and capture time of a packet.
func (l lang) packetDetail(p packets.Packet) string {
	parts := make([]string, 0, 5)
	if p.Interface != "" {
		parts = append(parts, p.Interface)
	}
	parts = append(parts, l.t("packets.bytes", p.Length))
	if p.HasICMPType {
		parts = append(parts, l.t("packets.icmpType", p.ICMPType, p.ICMPCode))
	}
	if p.Protocol == "ARP" && p.SrcMAC != "" {
		parts = append(parts, p.SrcMAC)
	}
	if p.Protocol == "OTHER" && (p.SrcMAC != "" || p.DstMAC != "") {
		parts = append(parts, p.SrcMAC+" → "+p.DstMAC)
	}
	if !p.Time.IsZero() {
		parts = append(parts, p.Time.Local().Format("15:04:05.000"))
	}
	return strings.Join(parts, " · ")
}

// statsDateLayout is the date layout used in statistics labels (UTC).
func (l lang) statsDateLayout() string {
	if l == langEN {
		return "2006-01-02"
	}
	return "02/01/2006"
}

// statsBucketTitle renders the UTC interval of one bucket.
func (l lang) statsBucketTitle(g stats.Granularity, b stats.Bucket) string {
	start, end := b.Start.UTC(), b.End.UTC()
	switch g {
	case stats.Minute:
		return start.Format("15:04") + "–" + end.Format("15:04") + " UTC"
	case stats.Hour:
		return start.Format(l.statsDateLayout()+" 15:00") + "–" + end.Format("15:00") + " UTC"
	default:
		return start.Format(l.statsDateLayout()) + " UTC"
	}
}

// statsBucketStart renders the UTC start of one bucket for peak details.
func (l lang) statsBucketStart(g stats.Granularity, start time.Time) string {
	t := start.UTC()
	switch g {
	case stats.Minute:
		return t.Format("15:04") + " UTC"
	case stats.Hour:
		return t.Format(l.statsDateLayout() + " 15:00 UTC")
	default:
		return t.Format(l.statsDateLayout()) + " UTC"
	}
}

// statsBucketDetail summarizes traffic, rates, probes and events of a bucket.
func (l lang) statsBucketDetail(b stats.Bucket) string {
	parts := []string{
		"↓ " + dashboard.FormatBytes(b.RxBytes) + " · ↑ " + dashboard.FormatBytes(b.TxBytes),
	}
	if b.RxRateMax > 0 || b.TxRateMax > 0 {
		parts = append(parts, l.t("stats.ratePeak",
			dashboard.FormatRate(b.RxRateMax), dashboard.FormatRate(b.TxRateMax)))
	}
	if b.PingSamples > 0 {
		p := l.t("stats.pingPart", b.PingOK, b.PingSamples, l.decimal(b.PingAvgMS))
		if b.PingMaxLoss > 0 {
			p = joinNonEmpty(" · ", p, l.t("stats.pingLossPart", l.decimal(b.PingMaxLoss)))
		}
		parts = append(parts, p)
	}
	if b.DNSSamples > 0 {
		parts = append(parts, l.t("stats.dnsPart", b.DNSOK, b.DNSSamples, l.decimal(b.DNSAvgMS)))
	}
	if b.HTTPSamples > 0 {
		parts = append(parts, l.t("stats.httpPart", b.HTTPOK, b.HTTPSamples, l.decimal(b.HTTPAvgMS)))
	}
	if b.Events > 0 {
		parts = append(parts, l.t("stats.eventsCount", b.Events))
	}
	if !b.Complete {
		parts = append(parts, l.t("stats.inProgress"))
	}
	return strings.Join(parts, " · ")
}

// statsInterfaceDetail summarizes the whole-window traffic of one interface.
func (l lang) statsInterfaceDetail(s stats.InterfaceStat) string {
	return l.t("stats.ifaceDetail",
		dashboard.FormatBytes(s.RxBytes), dashboard.FormatBytes(s.TxBytes),
		dashboard.FormatRate(s.RxRateAvg), dashboard.FormatRate(s.RxRateMax),
		dashboard.FormatRate(s.TxRateAvg), dashboard.FormatRate(s.TxRateMax))
}

// statsDestinationDetail summarizes one probe target, host or URL.
func (l lang) statsDestinationDetail(d stats.Destination) string {
	out := l.t("stats.destDetail", d.Samples, d.OK, l.decimal(d.SuccessPercent),
		l.decimal(d.AvgMS), l.decimal(d.MaxMS))
	if d.LossMaxPercent > 0 || d.LossAvgPercent > 0 {
		out = joinNonEmpty(" · ", out,
			l.t("stats.destLoss", l.decimal(d.LossAvgPercent), l.decimal(d.LossMaxPercent)))
	}
	return out
}

// statsProtocolDetail summarizes one probe protocol.
func (l lang) statsProtocolDetail(p stats.ProtocolStat) string {
	return l.t("stats.protoDetail", p.Samples, p.OK, l.decimal(p.SuccessPercent),
		l.decimal(p.AvgMS), l.decimal(p.MaxMS))
}

// statsEventDetail summarizes the count of one event type and severity.
func (l lang) statsEventDetail(e stats.EventStat) string {
	return l.t("stats.eventDetail", l.severityTitle(e.Severity), e.Count)
}

// statsPeakDetail renders a peak value with its subject and local time.
func (l lang) statsPeakDetail(p *stats.Peak, value string) string {
	if p == nil {
		return ""
	}
	return joinNonEmpty(" · ", value, p.Subject, l.dateTime(p.At))
}

// statsBucketPeakDetail renders a bucket peak with its UTC start label.
func (l lang) statsBucketPeakDetail(g stats.Granularity, p *stats.BucketPeak, value string) string {
	if p == nil {
		return ""
	}
	return joinNonEmpty(" · ", value, l.statsBucketStart(g, p.Start))
}

// statsProtocolTitle is the display name of a probe protocol.
func statsProtocolTitle(protocol string) string {
	switch protocol {
	case "ping":
		return "Ping"
	case "dns":
		return "DNS"
	case "http":
		return "HTTP"
	default:
		return protocol
	}
}
