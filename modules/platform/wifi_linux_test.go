// modules/platform/wifi_linux_test.go
// Fixture tests for the Wi-Fi output parsers and sysfs detection.
// Run by developers and CI on Linux; depends on modules/platform and the standard library.

//go:build linux

package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseProcNetWireless(t *testing.T) {
	data := []byte(`Inter-| sta-|   Quality        |   Discarded packets               | Missed | WE
 face | tus | link level noise |  nwid crypt frag retry misc | beacon | 22
 wlan0: 0000   70.  -40.  -90.        0      0      0      0      0        0
 wlan1: 0000   42.  -60.  -95.        0      0      0      0      0        0
`)
	got := parseProcNetWireless(data)
	if len(got) != 2 {
		t.Fatalf("interfaces = %d, want 2", len(got))
	}
	if st := got["wlan0"]; st.Quality != 70 || st.SignalDBM != -40 {
		t.Errorf("wlan0 = %+v, want quality 70 signal -40", st)
	}
	if st := got["wlan1"]; st.Quality != 42 || st.SignalDBM != -60 {
		t.Errorf("wlan1 = %+v, want quality 42 signal -60", st)
	}
}

func TestParseIwLink(t *testing.T) {
	data := []byte(`Connected to AA:BB:CC:DD:EE:FF (on wlan0)
	SSID: HomeNet
	freq: 2437
	RX: 123456 bytes (123 packets)
	TX: 654321 bytes (456 packets)
	signal: -47 dBm
	rx bitrate: 300.0 MBit/s
	tx bitrate: 433.3 MBit/s
`)
	link := parseIwLink(data)
	if !link.Connected {
		t.Fatal("Connected = false, want true")
	}
	if link.SSID != "HomeNet" || link.BSSID != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("SSID/BSSID = %q/%q", link.SSID, link.BSSID)
	}
	if link.FrequencyMHz != 2437 || link.SignalDBM != -47 {
		t.Errorf("freq/signal = %d/%d", link.FrequencyMHz, link.SignalDBM)
	}
	if link.BitrateMbps != 433.3 {
		t.Errorf("BitrateMbps = %v, want 433.3", link.BitrateMbps)
	}
	if got := parseIwLink([]byte("Not connected.\n")); got.Connected {
		t.Errorf("Not connected parsed as connected: %+v", got)
	}
}

func TestParseIwScan(t *testing.T) {
	data := []byte(`BSS aa:bb:cc:dd:ee:01(on wlan0)
	freq: 2437
	capability: ESS Privacy ShortSlotTime (0x0411)
	signal: -40.00 dBm
	SSID: Alpha
	RSN:     * Version: 1
	         * Group cipher: CCMP
	         * Pairwise ciphers: CCMP
	         * Authentication suites: PSK
BSS aa:bb:cc:dd:ee:02(on wlan0)
	freq: 5180
	capability: ESS Privacy (0x0411)
	signal: -55.00 dBm
	SSID: Beta
	RSN:     * Version: 1
	         * Authentication suites: SAE PSK
BSS aa:bb:cc:dd:ee:03(on wlan0)
	freq: 2412
	capability: ESS (0x0401)
	signal: -70.00 dBm
	SSID: 
BSS aa:bb:cc:dd:ee:04(on wlan0)
	freq: 5745
	capability: ESS Privacy (0x0411)
	signal: -60.00 dBm
	SSID: Gamma
	WPA:     * Version: 1
	         * Authentication suites: PSK
`)
	nets := parseIwScan(data)
	if len(nets) != 4 {
		t.Fatalf("networks = %d, want 4", len(nets))
	}
	want := []struct {
		ssid, bssid, sec string
		freq, channel    int
		signal           int
	}{
		{"Alpha", "aa:bb:cc:dd:ee:01", "wpa2", 2437, 6, -40},
		{"Beta", "aa:bb:cc:dd:ee:02", "wpa2/wpa3", 5180, 36, -55},
		{"Gamma", "aa:bb:cc:dd:ee:04", "wpa", 5745, 149, -60},
		{"", "aa:bb:cc:dd:ee:03", "open", 2412, 1, -70},
	}
	for i, w := range want {
		n := nets[i]
		if n.SSID != w.ssid || n.BSSID != w.bssid || n.Security != w.sec {
			t.Errorf("net[%d] = %q/%q/%q, want %q/%q/%q",
				i, n.SSID, n.BSSID, n.Security, w.ssid, w.bssid, w.sec)
		}
		if n.FrequencyMHz != w.freq || n.Channel != w.channel || n.SignalDBM != w.signal {
			t.Errorf("net[%d] freq/ch/signal = %d/%d/%d, want %d/%d/%d",
				i, n.FrequencyMHz, n.Channel, n.SignalDBM, w.freq, w.channel, w.signal)
		}
		if n.Quality < 0 || n.Quality > 100 {
			t.Errorf("net[%d] quality = %d, want 0..100", i, n.Quality)
		}
	}
}

