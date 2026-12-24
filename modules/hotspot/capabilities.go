// modules/hotspot/capabilities.go
// HardwareCapabilityManager: detects, caches and explains wireless hardware and OS capabilities.
// Used by every hotspot manager and the GUI; depends on types.go, repo.go and the standard library.
package hotspot

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// HardwareCapabilityManager owns capability discovery and adapter selection.
type HardwareCapabilityManager struct {
	os  OS
	now NowFunc
	mu  sync.RWMutex
	cap Capabilities
	has bool
}

// NewHardwareCapabilityManager creates a capability manager over the OS backend.
func NewHardwareCapabilityManager(osBackend OS, now NowFunc) *HardwareCapabilityManager {
	if now == nil {
		now = time.Now
	}
	return &HardwareCapabilityManager{os: osBackend, now: now}
}

// Detect re-runs full hardware and service detection, preserving the selected adapter when possible.
func (m *HardwareCapabilityManager) Detect(ctx context.Context, cfg Config) (Capabilities, error) {
	if m.os == nil {
		return Capabilities{}, fmt.Errorf("%w: no OS backend", ErrNotSupported)
	}
	prev, _ := m.Get()
	probeCfg := cfg
	if probeCfg.Adapter == "" && prev.SelectedAdapter != "" {
		probeCfg.Adapter = prev.SelectedAdapter
	}
	c, err := m.os.DetectCapabilities(ctx, probeCfg)
	if err != nil {
		return Capabilities{}, err
	}
	c = normalizeCapabilities(c, probeCfg.Adapter, m.now())
	m.mu.Lock()
	m.cap, m.has = c, true
	m.mu.Unlock()
	return c, nil
}

// Get returns the cached capabilities.
func (m *HardwareCapabilityManager) Get() (Capabilities, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cap, m.has
}

// SetSelectedAdapter switches the preferred adapter inside cached capabilities.
func (m *HardwareCapabilityManager) SetSelectedAdapter(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.has {
		return fmt.Errorf("%w: capabilities not detected", ErrUnavailable)
	}
	if _, ok := m.cap.AdapterByName(name); !ok {
		return fmt.Errorf("%w: adapter %q", ErrNotFound, name)
	}
	m.cap.SelectedAdapter = name
	return nil
}

// Validate validates a config against the cached capabilities.
func (m *HardwareCapabilityManager) Validate(ctx context.Context, cfg Config, apply bool) ValidationResult {
	c, ok := m.Get()
	if !ok {
		var err error
		c, err = m.Detect(ctx, cfg)
		if err != nil {
			return ValidationResult{Errors: []string{fmt.Sprintf("No se pudieron detectar capacidades: %v", err)}}
		}
	}
	return ValidateConfig(cfg, c, apply)
}

// AdapterFeature merges adapter-specific and system-wide feature state.
func AdapterFeature(c Capabilities, a Adapter, key string) Feature {
	if a.Features != nil {
		if f, ok := a.Features[key]; ok {
			return f
		}
	}
	return c.Feature(key)
}

// normalizeCapabilities fills defaults, adds recommendations and computes compatibility.
func normalizeCapabilities(c Capabilities, wanted string, now time.Time) Capabilities {
	if c.Features == nil {
		c.Features = map[string]Feature{}
	}
	if c.Tools == nil {
		c.Tools = map[string]ToolInfo{}
	}
	if c.Services == nil {
		c.Services = map[string]string{}
	}
	if c.DetectedAt.IsZero() {
		c.DetectedAt = now
	}
	if c.SelectedAdapter == "" || !hasAdapter(c.Adapters, c.SelectedAdapter) {
		if hasAdapter(c.Adapters, wanted) {
			c.SelectedAdapter = wanted
		} else if len(c.Adapters) > 0 {
			c.SelectedAdapter = c.Adapters[0].Name
		}
	}
	c.Features[FeatPrivileges] = privilegeFeature(c)
	c.Features[FeatMultiAdapter] = multiAdapterFeature(c.Adapters)
	for key, f := range map[string]Feature{
		FeatHostapd:  featureFromTool(c.Tools["hostapd"], "hostapd no está instalado"),
		FeatDNSMasq:  featureFromTool(c.Tools["dnsmasq"], "dnsmasq no está instalado"),
		FeatTC:       featureFromTool(c.Tools["tc"], "tc (iproute2) no está instalado"),
		FeatNftables: featureFromTool(c.Tools["nft"], "nftables no está instalado"),
		FeatIW:       featureFromTool(c.Tools["iw"], "iw no está instalado"),
	} {
		if key == FeatHostapd || key == FeatDNSMasq || key == FeatTC || key == FeatNftables || key == FeatIW {
			c.Features[key] = f
		}
	}
	if c.Features[FeatHostapd].Available() && !c.Features[FeatPrivileges].Available() {
		c.Features[FeatHostapd] = Feature{State: StateNeedsPermissions, Detail: "hostapd requiere privilegios de administrador"}
	}
	if c.Features[FeatDNSMasq].Available() && !c.Features[FeatPrivileges].Available() {
		c.Features[FeatDNSMasq] = Feature{State: StateNeedsPermissions, Detail: "dnsmasq requiere privilegios de administrador"}
	}
	if c.Features[FeatTC].Available() && !c.Features[FeatPrivileges].Available() {
		c.Features[FeatTC] = Feature{State: StateNeedsPermissions, Detail: "tc requiere privilegios de administrador"}
	}
	c.Features[FeatDHCP] = c.Features[FeatDNSMasq]
	c.Features[FeatBandwidthLimit] = c.Features[FeatTC]
	if c.Features[FeatNftables].Available() && !c.Features[FeatPrivileges].Available() {
		c.Features[FeatNftables] = Feature{State: StateNeedsPermissions, Detail: "nft requiere privilegios de administrador"}
	}
	if c.Backend == BackendNetworkManager {
		normalizeNetworkManagerAdapters(&c)
	} else {
		// Propagate tool/permission state into adapter features used by the radio and security UI.
		for i := range c.Adapters {
			a := &c.Adapters[i]
			if a.Features == nil {
				a.Features = map[string]Feature{}
			}
			propagate(a, FeatAP, c.Features[FeatHostapd])
			propagate(a, FeatWPA2, c.Features[FeatHostapd])
			propagate(a, FeatWPA3, c.Features[FeatHostapd])
			propagate(a, FeatMixed, c.Features[FeatHostapd])
			propagate(a, FeatDHCP, c.Features[FeatDNSMasq])
			propagate(a, FeatBandwidthLimit, c.Features[FeatTC])
			propagate(a, FeatAccessControl, c.Features[FeatHostapd])
		}
	}
	c.Compatibility = compatibilityOf(c)
	c.Suggestions = suggestionsFor(c)
	return c
}

