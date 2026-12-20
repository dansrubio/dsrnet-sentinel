// modules/devices/diff.go
// Pure comparison of two device scans by MAC address.
// Used by the LAN sampler; depends on modules/domain only.

package devices

import (
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// Diff is the result of comparing two scans.
type Diff struct {
	Appeared    []domain.Device
	Disappeared []domain.Device
}

// macKey normalizes a MAC for comparison: trimmed and lowercase.
func macKey(mac string) string { return strings.ToLower(strings.TrimSpace(mac)) }

// dedupByMAC keeps the first entry of every MAC, preserving order.
func dedupByMAC(devices []domain.Device) []domain.Device {
	seen := make(map[string]struct{}, len(devices))
	out := make([]domain.Device, 0, len(devices))
	for _, d := range devices {
		key := macKey(d.MAC)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, d)
	}
	return out
}

// DiffDevices compares prev and cur by MAC. Appeared follows cur order and
// Disappeared follows prev order. An empty prev means every device appeared;
// the sampler suppresses events on its first scan.
func DiffDevices(prev, cur []domain.Device) Diff {
	prevDedup := dedupByMAC(prev)
	curDedup := dedupByMAC(cur)
	prevKeys := make(map[string]struct{}, len(prevDedup))
	for _, d := range prevDedup {
		prevKeys[macKey(d.MAC)] = struct{}{}
	}
	curKeys := make(map[string]struct{}, len(curDedup))
	for _, d := range curDedup {
		curKeys[macKey(d.MAC)] = struct{}{}
	}
	var diff Diff
	for _, d := range curDedup {
		if _, ok := prevKeys[macKey(d.MAC)]; !ok {
			diff.Appeared = append(diff.Appeared, d)
		}
	}
	for _, d := range prevDedup {
		if _, ok := curKeys[macKey(d.MAC)]; !ok {
			diff.Disappeared = append(diff.Disappeared, d)
		}
	}
	return diff
}
