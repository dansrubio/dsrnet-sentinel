// modules/platform/hotspot_linux_test.go
// Unit tests for Linux hotspot parsers and hostapd/dnsmasq/nftables/tc configuration builders.
// Used by `go test ./modules/platform`; depends on hotspot types and pure parser/build functions.
//go:build linux

package platform

import (
	"strings"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

const iwPhyFixture = `Wiphy phy0
	wiphy index: 0
	Supported interface modes:
		 * IBSS
		 * managed
		 * AP
		 * monitor
	Band 1:
		Capabilities: 0x116e
			HT20/HT40
			RX LDPC
			TX STBC
			VHT Capabilities (0x338001b2)
			HE Iftypes: managed
		Frequencies:
			* 2412.0 MHz [1] (20.0 dBm)
			* 2437.0 MHz [6] (20.0 dBm) (no IR)
			* 2462.0 MHz [11] (20.0 dBm) (disabled)
	Band 2:
		Capabilities: 0x116e
			HT20/HT40
			VHT Capabilities (0x338001b2)
		Frequencies:
			* 5180.0 MHz [36] (23.0 dBm) (no IR)
			* 5200.0 MHz [40] (23.0 dBm) (no IR)
	Supported commands:
		 new_interface
		 start_ap
		 stop_ap
	valid interface combinations:
		 * #{ managed } <= 1, #{ AP, mesh point } <= 16, #channels <= 1, STA/AP BI must match
	Maximum associated stations in AP mode: 32
	Device supports per-vif TX power setting
`

func TestParseIWPhyInfo(t *testing.T) {
	phy := parseIWPhyInfo(iwPhyFixture)
	if !phy.supportsStartAP {
		t.Fatal("start_ap command not detected")
	}
	if !phy.txPowerConfigurable {
		t.Fatal("per-vif TX power setting not detected")
	}
	if phy.maxAPInterfaces != 16 {
		t.Fatalf("maxAPInterfaces = %d, want 16", phy.maxAPInterfaces)
	}
	if phy.dualBandCapable {
		t.Fatal("single-channel combination must not be dual-band capable")
	}
	if len(phy.bands) != 2 {
		t.Fatalf("bands = %+v, want 2", phy.bands)
	}
	b24 := phy.bands[0]
	if b24.Band != hotspot.Band24 || len(b24.Channels) != 3 {
		t.Fatalf("2.4GHz band = %+v", b24)
	}
	if !b24.Channels[1].NoIR || !b24.Channels[2].Disabled || b24.Channels[0].NoIR || b24.Channels[0].Disabled {
		t.Fatalf("channel flags = %+v", b24.Channels)
	}
	if !containsInt(b24.WidthsMHz, 20) || !containsInt(b24.WidthsMHz, 40) {
		t.Fatalf("2.4GHz widths = %v", b24.WidthsMHz)
	}
	if !containsStr(b24.Standards, hotspot.StandardN) || !containsStr(b24.Standards, hotspot.StandardAC) {
		t.Fatalf("2.4GHz standards = %v", b24.Standards)
	}
	b5 := phy.bands[1]
	if b5.Band != hotspot.Band5 || len(b5.Channels) != 2 {
		t.Fatalf("5GHz band = %+v", b5)
	}
	if !b5.Channels[0].NoIR || !containsInt(b5.WidthsMHz, 80) {
		t.Fatalf("5GHz channels/widths = %+v / %v", b5.Channels, b5.WidthsMHz)
	}

	// A combination that explicitly allows two APs on two channels enables dual-band.
	combo := parseComboLine("* #{ managed } <= 1, #{ AP } <= 2, #channels <= 2")
	if combo.ap != 2 || combo.channels != 2 {
		t.Fatalf("combo = %+v", combo)
	}
}

func TestParseIWDevInfo(t *testing.T) {
	res := parseIWDevInfo("Interface wlan0\n\tifindex 3\n\twiphy 0\n\ttype AP\n")
	if res.phy != "phy0" || res.typeName != "AP" {
		t.Fatalf("iw dev info = %+v", res)
	}
}

func TestParseStationDumpAndNeighbors(t *testing.T) {
	out := `Station aa:bb:cc:dd:ee:01 (on wlan0)
	signal: 	-58 [-62, -59] dBm
	signal avg:	-60 dBm
	connected time:	125 seconds
	inactive time:	3500 ms
	rx bytes:	1048576
	tx bytes:	2048
Station aa:bb:cc:dd:ee:02 (on wlan0)
	signal: 	-75 dBm
	connected time:	2 minutes 5 seconds
	inactive time:	1 second
	rx bytes:	100
	tx bytes:	200
Station not-a-mac (on wlan0)
	signal:	-10 dBm
`
	stations := parseStationDump(out)
	if len(stations) != 2 {
		t.Fatalf("stations = %+v, want 2", stations)
	}
	s := stations[0]
	if s.MAC != "aa:bb:cc:dd:ee:01" || !s.HasSignal || s.SignalDBM != -58 {
		t.Fatalf("first station signal = %+v", s)
	}
	if s.ConnectedMS != 125000 || s.InactiveMS != 3500 || s.RxBytes != 1048576 || s.TxBytes != 2048 {
		t.Fatalf("first station counters = %+v", s)
	}
	s = stations[1]
	if s.ConnectedMS != 125000 || s.InactiveMS != 1000 || s.SignalDBM != -75 {
		t.Fatalf("second station = %+v", s)
	}

	neigh := `192.168.50.10 dev wlan0 lladdr AA:BB:CC:DD:EE:01 REACHABLE
192.168.50.11 dev wlan0 lladdr aa:bb:cc:dd:ee:02 STALE
192.168.50.99 dev wlan0 FAILED
not-an-ip dev wlan0 lladdr aa:bb:cc:dd:ee:03 REACHABLE`
	got := parseNeighbors(neigh)
	if len(got) != 2 || got[0].MAC != "aa:bb:cc:dd:ee:01" || got[0].IP != "192.168.50.10" || got[1].IP != "192.168.50.11" {
		t.Fatalf("neighbors = %+v", got)
	}
}

func TestBuildHostapdConfig(t *testing.T) {
	cfg := hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0", SupportsAP: true}})
	cfg.Band = hotspot.Band24
	cfg.Channel24 = 6
	cfg.Width24 = 40
	cfg.Standard = hotspot.StandardN
	cfg.Hidden = true
	cfg.ClientIsolation = true
	cfg.SSID = "Mi Red"
	cfg.Security = hotspot.SecWPA2
	cfg.Passphrase = "una frase segura 123"
	out, err := BuildHostapdConfig(cfg)
	if err != nil {
		t.Fatalf("WPA2 config: %v", err)
	}
	for _, want := range []string{
		"interface=wlan0\n", "ssid=Mi Red\n", "hw_mode=g\n", "channel=6\n", "ignore_broadcast_ssid=1\n",
		"ieee80211n=1\n", "ht_capab=[HT40", "ap_isolate=1\n", "wps_state=0\n", "wpa=2\n", "wpa_key_mgmt=WPA-PSK\n",
		"wpa_passphrase=una frase segura 123\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("WPA2 config missing %q:\n%s", want, out)
		}
	}

	cfg.Security = hotspot.SecWPA3
	out, err = BuildHostapdConfig(cfg)
	if err != nil || !strings.Contains(out, "wpa_key_mgmt=SAE\n") || !strings.Contains(out, "ieee80211w=2\n") {
		t.Fatalf("WPA3 config = %v\n%s", err, out)
	}
	cfg.Security = hotspot.SecMixed
	out, err = BuildHostapdConfig(cfg)
	if err != nil || !strings.Contains(out, "wpa_key_mgmt=WPA-PSK SAE\n") || !strings.Contains(out, "ieee80211w=1\n") {
		t.Fatalf("mixed config = %v\n%s", err, out)
	}
	cfg.Security = hotspot.SecOpen
	cfg.Passphrase = ""
	out, err = BuildHostapdConfig(cfg)
	if err != nil || !strings.Contains(out, "wpa=0\n") {
		t.Fatalf("open config = %v\n%s", err, out)
	}
	if strings.Contains(out, "wpa_passphrase") {
		t.Fatalf("open config must not contain passphrase:\n%s", out)
	}

	cfg.Band = hotspot.Band5
	cfg.Channel5 = 36
	cfg.Width5 = 80
	cfg.Standard = hotspot.StandardAC
	cfg.Security = hotspot.SecWPA2
	cfg.Passphrase = "otra frase segura"
	out, err = BuildHostapdConfig(cfg)
	if err != nil {
		t.Fatalf("5GHz config: %v", err)
	}
	for _, want := range []string{"hw_mode=a\n", "channel=36\n", "ieee80211ac=1\n", "vht_oper_chwidth=1\n", "vht_oper_centr_freq_seg0_idx=42\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("5GHz config missing %q:\n%s", want, out)
		}
	}

	cfg.Band = hotspot.BandDual
	if _, err := BuildHostapdConfig(cfg); err == nil {
		t.Fatal("dual band must be rejected for a single hostapd interface")
	}
	cfg.Band = hotspot.Band24
	cfg.Adapter = "wlan0; rm -rf /"
	if _, err := BuildHostapdConfig(cfg); err == nil {
		t.Fatal("unsafe interface name must be rejected")
	}
	cfg.Adapter = "wlan0"
	cfg.SSID = "bad\nssid=evil"
	if _, err := BuildHostapdConfig(cfg); err == nil {
		t.Fatal("newline in SSID must be rejected")
	}
}