// normalizeNetworkManagerAdapters exposes only the real shared-AP capabilities of NetworkManager.
func normalizeNetworkManagerAdapters(c *Capabilities) {
	nm := c.Features[FeatNetworkManager]
	c.Features[FeatDHCP] = Feature{State: StateAvailable, Detail: "DHCP gestionado por NetworkManager (modo compartido)"}
	c.Features[FeatBandwidthLimit] = Feature{State: StateNeedsConfig,
		Detail: "límites de velocidad requieren backend hostapd con tc y permisos administrativos"}
	if !nm.Available() {
		c.Features[FeatDHCP] = Feature{State: StateNeedsConfig, Detail: "NetworkManager no está disponible para el modo compartido"}
	}
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if a.Features == nil {
			a.Features = map[string]Feature{}
		}
		if nm.Available() && a.SupportsAP {
			a.Features[FeatAP] = Feature{State: StateAvailable, Detail: "NetworkManager (modo AP compartido)"}
			a.Features[FeatWPA2] = Feature{State: StateAvailable, Detail: "NetworkManager WPA2-PSK"}
			a.Features[FeatWPA3] = nmAdvancedFeature(a.Features[FeatWPA3],
				"WPA3 requiere hostapd con permisos administrativos")
			a.Features[FeatMixed] = nmAdvancedFeature(a.Features[FeatMixed],
				"WPA2/WPA3 mixto requiere hostapd con permisos administrativos")
			a.Features[FeatOpen] = nmAdvancedFeature(a.Features[FeatOpen],
				"la red abierta requiere hostapd con permisos administrativos")
			a.Features[FeatDHCP] = c.Features[FeatDHCP]
			a.Features[FeatBandwidthLimit] = c.Features[FeatBandwidthLimit]
			a.Features[FeatAccessControl] = nmPolicyFeature(c.Features[FeatNftables])
			if c.Features[FeatNftables].Available() {
				a.Features[FeatClientIsolation] = Feature{State: StateAvailable, Detail: "nftables"}
			} else {
				a.Features[FeatClientIsolation] = Feature{State: c.Features[FeatNftables].State,
					Detail: "el aislamiento de clientes con NetworkManager requiere nftables y permisos: " +
						c.Features[FeatNftables].Detail}
			}
			a.Features[FeatTxPower] = Feature{State: StateNeedsConfig,
				Detail: "el control de potencia requiere hostapd/permisos administrativos"}
			for bi := range a.Bands {
				if len(a.Bands[bi].WidthsMHz) > 0 {
					a.Bands[bi].WidthsMHz = []int{20}
				}
			}
		}
	}
}

func nmAdvancedFeature(local Feature, detail string) Feature {
	if local.State == StateUnsupported {
		return local
	}
	return Feature{State: StateNeedsConfig, Detail: detail}
}

func nmPolicyFeature(nft Feature) Feature {
	if nft.Available() {
		return Feature{State: StateAvailable, Detail: "nftables"}
	}
	return Feature{State: nft.State, Detail: "control de acceso con NetworkManager requiere nftables y permisos: " + nft.Detail}
}