func TestParseNmcliWifi(t *testing.T) {
	data := []byte(`Cafe\:Guest:AA\:BB\:CC\:DD\:EE\:01:6:2437 MHz:82:WPA2 WPA3
Alpha:AA\:BB\:CC\:DD\:EE\:02:36:5180 MHz:64:WPA2 802.1X
Open:AA\:BB\:CC\:DD\:EE\:03:1:2412 MHz:30:--
`)
	nets := parseNmcliWifi(data)
	if len(nets) != 3 {
		t.Fatalf("networks = %d, want 3", len(nets))
	}
	first := nets[0]
	if first.SSID != "Cafe:Guest" || first.BSSID != "aa:bb:cc:dd:ee:01" ||
		first.Channel != 6 || first.FrequencyMHz != 2437 || first.Quality != 82 ||
		first.SignalDBM != -59 || first.Security != "wpa2/wpa3" {
		t.Errorf("first = %+v", first)
	}
	if nets[1].Security != "enterprise" {
		t.Errorf("second security = %q, want enterprise", nets[1].Security)
	}
	if nets[2].Security != "open" || nets[2].SSID != "Open" {
		t.Errorf("third = %+v", nets[2])
	}
}

func TestNormalizeNmcliSecurity(t *testing.T) {
	cases := map[string]string{
		"":            "open",
		"--":          "open",
		"WPA2":        "wpa2",
		"WPA2 WPA3":   "wpa2/wpa3",
		"WPA3":        "wpa3",
		"WPA":         "wpa",
		"WEP":         "wep",
		"WPA2 802.1X": "enterprise",
		"OWE":         "owe",
	}
	for in, want := range cases {
		if got := normalizeNmcliSecurity(in); got != want {
			t.Errorf("normalizeNmcliSecurity(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFrequencyToChannel(t *testing.T) {
	cases := map[int]int{
		2412: 1, 2437: 6, 2472: 13, 2484: 14,
		5180: 36, 5745: 149, 5955: 1, 6000: 10, 0: 0,
	}
	for freq, want := range cases {
		if got := frequencyToChannel(freq); got != want {
			t.Errorf("frequencyToChannel(%d) = %d, want %d", freq, got, want)
		}
	}
}

func TestSysfsWirelessNames(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join(root, "wlan0", "phy80211"),
		filepath.Join(root, "wlan1", "wireless"),
		filepath.Join(root, "eth0"),
		filepath.Join(root, "lo"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := sysfsWirelessNames(root)
	if len(got) != 2 || got[0] != "wlan0" || got[1] != "wlan1" {
		t.Errorf("names = %v, want [wlan0 wlan1]", got)
	}
}

func TestQualityFromDBM(t *testing.T) {
	if got := qualityFromDBM(0); got != -1 {
		t.Errorf("qualityFromDBM(0) = %d, want -1", got)
	}
	if got := qualityFromDBM(-50); got != 100 {
		t.Errorf("qualityFromDBM(-50) = %d, want 100", got)
	}
	if got := qualityFromDBM(-100); got != 0 {
		t.Errorf("qualityFromDBM(-100) = %d, want 0", got)
	}
}

func TestLinuxWifiInspectorRejectsEmptyInterface(t *testing.T) {
	if _, err := NewWifiInspector().Scan(context.Background(), "  "); err == nil {
		t.Fatal("expected an error for an empty interface")
	}
}