func TestBuildDNSMasqConfig(t *testing.T) {
	cfg := hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0"}})
	reservations := []hotspot.Reservation{
		{MAC: "AA:BB:CC:DD:EE:01", IP: "192.168.50.20", Name: "Portátil"},
		{MAC: "aa:bb:cc:dd:ee:02", IP: "192.168.50.21", Name: "bad,name"},
		{MAC: "invalid", IP: "192.168.50.22", Name: "ignored"},
	}
	out, err := BuildDNSMasqConfig(cfg, reservations)
	if err != nil {
		t.Fatalf("dnsmasq config: %v", err)
	}
	for _, want := range []string{
		"interface=wlan0\n", "dhcp-range=192.168.50.10,192.168.50.200,255.255.255.0,720\n",
		"dhcp-option=option:router,192.168.50.1\n",
		"dhcp-option=option:dns-server,1.1.1.1,8.8.8.8\n",
		"dhcp-host=aa:bb:cc:dd:ee:01,192.168.50.20,Portátil\n",
		"dhcp-host=aa:bb:cc:dd:ee:02,192.168.50.21,bad_name\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dnsmasq config missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ignored") {
		t.Fatalf("invalid reservation should be skipped:\n%s", out)
	}
	bad := cfg
	bad.DHCP.RangeStart = "192.168.60.10"
	if _, err := BuildDNSMasqConfig(bad, nil); err == nil {
		t.Fatal("out-of-subnet DHCP range must be rejected")
	}
	bad = cfg
	bad.Adapter = "wlan0\ninterface=eth0"
	if _, err := BuildDNSMasqConfig(bad, nil); err == nil {
		t.Fatal("unsafe interface name must be rejected")
	}
}

