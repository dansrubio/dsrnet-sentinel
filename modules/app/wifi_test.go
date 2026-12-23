// modules/app/wifi_test.go
// Tests for the Wi-Fi scan generation guard and cancellation state (no GTK or hardware needed).
// Depends on the gtkui binding and the standard library.
package main

import (
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
)

func TestWifiScanCurrent(t *testing.T) {
	btn := new(gtkui.Button)
	other := new(gtkui.Button)
	a := &app{wifiScanning: true, wifiScanSeq: 3, wifiScanBtn: btn}
	if !a.wifiScanCurrent(3, btn) {
		t.Fatal("active scan sequence should be current")
	}
	if a.wifiScanCurrent(2, btn) {
		t.Error("old scan sequence should be stale")
	}
	if a.wifiScanCurrent(3, other) {
		t.Error("callback from another button should be stale")
	}
	a.closed = true
	if a.wifiScanCurrent(3, btn) {
		t.Error("closed window callback should be stale")
	}
}

func TestStopWifiScanInvalidatesCallback(t *testing.T) {
	btn := new(gtkui.Button)
	cancelled := false
	a := &app{
		wifiScanning:   true,
		wifiScanSeq:    7,
		wifiScanBtn:    btn,
		wifiScanCancel: func() { cancelled = true },
	}
	seq := a.wifiScanSeq
	a.stopWifiScan()
	if !cancelled {
		t.Error("stopWifiScan did not cancel the running scan")
	}
	if a.wifiScanning {
		t.Error("stopWifiScan left the scan marked as running")
	}
	if a.wifiScanSeq == seq {
		t.Error("stopWifiScan did not advance the scan sequence")
	}
	if a.wifiScanCancel != nil {
		t.Error("stopWifiScan left a cancel function behind")
	}
	if a.wifiScanCurrent(seq, btn) {
		t.Error("callback queued before stopWifiScan is still considered current")
	}
}
