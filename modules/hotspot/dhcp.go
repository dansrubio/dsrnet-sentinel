// modules/hotspot/dhcp.go
// DHCPManager: network/DHCP configuration, reservations and dnsmasq application.
// Used by HotspotService and the GUI; depends on types.go, validation.go, repo.go and events.
package hotspot

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// DHCPManager manages IPv4/DHCP settings and MAC-IP reservations.
type DHCPManager struct {
	repo   Repository
	os     OS
	caps   *HardwareCapabilityManager
	logger *EventLogger
}

// NewDHCPManager creates a DHCP manager.
func NewDHCPManager(repo Repository, osBackend OS, caps *HardwareCapabilityManager, logger *EventLogger) *DHCPManager {
	return &DHCPManager{repo: repo, os: osBackend, caps: caps, logger: logger}
}

// Feature reports whether dnsmasq can be configured on this system.
func (m *DHCPManager) Feature() Feature {
	if m.caps == nil {
		return Feature{State: StateUnavailable, Detail: "capacidades no detectadas"}
	}
	c, ok := m.caps.Get()
	if !ok {
		return Feature{State: StateUnavailable, Detail: "capacidades no detectadas"}
	}
	return c.Feature(FeatDHCP)
}

// Save validates and persists DHCP settings into cfg.
func (m *DHCPManager) Save(ctx context.Context, cfg *Config, dhcp DHCPConfig) (ValidationResult, error) {
	res := ValidateDHCP(dhcp)
	if !res.OK() {
		return res, fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
	}
	cfg.DHCP = dhcp
	if err := m.repo.SaveConfig(ctx, *cfg); err != nil {
		return res, err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvDHCPChanged, Message: "Configuración DHCP actualizada"})
	}
	return res, nil
}

// Apply writes the dnsmasq configuration for the hotspot via the OS backend.
func (m *DHCPManager) Apply(ctx context.Context, cfg Config) error {
	feat := m.Feature()
	if err := ErrorForFeature(feat); err != nil {
		return err
	}
	if m.os == nil {
		return fmt.Errorf("%w: no OS backend", ErrNotSupported)
	}
	res := ValidateDHCP(cfg.DHCP)
	if !res.OK() {
		return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
	}
	reservations, err := m.repo.ListReservations(ctx)
	if err != nil {
		return err
	}
	for _, r := range reservations {
		vr := ValidateReservation(r, cfg.DHCP, excludeMAC(reservations, r.MAC))
		if !vr.OK() {
			return fmt.Errorf("%w: reserva %s: %s", ErrInvalid, r.MAC, strings.Join(vr.Errors, "; "))
		}
	}
	if err := m.os.ApplyDHCP(ctx, cfg, reservations); err != nil {
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{Type: EvSystemError, Severity: "error", Message: "No se pudo aplicar la configuración DHCP", Details: err.Error()})
		}
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvDHCPChanged, Message: "Configuración DHCP aplicada a dnsmasq"})
	}
	return nil
}

func excludeMAC(all []Reservation, mac string) []Reservation {
	out := make([]Reservation, 0, len(all))
	for _, r := range all {
		if !strings.EqualFold(r.MAC, mac) {
			out = append(out, r)
		}
	}
	return out
}

// Reservations returns all DHCP reservations ordered by IP.
func (m *DHCPManager) Reservations(ctx context.Context) ([]Reservation, error) {
	list, err := m.repo.ListReservations(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].IP != list[j].IP {
			return list[i].IP < list[j].IP
		}
		return list[i].MAC < list[j].MAC
	})
	return list, nil
}

// SaveReservation validates and stores a reservation against cfg.DHCP.
func (m *DHCPManager) SaveReservation(ctx context.Context, cfg Config, res Reservation) (ValidationResult, error) {
	mac, err := NormalizeMAC(res.MAC)
	if err != nil {
		return ValidationResult{Errors: []string{err.Error()}}, err
	}
	res.MAC = mac
	res.IP = strings.TrimSpace(res.IP)
	res.Name = strings.TrimSpace(res.Name)
	if err := CheckName("nombre", res.Name); err != nil {
		return ValidationResult{Errors: []string{err.Error()}}, err
	}
	existing, err := m.repo.ListReservations(ctx)
	if err != nil {
		return ValidationResult{}, err
	}
	others := excludeMAC(existing, mac)
	vr := ValidateReservation(res, cfg.DHCP, others)
	if !vr.OK() {
		return vr, fmt.Errorf("%w: %s", ErrInvalid, strings.Join(vr.Errors, "; "))
	}
	if err := m.repo.PutReservation(ctx, res); err != nil {
		return vr, err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvDHCPChanged, Message: fmt.Sprintf("Reserva DHCP guardada: %s → %s", res.IP, mac)})
	}
	return vr, nil
}

// DeleteReservation removes a reservation by MAC.
func (m *DHCPManager) DeleteReservation(ctx context.Context, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	if err := m.repo.DeleteReservation(ctx, norm); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvDHCPChanged, Message: "Reserva DHCP eliminada: " + norm})
	}
	return nil
}
