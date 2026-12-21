// modules/dashboard/format.go
// Human-readable amount and rate formatting for the native GUI.
// Used by the GUI sections; depends only on the standard library.
package dashboard

import (
	"fmt"
	"math"
)

// byteUnits are the suffixes FormatBytes walks through.
var byteUnits = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}

// FormatBytes writes a byte count in short human form: "512 B", "1.5 MiB".
// Whole values below a kibibyte keep no decimals; larger ones get one.
func FormatBytes(n uint64) string {
	v := float64(n)
	unit := 0
	for v >= 1024 && unit < len(byteUnits)-1 {
		v /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, byteUnits[unit])
}

// FormatRate writes a bytes-per-second rate like FormatBytes plus "/s":
// "0 B/s", "1.5 MiB/s". Negative and NaN rates count as zero.
func FormatRate(bytesPerSecond float64) string {
	if math.IsNaN(bytesPerSecond) || bytesPerSecond < 0 {
		return "0 B/s"
	}
	v := bytesPerSecond
	unit := 0
	for v >= 1024 && unit < len(byteUnits)-1 {
		v /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%.0f B/s", v)
	}
	return fmt.Sprintf("%.1f %s/s", v, byteUnits[unit])
}
