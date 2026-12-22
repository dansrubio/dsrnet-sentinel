// modules/platform/routes_other.go
// Default gateway stub for systems other than Linux: routes are not read there.
// Used by netinfo.go (ListInterfaces); depends on nothing.

//go:build !linux

package platform

// defaultGateways returns no gateways outside Linux.
func defaultGateways() map[string][]string { return nil }