func TestBuildAccessPolicyAndInternetScripts(t *testing.T) {
	cfg := hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0"}})
	cfg.WhitelistOn = true
	cfg.ClientIsolation = true
	allow := []string{"AA:BB:CC:DD:EE:01", "not-a-mac", "aa:bb:cc:dd:ee:02", "aa:bb:cc:dd:ee:01"}
	deny := []string{"AA:BB:CC:DD:EE:02"}

	out, err := BuildAccessPolicyScript(cfg, allow, deny, true)
	if err != nil {
		t.Fatalf("access policy: %v", err)
	}
	for _, want := range []string{
		"table inet hostpos_wifi {", "set deny { type ether_addr; elements = { aa:bb:cc:dd:ee:02 } }",
		"set allow { type ether_addr; elements = { aa:bb:cc:dd:ee:01 } }",
		`iifname "wlan0" ether saddr @deny drop`,
		`iifname "wlan0" ether saddr != @allow drop`,
		`iifname "wlan0" oifname "wlan0" drop`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("access script missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "not-a-mac") {
		t.Fatalf("invalid MAC must be filtered:\n%s", out)
	}

	// Whitelist enabled with no entries denies all, and no undefined @deny set is referenced.
	cfg.ClientIsolation = false
	cfg.AllowInternet = false
	out, err = BuildAccessPolicyScript(cfg, nil, nil, true)
	if err != nil {
		t.Fatalf("whitelist-only policy: %v", err)
	}
	if strings.Contains(out, "@deny") || strings.Contains(out, "@allow") {
		t.Fatalf("undefined sets referenced in script:\n%s", out)
	}
	if !strings.Contains(out, `iifname "wlan0" drop`) {
		t.Fatalf("empty whitelist must drop all:\n%s", out)
	}
	if !strings.Contains(out, `ip daddr 192.168.50.0/24 accept`) || !strings.Contains(out, `ip daddr != 192.168.50.0/24 drop`) {
		t.Fatalf("internet block rules missing:\n%s", out)
	}

	// Client isolation with no blacklist must not reference @deny.
	cfg = hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0"}})
	cfg.ClientIsolation = true
	out, err = BuildAccessPolicyScript(cfg, nil, nil, false)
	if err != nil || strings.Contains(out, "@deny") {
		t.Fatalf("isolation policy references undefined set: %v\n%s", err, out)
	}

	bad := cfg
	bad.Adapter = "wlan0\"; drop"
	if _, err := BuildAccessPolicyScript(bad, nil, nil, false); err == nil {
		t.Fatal("unsafe interface name must be rejected")
	}
	if _, err := BuildInternetBlockScript("wlan0", true); err != nil {
		t.Fatal(err)
	}
	if out, err := BuildInternetBlockScript("wlan0", false); err != nil || out != "" {
		t.Fatalf("unblocked internet script = %q, %v", out, err)
	}
	if _, err := BuildInternetBlockScript("bad iface", true); err == nil {
		t.Fatal("unsafe interface name must be rejected")
	}
}

func TestBuildTCPlan(t *testing.T) {
	cfg := hotspot.BandwidthConfig{
		Enabled: true, GlobalDownKbps: 10000, GlobalUpKbps: 5000,
		Limits: map[string]hotspot.DeviceLimit{
			"aa:bb:cc:dd:ee:01": {MAC: "aa:bb:cc:dd:ee:01", DownKbps: 2000, UpKbps: 1000},
			"aa:bb:cc:dd:ee:02": {MAC: "aa:bb:cc:dd:ee:02", DownKbps: 0, UpKbps: 0},
		},
	}
	stations := []hotspot.Station{
		{MAC: "AA:BB:CC:DD:EE:01", IP: "192.168.50.20"},
		{MAC: "aa:bb:cc:dd:ee:02", IP: "192.168.50.21"},
		{MAC: "aa:bb:cc:dd:ee:03", IP: "not-an-ip"},
	}
	egress, ingress, devices, err := buildTCPlan("wlan0", cfg, stations)
	if err != nil {
		t.Fatalf("tc plan: %v", err)
	}
	if len(devices) != 1 || devices[0].IP != "192.168.50.20" || devices[0].Down != 2000 || devices[0].Up != 1000 {
		t.Fatalf("devices = %+v", devices)
	}
	joined := joinPlan(egress) + joinPlan(ingress)
	for _, want := range []string{
		"qdisc replace dev wlan0 root handle 1: htb default 30",
		"class replace dev wlan0 parent 1:1 classid 1:100 htb rate 2000kbit ceil 2000kbit",
		"filter replace dev wlan0 parent 1: protocol ip prio 1 u32 match ip dst 192.168.50.20/32 flowid 1:100",
		"qdisc add dev wlan0 handle ffff: ingress",
		"filter add dev wlan0 parent ffff: protocol ip pref 1 u32 match ip src 192.168.50.20/32 police rate 1000kbit burst 64k drop flowid :1",
		"filter add dev wlan0 parent ffff: protocol ip pref 100 u32 match u32 0 0 police rate 5000kbit burst 64k drop flowid :1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("tc plan missing %q\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "not-an-ip") || strings.Contains(joined, "192.168.50.21") {
		t.Fatalf("plan must skip invalid or unlimited stations:\n%s", joined)
	}
	if _, _, _, err := buildTCPlan("wlan0;evil", cfg, stations); err == nil {
		t.Fatal("unsafe interface must be rejected")
	}
	empty := hotspot.BandwidthConfig{Enabled: true}
	if e, i, d, err := buildTCPlan("wlan0", empty, nil); err != nil || len(e) != 0 || len(i) != 0 || len(d) != 0 {
		t.Fatalf("empty plan should be nil: %v %v %v %v", e, i, d, err)
	}
}

func joinPlan(cmds [][]string) string {
	var b strings.Builder
	for _, args := range cmds {
		b.WriteString(strings.Join(args, " "))
		b.WriteByte('\n')
	}
	return b.String()
}

func TestParseOUILine(t *testing.T) {
	out := map[string]string{}
	parseOUILine("00:50:F2   (hex)\t\tMicrosoft Corporation", out)
	parseOUILine("001122\t(hex) Acme Networks", out)
	parseOUILine("C85B76\t(hex) Test \t Vendor", out)
	parseOUILine("invalid line", out)
	if out["0050F2"] != "Microsoft Corporation" {
		t.Fatalf("OUI parsed = %+v", out)
	}
	if out["001122"] != "Acme Networks" {
		t.Fatalf("OUI parsed = %+v", out)
	}
	if out["C85B76"] != "Test \t Vendor" {
		t.Fatalf("OUI parsed = %+v", out)
	}
	if len(out) != 3 {
		t.Fatalf("invalid OUI line should be ignored: %+v", out)
	}
}

func containsInt(list []int, want int) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func containsStr(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
