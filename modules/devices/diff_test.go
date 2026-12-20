// modules/devices/diff_test.go
// Tests for DiffDevices: appeared and disappeared detection by MAC.
// Run by developers and CI; depends on modules/devices and modules/domain.

package devices

import (
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

var (
	devA = domain.Device{IP: "192.168.1.10", MAC: "aa:bb:cc:dd:ee:0a", Iface: "eth0"}
	devB = domain.Device{IP: "192.168.1.11", MAC: "aa:bb:cc:dd:ee:0b", Iface: "eth0"}
)

func TestDiffDevicesEmptyPrev(t *testing.T) {
	diff := DiffDevices(nil, []domain.Device{devA, devB})
	if len(diff.Appeared) != 2 || len(diff.Disappeared) != 0 {
		t.Fatalf("diff = %+v, want 2 appeared, 0 disappeared", diff)
	}
}

func TestDiffDevicesAppearedAndDisappeared(t *testing.T) {
	diff := DiffDevices([]domain.Device{devA}, []domain.Device{devB})
	if len(diff.Appeared) != 1 || diff.Appeared[0].MAC != devB.MAC {
		t.Errorf("Appeared = %+v, want [B]", diff.Appeared)
	}
	if len(diff.Disappeared) != 1 || diff.Disappeared[0].MAC != devA.MAC {
		t.Errorf("Disappeared = %+v, want [A]", diff.Disappeared)
	}
}

func TestDiffDevicesUnchangedCaseInsensitiveMAC(t *testing.T) {
	upper := devA
	upper.MAC = "AA:BB:CC:DD:EE:0A"
	diff := DiffDevices([]domain.Device{devA}, []domain.Device{upper})
	if len(diff.Appeared) != 0 || len(diff.Disappeared) != 0 {
		t.Fatalf("diff = %+v, want unchanged", diff)
	}
}
