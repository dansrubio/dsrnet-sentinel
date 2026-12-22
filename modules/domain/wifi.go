// modules/domain/wifi.go
// Wireless interface, link status and scanned network types.
// Used by modules/platform and modules/app; depends only on the standard library.

package domain

// WifiInterface describes one wireless network interface and its current link.
type WifiInterface struct {
	Name         string
	MAC          string
	Up           bool
	Connected    bool
	SSID         string
	BSSID        string
	FrequencyMHz int
	Channel      int
	SignalDBM    int // 0 when unknown
	Quality      int // 0..100, -1 when unknown
	Security     string
	BitrateMbps  float64
}

// WifiNetwork describes one network found by a wireless scan.
type WifiNetwork struct {
	SSID         string
	BSSID        string
	FrequencyMHz int
	Channel      int
	SignalDBM    int // 0 when unknown
	Quality      int // 0..100, -1 when unknown
	Security     string
	Connected    bool
}
