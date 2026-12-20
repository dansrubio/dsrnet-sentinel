// modules/cmd/sentinel/devices_test.go
// Tests for the "sentinel devices" command against a seeded store.
// Used by go test only; depends on the fixtures of common_test.go, modules/domain and modules/store.

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// seedDevices writes device_present samples: A present 30s ago on eth0, B
// present 1m ago on wlan0, C present 10m ago (outside the default window) and
// D whose newest sample (20s ago) says absent.
func seedDevices(t *testing.T, env testEnv) {
	t.Helper()
	now := time.Now().UTC()
	env.seed(t, func(ctx context.Context, w *store.Writer) {
		m := func(age time.Duration, mac, ip, iface, hostname, vendor string, v float64) domain.Metric {
			return domain.Metric{
				Timestamp: now.Add(-age), Source: "lan", Metric: "device_present",
				Labels: domain.Labels{
					"mac": mac, "ip": ip, "iface": iface, "hostname": hostname, "vendor": vendor,
				},
				Value: v,
			}
		}
		batch := []domain.Metric{
			m(30*time.Second, "aa:bb:cc:dd:ee:0a", "192.168.1.10", "eth0", "host-a", "VendorA", 1),
			m(time.Minute, "aa:bb:cc:dd:ee:0b", "192.168.1.11", "wlan0", "", "", 1),
			m(10*time.Minute, "aa:bb:cc:dd:ee:0c", "192.168.1.12", "eth0", "host-c", "", 1),
			m(20*time.Second, "aa:bb:cc:dd:ee:0d", "192.168.1.13", "eth0", "", "", 0),
		}
		if _, err := w.WriteMetrics(ctx, batch); err != nil {
			t.Fatalf("write metrics: %v", err)
		}
	})
}

func TestDevicesListsPresentDevicesInWindow(t *testing.T) {
	env := newTestEnv(t)
	seedDevices(t, env)

	code, out, errText := execCLI(t, env, "devices", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	payload := decodeJSON[devicesPayload](t, out)
	if payload.Count != 2 || len(payload.Devices) != 2 {
		t.Fatalf("payload = %+v, want 2 devices", payload)
	}
	if payload.Devices[0].MAC != "aa:bb:cc:dd:ee:0a" || payload.Devices[0].Hostname != "host-a" || payload.Devices[0].Vendor != "VendorA" {
		t.Errorf("first device = %+v, want host-a/VendorA", payload.Devices[0])
	}
	if payload.Devices[1].MAC != "aa:bb:cc:dd:ee:0b" || payload.Devices[1].Iface != "wlan0" {
		t.Errorf("second device = %+v, want the wlan0 device", payload.Devices[1])
	}
}

func TestDevicesIfaceFilter(t *testing.T) {
	env := newTestEnv(t)
	seedDevices(t, env)

	code, out, errText := execCLI(t, env, "devices", "--iface", "wlan0", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	payload := decodeJSON[devicesPayload](t, out)
	if payload.Count != 1 || payload.Devices[0].MAC != "aa:bb:cc:dd:ee:0b" {
		t.Errorf("payload = %+v, want only the wlan0 device", payload)
	}
}

func TestDevicesNoDataIsExit2(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, nil) // database exists but holds no LAN scans

	code, _, _ := execCLI(t, env, "devices", "--format", "json")
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

func TestDevicesNarrowWindowIsExit2(t *testing.T) {
	env := newTestEnv(t)
	seedDevices(t, env)

	code, _, errText := execCLI(t, env, "devices", "--since", "10s", "--format", "json")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 (stderr: %s)", code, errText)
	}
}

func TestDevicesZeroSinceIsExit1(t *testing.T) {
	env := newTestEnv(t)
	seedDevices(t, env)

	code, _, errText := execCLI(t, env, "devices", "--since", "0s")
	if code != 1 || !strings.Contains(errText, "--since must be greater than 0") {
		t.Errorf("exit code = %d (stderr: %q), want 1 with the --since message", code, errText)
	}
}
