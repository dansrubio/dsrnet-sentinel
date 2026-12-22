// modules/platform/wifi_other.go
// Wi-Fi inspection wiring for systems other than Linux, which reports ErrNotSupported.
// Used by Detect on Windows and other systems; depends on stubs.go and interfaces.go.

//go:build !linux

package platform

// NewWifiInspector returns a stub that reports ErrNotSupported.
func NewWifiInspector() WifiInspector { return stubWifi{ErrNotSupported} }
