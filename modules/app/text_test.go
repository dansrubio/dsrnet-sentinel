// modules/app/text_test.go
// Tests for the display texts and message catalog of the native GUI.
// Depends on modules/domain and the standard library; no window is opened.
package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
	"github.com/dansrubio/dsrnet-sentinel/modules/security"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
)

func TestRelative(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{0, "ahora mismo"},
		{time.Second, "hace 1 segundo"},
		{45 * time.Second, "hace 45 segundos"},
		{time.Minute, "hace 1 minuto"},
		{7 * time.Minute, "hace 7 minutos"},
		{time.Hour, "hace 1 hora"},
		{5 * time.Hour, "hace 5 horas"},
		{24 * time.Hour, "hace 1 día"},
		{3 * 24 * time.Hour, "hace 3 días"},
	}
	for _, tc := range cases {
		if got := langES.relative(now, now.Add(-tc.ago)); got != tc.want {
			t.Errorf("relative(-%v) = %q, want %q", tc.ago, got, tc.want)
		}
	}
}

func TestEventTitle(t *testing.T) {
	cases := map[string]string{
		"internet_down":      "Sin conexión a internet",
		"device_appeared":    "Dispositivo detectado",
		"device_disappeared": "Dispositivo desconectado",
		"alta_latencia_x":    "alta_latencia_x",
	}
	for in, want := range cases {
		if got := langES.eventTitle(in); got != want {
			t.Errorf("eventTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecimal(t *testing.T) {
	if got := langES.decimal(12.5); got != "12,5" {
		t.Errorf("decimal(12.5) = %q, want %q", got, "12,5")
	}
}

func TestJoinNonEmpty(t *testing.T) {
	if got := joinNonEmpty(" · ", "a", "", "b"); got != "a · b" {
		t.Errorf("joinNonEmpty = %q, want %q", got, "a · b")
	}
}

func TestIfaceDetail(t *testing.T) {
	got := langES.ifaceDetail(&domain.InterfaceInfo{
		Up: true, Running: true, MAC: "aa:bb:cc:dd:ee:ff", MTU: 1500,
		Addrs:    []string{"192.168.1.10/24", "fe80::1/64"},
		Gateways: []string{"192.168.1.1", "fe80::ffff"},
	})
	want := "Activa · MAC aa:bb:cc:dd:ee:ff · MTU 1500 · GW 192.168.1.1, fe80::ffff\n192.168.1.10/24, fe80::1/64"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := langES.ifaceDetail(&domain.InterfaceInfo{Up: true, MTU: 1500}); got != "Sin enlace · MTU 1500" {
		t.Errorf("no link: got %q", got)
	}
	if got := langES.ifaceDetail(nil); got != "" {
		t.Errorf("nil: got %q, want empty", got)
	}
}

func TestIfaceSummary(t *testing.T) {
	info := &domain.InterfaceInfo{Up: true, Running: true, Gateways: []string{"192.168.1.1"}}
	if got, want := langES.ifaceSummary(info), "Activa · GW 192.168.1.1"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	if got, want := langEN.ifaceSummary(&domain.InterfaceInfo{Up: true}), "No link"; got != want {
		t.Errorf("summary no link = %q, want %q", got, want)
	}
	if got := langES.ifaceSummary(nil); got != "" {
		t.Errorf("nil summary = %q, want empty", got)
	}
}

func TestIPHelpers(t *testing.T) {
	if got := ipFamily("192.168.1.10"); got != "IPv4" {
		t.Errorf("ipFamily IPv4 = %q", got)
	}
	if got := ipFamily("fe80::1"); got != "IPv6" {
		t.Errorf("ipFamily IPv6 = %q", got)
	}
	if got := ipFamily("not-an-ip"); got != "" {
		t.Errorf("ipFamily invalid = %q", got)
	}
	for name, want := range map[string]string{
		"wlp2s0": "network-wireless-symbolic", "tun0": "network-vpn-symbolic",
		"nordlynx": "network-vpn-symbolic", "enp1s0": "network-wired-symbolic",
	} {
		if got := ifaceIcon(name); got != want {
			t.Errorf("ifaceIcon(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestConnectionTexts(t *testing.T) {
	listen := domain.Connection{Protocol: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, State: "LISTEN", UID: 0}
	if got, want := langES.connectionTitle(listen), "tcp · LISTEN · 127.0.0.1:22"; got != want {
		t.Errorf("listen title = %q, want %q", got, want)
	}
	if got, want := langES.connectionDetail(listen), "proceso no visible · UID 0"; got != want {
		t.Errorf("listen detail = %q, want %q", got, want)
	}
	est := domain.Connection{
		Protocol: "tcp6", LocalIP: "::1", LocalPort: 40000, RemoteIP: "::1", RemotePort: 443,
		State: "ESTABLISHED", UID: 1000, PID: 4321, Process: "curl",
	}
	if got, want := langEN.connectionTitle(est), "tcp6 · ESTABLISHED · [::1]:40000 → [::1]:443"; got != want {
		t.Errorf("est title = %q, want %q", got, want)
	}
	if got, want := langEN.connectionDetail(est), "PID 4321 · curl · UID 1000"; got != want {
		t.Errorf("est detail = %q, want %q", got, want)
	}
}

func TestProcessTexts(t *testing.T) {
	p := domain.Process{
		PID: 4321, Name: "firefox", State: "S", Threads: 12,
		RSSBytes: 2 * 1024 * 1024, CPUTime: 1500 * time.Millisecond, Connections: 3,
		CPUPercent: 2.5, NetBytes: 1536, DiskBytes: 512,
	}
	if got, want := langES.processTitle(p), "firefox · PID 4321"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := langES.processDetail(p),
		"CPU 2,5 % · 1,5 s · Red 1.5 KiB · Disco 512 B · 12 hilos · 3 conexiones"; got != want {
		t.Errorf("es detail = %q, want %q", got, want)
	}
	p.Connections = -1
	if got, want := langEN.processDetail(p),
		"CPU 2.5 % · 1.5 s · Network 1.5 KiB · Disk 512 B · 12 threads · connections not visible"; got != want {
		t.Errorf("en detail = %q, want %q", got, want)
	}
}

func TestRouteTexts(t *testing.T) {
	gw := domain.Route{
		Family: "IPv4", Destination: "0.0.0.0/0", Gateway: "192.168.1.1",
		Interface: "enp1s0", Metric: 100,
	}
	if got, want := langES.routeTitle(gw), "IPv4 · 0.0.0.0/0 → 192.168.1.1 · enp1s0"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := langES.routeDetail(gw), "métrica 100 · puerta de enlace"; got != want {
		t.Errorf("detail = %q, want %q", got, want)
	}
	direct := domain.Route{
		Family: "IPv6", Destination: "2001:db8::/64", Interface: "enp1s0",
		Metric: 0x400, Reject: true,
	}
	if got, want := langEN.routeTitle(direct), "IPv6 · 2001:db8::/64 · enp1s0"; got != want {
		t.Errorf("direct title = %q, want %q", got, want)
	}
	if got, want := langEN.routeDetail(direct), "metric 1024 · on-link · reject"; got != want {
		t.Errorf("direct detail = %q, want %q", got, want)
	}
}

func TestDeviceTexts(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	d := dashboard.DeviceRow{
		MAC: "aa:bb:cc:dd:ee:ff", IP: "192.168.1.50", Hostname: "tv.local",
		Vendor: "TP-LINK", Model: "Archer C6", LastSeen: now.Add(-2 * time.Minute),
	}
	if got := langES.deviceTitle(d); got != "tv.local" {
		t.Errorf("title = %q, want tv.local", got)
	}
	if got := langES.deviceMeta(d); got != "Modelo: Archer C6 · Fabricante: TP-LINK" {
		t.Errorf("meta = %q", got)
	}
	if got := langEN.deviceMeta(dashboard.DeviceRow{Model: "Pixel"}); got != "Model: Pixel" {
		t.Errorf("meta EN = %q", got)
	}
	wantDetail := "192.168.1.50 · aa:bb:cc:dd:ee:ff · enp1s0 · visto hace 2 minutos"
	if got := langES.deviceDetail(d, "enp1s0", now); got != wantDetail {
		t.Errorf("detail = %q, want %q", got, wantDetail)
	}
	summary := langES.deviceSummary(d, "enp1s0", now)
	for _, want := range []string{
		"tv.local", "IP: 192.168.1.50", "MAC: aa:bb:cc:dd:ee:ff",
		"Modelo: Archer C6", "Fabricante: TP-LINK", "Interfaz: enp1s0",
		"Visto: hace 2 minutos",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
	if got := langES.deviceTitle(dashboard.DeviceRow{MAC: "aa:bb:cc:dd:ee:ff"}); got != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("MAC title = %q", got)
	}
	if got := langEN.deviceTitle(dashboard.DeviceRow{}); got != "Unidentified device" {
		t.Errorf("empty title EN = %q", got)
	}
	ifaces := []dashboard.IfaceRow{
		{Iface: "enp1s0", Info: &domain.InterfaceInfo{Addrs: []string{"192.168.1.102/24", "fe80::1/64"}}},
		{Iface: "lo", Info: &domain.InterfaceInfo{Addrs: []string{"127.0.0.1/8"}}},
	}
	if got := ifaceForIP("192.168.1.102", ifaces); got != "enp1s0" {
		t.Errorf("ifaceForIP = %q, want enp1s0", got)
	}
	if got := ifaceForIP("192.168.1.50", ifaces); got != "" {
		t.Errorf("ifaceForIP unknown = %q, want empty", got)
	}
}

func TestWifiTexts(t *testing.T) {
	w := domain.WifiInterface{
		Name: "wlan0", MAC: "aa:bb:cc:dd:ee:ff", Up: true, Connected: true,
		SSID: "HomeNet", BSSID: "11:22:33:44:55:66", FrequencyMHz: 2437, Channel: 6,
		SignalDBM: -47, Quality: 86, Security: "wpa2", BitrateMbps: 433.3,
	}
	if got := langES.wifiIfaceState(w); got != "Conectada" {
		t.Errorf("state = %q, want Conectada", got)
	}
	if got := langEN.wifiIfaceState(domain.WifiInterface{Up: true}); got != "Not connected" {
		t.Errorf("state EN no link = %q", got)
	}
	if got := langES.wifiIfaceState(domain.WifiInterface{}); got != "Interfaz caída" {
		t.Errorf("state ES down = %q", got)
	}
	detail := langES.wifiIfaceDetail(w, "1.2 KiB/s", "3.4 KiB/s")
	for _, want := range []string{
		"SSID: HomeNet", "BSSID: 11:22:33:44:55:66", "Canal 6 · 2437 MHz",
		"Señal -47 dBm · 86%", "Seguridad: WPA2", "Velocidad: 433,3 Mb/s",
		"MAC: aa:bb:cc:dd:ee:ff", "Tráfico actual ↓ 1.2 KiB/s · ↑ 3.4 KiB/s",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail missing %q:\n%s", want, detail)
		}
	}
	if got := langEN.wifiNetworkTitle(domain.WifiNetwork{}, false); got != "(hidden SSID)" {
		t.Errorf("hidden title = %q", got)
	}
	net := domain.WifiNetwork{SSID: "Home", BSSID: "aa:bb:cc:dd:ee:01", Channel: 6,
		FrequencyMHz: 2437, SignalDBM: -50, Quality: 100, Security: "wpa2/wpa3"}
	if got := langEN.wifiNetworkTitle(net, true); got != "Home · connected" {
		t.Errorf("connected title = %q", got)
	}
	nd := langES.wifiNetworkDetail(net)
	for _, want := range []string{
		"aa:bb:cc:dd:ee:01", "Canal 6 · 2437 MHz", "Señal -50 dBm · 100%", "WPA2/WPA3",
	} {
		if !strings.Contains(nd, want) {
			t.Errorf("network detail missing %q:\n%s", want, nd)
		}
	}
	if got := langES.wifiSecurity("open"); got != "Abierta" {
		t.Errorf("security open = %q", got)
	}
	if got := langEN.wifiSecurity("enterprise"); got != "Enterprise (802.1X)" {
		t.Errorf("security enterprise EN = %q", got)
	}
	if got := langES.wifiSecurity("custom"); got != "custom" {
		t.Errorf("security unknown = %q", got)
	}
	if got := langES.wifiSecurity(""); got != "—" {
		t.Errorf("security empty = %q", got)
	}
}

func TestSecurityTexts(t *testing.T) {
	wild := security.Finding{
		Code: "wildcard_listener", Severity: "warning", Count: 2,
		Endpoints: []string{"tcp 0.0.0.0:22", "tcp [::]:80"},
	}
	if got, want := langES.securityFindingTitle(wild), "Escucha en todas las interfaces"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got := langEN.securityFindingDetail(wild); !strings.Contains(got, "2 TCP socket(s)") ||
		!strings.Contains(got, "tcp 0.0.0.0:22, tcp [::]:80") {
		t.Errorf("wildcard detail = %q", got)
	}
	many := security.Finding{Code: "many_destinations", Process: "browser", Count: 12, Destinations: 10}
	if got, want := langEN.securityFindingDetail(many),
		"browser keeps 12 connections to 10 distinct destinations."; got != want {
		t.Errorf("many detail = %q, want %q", got, want)
	}
	sens := security.Finding{Code: "sensitive_port", Count: 2, Ports: []int{23, 3389},
		Endpoints: []string{"tcp 198.51.100.7:23", "tcp 198.51.100.8:3389"}}
	if got := langES.securityFindingDetail(sens); !strings.Contains(got, "(23, 3389)") {
		t.Errorf("sensitive detail = %q", got)
	}
	unknown := security.Finding{Code: "unknown_owner", Count: 3}
	if got := langEN.securityFindingDetail(unknown); !strings.Contains(got, "3 socket(s)") {
		t.Errorf("unknown detail = %q", got)
	}
	conn := domain.Connection{Protocol: "tcp", LocalIP: "192.168.1.10", LocalPort: 51000,
		RemoteIP: "93.184.216.34", RemotePort: 443, State: "ESTABLISHED", PID: 42, Process: "curl"}
	if got, want := langES.securityConnTitle(security.DirectionOutbound, conn),
		"Saliente · tcp · ESTABLISHED · 192.168.1.10:51000 → 93.184.216.34:443"; got != want {
		t.Errorf("conn title = %q, want %q", got, want)
	}
	if got := langEN.securityConnTitle(security.Direction("weird"), conn); !strings.HasPrefix(got, "Other · ") {
		t.Errorf("unknown direction title = %q", got)
	}
}

func TestNeighborTexts(t *testing.T) {
	n := domain.Neighbor{
		Family: "IPv4", IP: "192.168.1.1", MAC: "34:e8:94:f9:53:90",
		Interface: "enp1s0", State: "REACHABLE",
	}
	if got, want := langES.neighborTitle(n), "IPv4 · 192.168.1.1 · 34:e8:94:f9:53:90 · enp1s0"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := langES.neighborDetail(n), "Alcanzable · respuesta confirmada recientemente"; got != want {
		t.Errorf("detail = %q, want %q", got, want)
	}
	pending := domain.Neighbor{
		Family: "IPv6", IP: "fe80::1", Interface: "wlan0", State: "INCOMPLETE",
	}
	if got, want := langEN.neighborTitle(pending), "IPv6 · fe80::1 · wlan0"; got != want {
		t.Errorf("pending title = %q, want %q", got, want)
	}
	if got, want := langEN.neighborDetail(pending), "Incomplete · missing the MAC address"; got != want {
		t.Errorf("pending detail = %q, want %q", got, want)
	}
	if got := hostOnly("192.168.1.102/24"); got != "192.168.1.102" {
		t.Errorf("hostOnly v4 = %q", got)
	}
	if got := hostOnly("fe80::1/64"); got != "fe80::1" {
		t.Errorf("hostOnly v6 = %q", got)
	}
	if got := hostOnly("203.0.113.5"); got != "203.0.113.5" {
		t.Errorf("hostOnly plain = %q", got)
	}
}

func TestEnglishTexts(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	for got, want := range map[string]string{
		langEN.relative(now, now):                     "just now",
		langEN.relative(now, now.Add(-time.Second)):   "1 second ago",
		langEN.relative(now, now.Add(-48*time.Hour)):  "2 days ago",
		langEN.decimal(12.5):                          "12.5",
		langEN.eventTitle("link_down"):                "Link down",
		langEN.severityTitle("warning"):               "Warning",
		langEN.t("network.pingOK", langEN.decimal(3)): "Working · 3.0 ms",
		langEN.t("missing.key"):                       "missing.key",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// TestCatalog checks every message has both languages with the same verbs.
func TestAboutSocialDescriptions(t *testing.T) {
	for _, key := range []string{
		"about.openRepo", "about.openGithub", "about.openTelegram", "about.openInstagram",
	} {
		for _, l := range []lang{langES, langEN} {
			if got := l.t(key); got == "" || got == key {
				t.Errorf("%s[%q] = %q, want a description", key, l, got)
			}
		}
	}
	for _, want := range []string{"Ver GitHub del desarrollador", "Ver Instagram del desarrollador"} {
		found := false
		for _, pair := range catalog {
			if pair[0] == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("catalog is missing Spanish description %q", want)
		}
	}
}

func TestCatalog(t *testing.T) {
	verbs := regexp.MustCompile(`%[%a-z]`)
	for key, m := range catalog {
		if m[0] == "" || m[1] == "" {
			t.Errorf("%s: missing translation", key)
		}
		if es, en := verbs.FindAllString(m[0], -1), verbs.FindAllString(m[1], -1); !slices.Equal(es, en) {
			t.Errorf("%s: verbs differ: %v vs %v", key, es, en)
		}
	}
}

func TestDetectLang(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want lang
	}{
		{nil, langES},
		{map[string]string{"LANG": "en_US.UTF-8"}, langEN},
		{map[string]string{"LANG": "en_US.UTF-8", "LC_ALL": "es_CU.UTF-8"}, langES},
	} {
		if got := detectLang(func(k string) string { return tc.env[k] }); got != tc.want {
			t.Errorf("detectLang(%v) = %q, want %q", tc.env, got, tc.want)
		}
	}
}

func TestPacketTexts(t *testing.T) {
	at := time.Date(2026, 12, 21, 10, 11, 12, 345000000, time.UTC)
	stamp := at.Local().Format("15:04:05.000")
	tcp := packets.Packet{
		Time: at, Interface: "enp1s0", Length: 74, Protocol: "TCP",
		SrcIP: "192.168.1.10", DstIP: "203.0.113.5", SrcPort: 51234, DstPort: 443,
		TCPFlags: "SYN,ACK",
	}
	if got, want := langES.packetTitle(tcp), "TCP [SYN,ACK] · 192.168.1.10:51234 → 203.0.113.5:443"; got != want {
		t.Errorf("packetTitle(tcp) = %q, want %q", got, want)
	}
	if got, want := langES.packetDetail(tcp), "enp1s0 · 74 bytes · "+stamp; got != want {
		t.Errorf("packetDetail(tcp) = %q, want %q", got, want)
	}
	udp6 := packets.Packet{Protocol: "UDP", SrcIP: "2001:db8::1", DstIP: "2001:db8::2", SrcPort: 5353, DstPort: 53}
	if got, want := langEN.packetTitle(udp6), "UDP · [2001:db8::1]:5353 → [2001:db8::2]:53"; got != want {
		t.Errorf("packetTitle(udp6) = %q, want %q", got, want)
	}
	arpReq := packets.Packet{
		Time: at, Interface: "enp1s0", Length: 60, Protocol: "ARP", ARPOp: 1,
		SrcIP: "192.168.1.10", DstIP: "192.168.1.1", SrcMAC: "aa:bb:cc:dd:ee:ff",
	}
	if got, want := langES.packetTitle(arpReq), "ARP · petición · ¿quién tiene 192.168.1.1? lo dice 192.168.1.10"; got != want {
		t.Errorf("packetTitle(arpReq) = %q, want %q", got, want)
	}
	if got, want := langES.packetDetail(arpReq), "enp1s0 · 60 bytes · aa:bb:cc:dd:ee:ff · "+stamp; got != want {
		t.Errorf("packetDetail(arpReq) = %q, want %q", got, want)
	}
	arpReply := packets.Packet{Protocol: "ARP", ARPOp: 2, SrcIP: "192.168.1.1", SrcMAC: "11:22:33:44:55:66"}
	if got, want := langES.packetTitle(arpReply), "ARP · respuesta · 192.168.1.1 está en 11:22:33:44:55:66"; got != want {
		t.Errorf("packetTitle(arpReply) = %q, want %q", got, want)
	}
	icmp := packets.Packet{
		Time: at, Interface: "lo", Length: 84, Protocol: "ICMP", SrcIP: "10.0.0.1", DstIP: "10.0.0.2",
		HasICMPType: true, ICMPType: 8, ICMPCode: 0,
	}
	if got, want := langES.packetTitle(icmp), "ICMP · 10.0.0.1 → 10.0.0.2"; got != want {
		t.Errorf("packetTitle(icmp) = %q, want %q", got, want)
	}
	if got, want := langES.packetDetail(icmp), "lo · 84 bytes · ICMP tipo 8, código 0 · "+stamp; got != want {
		t.Errorf("packetDetail(icmp) = %q, want %q", got, want)
	}
	if got, want := langEN.packetDetail(icmp), "lo · 84 bytes · ICMP type 8, code 0 · "+stamp; got != want {
		t.Errorf("packetDetail EN(icmp) = %q, want %q", got, want)
	}
}

func TestStatsTexts(t *testing.T) {
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	b := stats.Bucket{
		Start: base, End: base.Add(time.Minute), Complete: true,
		RxBytes: 1536, TxBytes: 512,
		RxRateMax: 2048, TxRateMax: 512,
		PingSamples: 2, PingOK: 1, PingAvgMS: 25.5, PingMaxLoss: 50,
		DNSSamples: 1, DNSOK: 1, DNSAvgMS: 4.5,
		HTTPSamples: 1, HTTPOK: 0, HTTPAvgMS: 120,
		Events: 3,
	}
	if got, want := langEN.statsBucketTitle(stats.Minute, b), "12:00–12:01 UTC"; got != want {
		t.Errorf("statsBucketTitle minute EN = %q, want %q", got, want)
	}
	hour := stats.Bucket{Start: base, End: base.Add(time.Hour)}
	if got, want := langES.statsBucketTitle(stats.Hour, hour), "01/03/2026 12:00–13:00 UTC"; got != want {
		t.Errorf("statsBucketTitle hour ES = %q, want %q", got, want)
	}
	day := stats.Bucket{Start: base, End: base.Add(24 * time.Hour)}
	if got, want := langEN.statsBucketTitle(stats.Day, day), "2026-03-01 UTC"; got != want {
		t.Errorf("statsBucketTitle day EN = %q, want %q", got, want)
	}
	if got, want := langES.statsBucketStart(stats.Hour, base), "01/03/2026 12:00 UTC"; got != want {
		t.Errorf("statsBucketStart hour ES = %q, want %q", got, want)
	}

	wantDetail := "↓ 1.5 KiB · ↑ 512 B · peak ↓ 2.0 KiB/s · peak ↑ 512 B/s · " +
		"ping 1/2 · 25.5 ms · max loss 50.0% · DNS 1/1 · 4.5 ms · " +
		"HTTP 0/1 · 120.0 ms · events: 3"
	if got := langEN.statsBucketDetail(b); got != wantDetail {
		t.Errorf("statsBucketDetail EN = %q, want %q", got, wantDetail)
	}
	if got := langES.statsBucketDetail(b); !strings.Contains(got, "25,5 ms") ||
		!strings.Contains(got, "pérdida máx 50,0%") || !strings.Contains(got, "eventos: 3") {
		t.Errorf("statsBucketDetail ES = %q", got)
	}
	b.Complete = false
	if got := langEN.statsBucketDetail(b); !strings.HasSuffix(got, " · in progress") {
		t.Errorf("incomplete bucket detail = %q", got)
	}

	iface := stats.InterfaceStat{
		Name: "eth0", RxBytes: 2048, TxBytes: 1024,
		RxRateAvg: 100, RxRateMax: 200, TxRateAvg: 50, TxRateMax: 60,
	}
	if got, want := langEN.statsInterfaceDetail(iface),
		"↓ 2.0 KiB · ↑ 1.0 KiB · avg ↓ 100 B/s · max ↓ 200 B/s · avg ↑ 50 B/s · max ↑ 60 B/s"; got != want {
		t.Errorf("statsInterfaceDetail = %q, want %q", got, want)
	}

	dest := stats.Destination{
		Protocol: "ping", Target: "1.1.1.1", Samples: 4, OK: 3, SuccessPercent: 75,
		AvgMS: 12.5, MaxMS: 30, LossAvgPercent: 25, LossMaxPercent: 50,
	}
	if got, want := langEN.statsDestinationDetail(dest),
		"4 probes · 3 ok (75.0%) · avg 12.5 ms · max 30.0 ms · avg loss 25.0% · max 50.0%"; got != want {
		t.Errorf("statsDestinationDetail = %q, want %q", got, want)
	}
	dest.LossAvgPercent, dest.LossMaxPercent = 0, 0
	if got := langEN.statsDestinationDetail(dest); strings.Contains(got, "loss") {
		t.Errorf("destination without loss = %q", got)
	}
	proto := stats.ProtocolStat{
		Protocol: "dns", Samples: 2, OK: 1, SuccessPercent: 50, AvgMS: 4.5, MaxMS: 9,
	}
	if got, want := langEN.statsProtocolDetail(proto),
		"2 probes · 1 ok (50.0%) · avg 4.5 ms · max 9.0 ms"; got != want {
		t.Errorf("statsProtocolDetail = %q, want %q", got, want)
	}
	ev := stats.EventStat{Type: "device_appeared", Severity: string(domain.SeverityInfo), Count: 3}
	if got := langES.statsEventDetail(ev); !strings.HasSuffix(got, " · eventos: 3") {
		t.Errorf("statsEventDetail ES = %q", got)
	}
	if got := langEN.statsEventDetail(ev); !strings.HasSuffix(got, " · events: 3") {
		t.Errorf("statsEventDetail EN = %q", got)
	}

	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local)
	peak := &stats.Peak{Value: 30, At: at, Subject: "1.1.1.1"}
	if got, want := langEN.statsPeakDetail(peak, "30.0 ms"),
		"30.0 ms · 1.1.1.1 · 2026-03-01 12:00"; got != want {
		t.Errorf("statsPeakDetail EN = %q, want %q", got, want)
	}
	if got, want := langES.statsPeakDetail(peak, "30,0 ms"),
		"30,0 ms · 1.1.1.1 · 01/03/2026 12:00"; got != want {
		t.Errorf("statsPeakDetail ES = %q, want %q", got, want)
	}
	if got := langEN.statsPeakDetail(nil, "x"); got != "" {
		t.Errorf("nil peak detail = %q", got)
	}
	bp := &stats.BucketPeak{Start: base, Value: 1234}
	if got, want := langEN.statsBucketPeakDetail(stats.Day, bp, "1.2 KiB"),
		"1.2 KiB · 2026-03-01 UTC"; got != want {
		t.Errorf("statsBucketPeakDetail = %q, want %q", got, want)
	}
	if got, want := langES.statsBucketPeakDetail(stats.Minute, bp, "1.2 KiB"),
		"1.2 KiB · 12:00 UTC"; got != want {
		t.Errorf("statsBucketPeakDetail minute = %q, want %q", got, want)
	}
	for in, want := range map[string]string{"ping": "Ping", "dns": "DNS", "http": "HTTP", "x": "x"} {
		if got := statsProtocolTitle(in); got != want {
			t.Errorf("statsProtocolTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
