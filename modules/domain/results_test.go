// modules/domain/results_test.go
// Tests for the result types.
// Run by developers and CI; depends on modules/domain.

package domain

import "testing"

func TestDeviceValid(t *testing.T) {
	const ip = "192.0.2.1"
	tests := []struct {
		ip, mac string
		want    bool
	}{
		{ip, "aa:bb:cc:dd:ee:ff", true},
		{ip, "00:11:22:33:44:55", true},
		{"", "aa:bb:cc:dd:ee:ff", false},
		{ip, "", false},
		{ip, "AA:BB:CC:DD:EE:FF", false},
		{ip, "aa-bb-cc-dd-ee-ff", false},
		{ip, "aabb.ccdd.eeff", false},
		{ip, "aa:bb:cc:dd:ee:fg", false},
		{ip, "aa:bb:cc:dd:ee", false},
	}
	for _, tt := range tests {
		if got := (Device{IP: tt.ip, MAC: tt.mac}).Valid(); got != tt.want {
			t.Errorf("Valid(%q, %q) = %v, want %v", tt.ip, tt.mac, got, tt.want)
		}
	}
}
