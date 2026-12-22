// modules/platform/deviceinfo_other.go
// Model discovery wiring for systems other than Linux: SSDP/UPnP only.
// Used by registry_other.go and registry_windows.go; depends on deviceinfo.go.

//go:build !linux

package platform

// NewDeviceInfoDiscoverer returns the SSDP/UPnP model discoverer.
func NewDeviceInfoDiscoverer() DeviceInfoDiscoverer { return NewSSDPDeviceInfo() }
