// modules/hotspot/radio.go
// WifiRadioManager: band, channel, width, standard and transmit power selection.
// Used by HotspotManager and the GUI; depends on types.go and capabilities.go.
package hotspot

import "fmt"

// WifiRadioManager answers radio configuration questions from detected capabilities.
type WifiRadioManager struct{}

// NewWifiRadioManager creates a radio manager.
func NewWifiRadioManager() *WifiRadioManager { return &WifiRadioManager{} }

// BandOption describes one selectable frequency mode.
type BandOption struct {
	Band    string  `json:"band"`
	Feature Feature `json:"feature"`
}

// Bands returns the frequency modes available for an adapter.
func (r *WifiRadioManager) Bands(caps Capabilities, adapterName string) []BandOption {
	adapter, ok := caps.AdapterByName(adapterName)
	feature := func(state CapabilityState, detail string) Feature { return Feature{State: state, Detail: detail} }
	if !ok {
		return []BandOption{
			{Band24, feature(StateUnavailable, "adaptador no disponible")},
			{Band5, feature(StateUnavailable, "adaptador no disponible")},
			{BandDual, feature(StateUnavailable, "adaptador no disponible")},
			{BandAuto, feature(StateUnavailable, "adaptador no disponible")},
		}
	}
	has24 := featureOK(adapter.Features[FeatBand24])
	has5 := featureOK(adapter.Features[FeatBand5])
	f24 := adapter.Features[FeatBand24]
	if f24.State == "" {
		f24 = feature(StateUnsupported, "banda 2.4 GHz no detectada")
	}
	f5 := adapter.Features[FeatBand5]
	if f5.State == "" {
		f5 = feature(StateUnsupported, "banda 5 GHz no detectada")
	}
	dual := AdapterFeature(caps, adapter, FeatDualBand)
	if dual.State == "" {
		dual = feature(StateUnsupported, "Dual Band simultáneo no soportado")
	}
	auto := feature(StateUnsupported, "ninguna banda disponible")
	if has24 || has5 {
		auto = feature(StateAvailable, "")
	}
	out := []BandOption{{Band24, f24}, {Band5, f5}, {BandDual, dual}, {BandAuto, auto}}
	return out
}

// Channels returns the channels supported for a band on an adapter.
func (r *WifiRadioManager) Channels(caps Capabilities, adapterName, band string) []ChannelInfo {
	adapter, ok := caps.AdapterByName(adapterName)
	if !ok || (band != Band24 && band != Band5) {
		return nil
	}
	bc, ok := adapter.BandCapability(band)
	if !ok {
		return nil
	}
	return bc.Channels
}

// Widths returns the supported channel widths in MHz for a band.
func (r *WifiRadioManager) Widths(caps Capabilities, adapterName, band string) []int {
	adapter, ok := caps.AdapterByName(adapterName)
	if !ok {
		return nil
	}
	bc, ok := adapter.BandCapability(band)
	if !ok {
		return nil
	}
	return bc.WidthsMHz
}

// Standards returns the supported 802.11 standards for a band.
func (r *WifiRadioManager) Standards(caps Capabilities, adapterName, band string) []string {
	adapter, ok := caps.AdapterByName(adapterName)
	if !ok {
		return nil
	}
	bc, ok := adapter.BandCapability(band)
	if !ok {
		return nil
	}
	return bc.Standards
}

// TxPowerFeature reports whether transmit power can be changed.
func (r *WifiRadioManager) TxPowerFeature(caps Capabilities, adapterName string) Feature {
	adapter, ok := caps.AdapterByName(adapterName)
	if !ok {
		return Feature{State: StateUnavailable, Detail: "adaptador no disponible"}
	}
	if f, exists := adapter.Features[FeatTxPower]; exists {
		return f
	}
	return Feature{State: StateUnsupported, Detail: "potencia de transmisión no configurable"}
}

// ChannelForFrequency converts a center frequency in MHz to a Wi-Fi channel.
func ChannelForFrequency(mhz int) int {
	switch {
	case mhz == 2484:
		return 14
	case mhz >= 2412 && mhz <= 2472:
		return (mhz - 2407) / 5
	case mhz >= 5180 && mhz <= 5885:
		return (mhz - 5000) / 5
	case mhz >= 5955 && mhz <= 7115:
		return (mhz - 5950) / 5
	}
	return 0
}

// BandForFrequency maps a center frequency to the band label used by the UI.
func BandForFrequency(mhz int) string {
	if mhz >= 2400 && mhz < 2500 {
		return Band24
	}
	if mhz >= 4900 && mhz < 5925 {
		return Band5
	}
	if mhz >= 5925 && mhz < 7200 {
		return "6"
	}
	return ""
}

// ChannelLabel formats a channel and frequency for display.
func ChannelLabel(ch ChannelInfo) string {
	label := fmt.Sprintf("%d", ch.Number)
	if ch.FrequencyMHz > 0 {
		label += fmt.Sprintf(" (%d MHz)", ch.FrequencyMHz)
	}
	if ch.Disabled {
		label += " · deshabilitado"
	} else if ch.NoIR {
		label += " · sin radiación (No-IR)"
	}
	return label
}
