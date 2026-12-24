// modules/platform/hotspot_other.go
// Hotspot OS backend for non-Linux systems, reporting the capability as unsupported.
// Used by the hotspot services on Windows and other systems; depends on modules/hotspot.

//go:build !linux

package platform

import (
	"context"
	"runtime"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

type unsupportedHotspotOS struct{}

// NewHotspotOS returns the non-Linux hotspot backend, which reports what is missing.
func NewHotspotOS() hotspot.OS { return unsupportedHotspotOS{} }

func unsupportedErr(feature string) error {
	return &hotspot.StateError{
		State:  hotspot.StateUnsupported,
		Detail: feature + " is not implemented on " + runtime.GOOS,
	}
}

func (unsupportedHotspotOS) DetectCapabilities(context.Context, hotspot.Config) (hotspot.Capabilities, error) {
	return hotspot.Capabilities{OS: runtime.GOOS}, nil
}

func (unsupportedHotspotOS) Status(context.Context, hotspot.Config) (hotspot.RuntimeStatus, error) {
	return hotspot.RuntimeStatus{}, nil
}

func (unsupportedHotspotOS) Start(context.Context, hotspot.Config) error {
	return unsupportedErr("starting the hotspot")
}

func (unsupportedHotspotOS) Stop(context.Context, hotspot.Config) error {
	return unsupportedErr("stopping the hotspot")
}

func (unsupportedHotspotOS) Kick(context.Context, string, string) error {
	return unsupportedErr("disconnecting clients")
}

func (unsupportedHotspotOS) DisconnectAll(context.Context, string) error {
	return unsupportedErr("disconnecting clients")
}

func (unsupportedHotspotOS) Stations(context.Context, string, hotspot.Config) ([]hotspot.Station, error) {
	return nil, nil
}

func (unsupportedHotspotOS) DeviceHints(context.Context, string, hotspot.Config) ([]hotspot.Station, error) {
	return nil, nil
}

func (unsupportedHotspotOS) ApplyBandwidth(context.Context, string, hotspot.BandwidthConfig) error {
	return unsupportedErr("bandwidth limiting")
}

func (unsupportedHotspotOS) ClearBandwidth(context.Context, string) error {
	return unsupportedErr("bandwidth limiting")
}

func (unsupportedHotspotOS) ApplyDHCP(context.Context, hotspot.Config, []hotspot.Reservation) error {
	return unsupportedErr("DHCP")
}

func (unsupportedHotspotOS) ApplyAccessPolicy(context.Context, hotspot.Config, []string, []string, bool) error {
	return unsupportedErr("access policies")
}

func (unsupportedHotspotOS) ApplyInternetAccess(context.Context, string, bool, bool) error {
	return unsupportedErr("internet access control")
}

func (unsupportedHotspotOS) Vendor(context.Context, string) string { return "" }
