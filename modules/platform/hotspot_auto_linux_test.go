// modules/platform/hotspot_auto_linux_test.go
// Unit tests for the NetworkManager hotspot fallback argument builders and parsers.
// Used by `go test ./modules/platform`; depends only on hotspot types and the standard library.

//go:build linux

package platform

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

func TestBuildNetworkManagerArgsDefault(t *testing.T) {
	cfg := hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0"}})
	args, err := BuildNetworkManagerArgs(cfg)
	if err != nil {
		t.Fatalf("default args: %v", err)
	}
	want := []string{
		"connection", "add", "type", "wifi", "ifname", "wlan0",
		"con-name", "hostpos-wifi-wlan0", "autoconnect", "no",
		"wifi.mode", "ap", "wifi.ssid", "HostPOS", "wifi.band", "bg", "wifi.channel", "6",
		"ipv4.method", "shared", "ipv4.addresses", "192.168.50.1/24",
		"ipv4.shared-dhcp-range", "192.168.50.10,192.168.50.200",
		"ipv4.shared-dhcp-lease-time", "720",
		"wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.psk", "HostPOS-WiFi-2026",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args mismatch:\n got %q\nwant %q", args, want)
	}
}

func TestBuildNetworkManagerArgsBandsAndValidation(t *testing.T) {
	base := hotspot.DefaultConfig([]hotspot.Adapter{{Name: "wlan0"}})
	cfg := base
	cfg.Band = hotspot.Band5
	args, err := BuildNetworkManagerArgs(cfg)
	if err != nil {
		t.Fatalf("5 GHz args: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "wifi.band a wifi.channel 36") {
		t.Fatalf("5 GHz band args = %v", args)
	}
	cfg = base
	cfg.Channel24 = 0
	cfg.Channel5 = 44
	args, err = BuildNetworkManagerArgs(cfg)
	if err != nil || !strings.Contains(strings.Join(args, " "), "wifi.band a wifi.channel 44") {
		t.Fatalf("auto 5 GHz args = %v, %v", args, err)
	}
	cases := []struct {
		name string
		edit func(*hotspot.Config)
		want string
	}{
		{"wpa3", func(c *hotspot.Config) { c.Security = hotspot.SecWPA3 }, "hostapd"},
		{"open", func(c *hotspot.Config) { c.Security = hotspot.SecOpen; c.Passphrase = "" }, "hostapd"},
		{"hidden", func(c *hotspot.Config) { c.Hidden = true }, "oculto"},
		{"dual", func(c *hotspot.Config) { c.Band = hotspot.BandDual }, "Dual Band"},
		{"channel", func(c *hotspot.Config) { c.Channel24 = 36 }, "2.4 GHz"},
		{"short password", func(c *hotspot.Config) { c.Passphrase = "short" }, "passphrase"},
	}
	for _, tc := range cases {
		cfg := base
		tc.edit(&cfg)
		if _, err := BuildNetworkManagerArgs(cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want substring %q", tc.name, err, tc.want)
		}
	}
}

func TestParseNetworkManagerPermissionsAndRuntime(t *testing.T) {
	all := strings.Join([]string{
		"org.freedesktop.NetworkManager.wifi.share.protected:yes",
		"org.freedesktop.NetworkManager.settings.modify.system:yes",
		"org.freedesktop.NetworkManager.settings.modify.own:yes",
		"org.freedesktop.NetworkManager.network-control:yes",
	}, "\n")
	if ok, missing := checkNMPermissions(all); !ok || len(missing) != 0 {
		t.Fatalf("all permissions: ok=%v missing=%v", ok, missing)
	}
	partial := strings.Replace(all, "wifi.share.protected:yes", "wifi.share.protected:auth", 1)
	ok, missing := checkNMPermissions(partial)
	if ok || len(missing) != 1 || !strings.Contains(missing[0], "wifi.share.protected=auth") {
		t.Fatalf("partial permissions: ok=%v missing=%v", ok, missing)
	}
	if !parseNMRunning("running:connected\n") {
		t.Fatal("running output not recognized")
	}
	if parseNMRunning("asleep:connected\n") {
		t.Fatal("not-running output accepted")
	}
	if !nmStateConnected("100 (connected)") || nmStateConnected("30 (disconnected)") {
		t.Fatal("connection state parsing failed")
	}
	fields := parseNMFieldLines("GENERAL.CONNECTION:hostpos-wifi-wlan0\nGENERAL.STATE:100 (connected)\n")
	if fields["GENERAL.CONNECTION"] != "hostpos-wifi-wlan0" || fields["GENERAL.STATE"] != "100 (connected)" {
		t.Fatalf("parsed fields = %v", fields)
	}
}