func propagate(a *Adapter, key string, svc Feature) {
	local, ok := a.Features[key]
	if !ok {
		a.Features[key] = svc
		return
	}
	if local.State == StateUnsupported || local.State == StateUnavailable {
		return
	}
	if svc.State == StateAvailable {
		return
	}
	detail := local.Detail
	if svc.Detail != "" {
		if detail != "" {
			detail += "; " + svc.Detail
		} else {
			detail = svc.Detail
		}
	}
	local.State = svc.State
	local.Detail = detail
	a.Features[key] = local
}

func hasAdapter(adapters []Adapter, name string) bool {
	if name == "" {
		return false
	}
	for _, a := range adapters {
		if a.Name == name {
			return true
		}
	}
	return false
}

func featureFromTool(t ToolInfo, missing string) Feature {
	if t.Found {
		return Feature{State: StateAvailable, Detail: t.Path}
	}
	return Feature{State: StateNeedsConfig, Detail: missing}
}

func privilegeFeature(c Capabilities) Feature {
	if c.IsRoot || c.PasswordlessSudo || c.CanPrivilege {
		return Feature{State: StateAvailable}
	}
	return Feature{State: StateNeedsPermissions, Detail: "se requiere root o sudo sin contraseña"}
}

func multiAdapterFeature(adapters []Adapter) Feature {
	if len(adapters) > 1 {
		return Feature{State: StateAvailable, Detail: fmt.Sprintf("%d adaptadores detectados", len(adapters))}
	}
	if len(adapters) == 1 {
		return Feature{State: StateUnavailable, Detail: "solo hay un adaptador WiFi"}
	}
	return Feature{State: StateUnsupported, Detail: "no hay adaptadores WiFi"}
}

func compatibilityOf(c Capabilities) string {
	if len(c.Adapters) == 0 {
		return "unsupported"
	}
	apOK := false
	partial := false
	svc := c.Features[FeatHostapd]
	if c.Backend == BackendNetworkManager {
		svc = c.Features[FeatNetworkManager]
	}
	for _, a := range c.Adapters {
		if !a.SupportsAP {
			continue
		}
		apOK = true
		if svc.State == StateNeedsConfig || svc.State == StateNeedsPermissions {
			partial = true
		}
		if f := AdapterFeature(c, a, FeatAP); f.State == StateNeedsConfig || f.State == StateNeedsPermissions {
			partial = true
		}
	}
	if !apOK {
		return "unsupported"
	}
	if partial {
		return "partial"
	}
	return "available"
}

func suggestionsFor(c Capabilities) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(c.Adapters) == 0 {
		add("No se detecta ningún adaptador WiFi. Conecta un adaptador inalámbrico o instala su controlador.")
	}
	for _, a := range c.Adapters {
		if !a.SupportsAP {
			add(fmt.Sprintf("El adaptador %s no anuncia modo AP; usa otro adaptador o un controlador compatible.", a.Name))
		}
		if a.State == "down" || a.State == "disabled" {
			add(fmt.Sprintf("Activa la interfaz %s (por ejemplo: ip link set %s up o rfkill unblock wifi).", a.Name, a.Name))
		}
	}
	nmBackend := c.Backend == BackendNetworkManager
	if nmBackend {
		add("HostPOS usa NetworkManager en modo compartido sin sudo. No necesitas hostapd para WPA2, DHCP ni el AP básico.")
	}
	if !c.Tools["hostapd"].Found {
		if nmBackend {
			add("Opcional: instala hostapd y configura permisos si quieres WPA3, red abierta, límites tc o aislamiento de clientes.")
		} else {
			add("Instala hostapd para poder iniciar el punto de acceso (por ejemplo: sudo pacman -S hostapd o sudo apt install hostapd).")
		}
	}
	if !c.Tools["dnsmasq"].Found && !nmBackend {
		add("Instala dnsmasq para servir DHCP y DNS a los clientes del hotspot.")
	}
	if !c.Tools["tc"].Found && !nmBackend {
		add("Instala iproute2 (tc) para aplicar límites de velocidad.")
	}
	if !c.Tools["nft"].Found && !nmBackend {
		add("Instala nftables (nft) para el control de acceso a Internet y las políticas de clientes.")
	}
	if c.Features[FeatPrivileges].State == StateNeedsPermissions {
		if nmBackend {
			add("Opcional: ejecuta como root o configura sudo/polkit solo para funciones avanzadas (hostapd, tc, nft).")
		} else {
			add("Ejecuta HostPOS con privilegios administrativos o configura sudo/polkit para hostapd, tc, nft, dnsmasq e iw.")
		}
	}
	if c.Features[FeatPrivileges].State == StateAvailable && !c.Tools["hostapd"].Found {
		add("Con permisos disponibles, instala hostapd y vuelve a pulsar «Volver a detectar».")
	}
	return out
}

// Recommendations returns the action hints for the diagnostics page.
func (m *HardwareCapabilityManager) Recommendations() []Recommendation {
	c, ok := m.Get()
	if !ok {
		return nil
	}
	out := make([]Recommendation, 0, len(c.Suggestions))
	for i, s := range c.Suggestions {
		out = append(out, Recommendation{Severity: "warning", Code: fmt.Sprintf("hint_%d", i), Text: s})
	}
	return out
}
