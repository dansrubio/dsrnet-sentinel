// modules/hotspot/access.go
// AccessControlManager, WhitelistManager and BlacklistManager with blacklist-first policy.
// Used by HotspotManager, DeviceManager and the GUI; depends on types.go, events.go and repo.go.
package hotspot

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Decision is the outcome of the access policy for a MAC address.
type Decision struct {
	MAC     string `json:"mac"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

// Access reasons.
const (
	ReasonBlacklisted    = "blacklisted"
	ReasonNotWhitelisted = "not_whitelisted"
	ReasonWhitelisted    = "whitelisted"
	ReasonOpenPolicy     = "normal_auth"
)

// AccessControlManager evaluates the Blacklist > Whitelist > normal auth policy.
type AccessControlManager struct {
	repo   Repository
	logger *EventLogger
}

// NewAccessControlManager creates an access control manager.
func NewAccessControlManager(repo Repository, logger *EventLogger) *AccessControlManager {
	return &AccessControlManager{repo: repo, logger: logger}
}

// Decide evaluates access for one MAC using the active lists and whitelist switch.
func (m *AccessControlManager) Decide(ctx context.Context, whitelistOn bool, mac string) (Decision, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return Decision{Allowed: false, Reason: "invalid_mac"}, err
	}
	dec := Decision{MAC: norm, Allowed: true, Reason: ReasonOpenPolicy}
	black, err := m.repo.ListBlacklist(ctx, false)
	if err != nil {
		return Decision{}, err
	}
	for _, b := range black {
		if b.Active && b.MAC == norm {
			return Decision{MAC: norm, Allowed: false, Reason: ReasonBlacklisted}, nil
		}
	}
	if whitelistOn {
		white, err := m.repo.ListWhitelist(ctx)
		if err != nil {
			return Decision{}, err
		}
		for _, w := range white {
			if w.MAC == norm {
				return Decision{MAC: norm, Allowed: true, Reason: ReasonWhitelisted}, nil
			}
		}
		return Decision{MAC: norm, Allowed: false, Reason: ReasonNotWhitelisted}, nil
	}
	return dec, nil
}

// Policy returns the allow/deny MAC lists for the OS backend. Blacklist wins.
func (m *AccessControlManager) Policy(ctx context.Context, whitelistOn bool) (allow, deny []string, err error) {
	white, err := m.repo.ListWhitelist(ctx)
	if err != nil {
		return nil, nil, err
	}
	black, err := m.repo.ListBlacklist(ctx, false)
	if err != nil {
		return nil, nil, err
	}
	denySet := map[string]bool{}
	for _, b := range black {
		if b.Active {
			denySet[b.MAC] = true
			deny = append(deny, b.MAC)
		}
	}
	if whitelistOn {
		for _, w := range white {
			if !denySet[w.MAC] {
				allow = append(allow, w.MAC)
			}
		}
	}
	sort.Strings(allow)
	sort.Strings(deny)
	return allow, deny, nil
}

// WhitelistManager manages authorized devices.
type WhitelistManager struct {
	repo   Repository
	logger *EventLogger
}

// NewWhitelistManager creates a whitelist manager.
func NewWhitelistManager(repo Repository, logger *EventLogger) *WhitelistManager {
	return &WhitelistManager{repo: repo, logger: logger}
}

// Enabled reports whether the whitelist gate is active.
func (m *WhitelistManager) Enabled(ctx context.Context) (bool, error) {
	cfg, ok, err := m.repo.LoadConfig(ctx)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	return cfg.WhitelistOn, nil
}

// SetEnabled turns the whitelist gate on or off and logs the change.
func (m *WhitelistManager) SetEnabled(ctx context.Context, on bool) error {
	cfg, ok, err := m.repo.LoadConfig(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: configuration not saved", ErrNotFound)
	}
	cfg.WhitelistOn = on
	if err := m.repo.SaveConfig(ctx, cfg); err != nil {
		return err
	}
	state := "desactivada"
	if on {
		state = "activada"
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvWhitelistChanged, Severity: "warning",
			Message: fmt.Sprintf("Whitelist %s", state),
		})
	}
	return nil
}

// List returns whitelist entries sorted by creation time (newest first).
func (m *WhitelistManager) List(ctx context.Context) ([]WhitelistEntry, error) {
	entries, err := m.repo.ListWhitelist(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].CreatedAt.After(entries[j].CreatedAt) })
	return entries, nil
}

// Add registers or updates a whitelist entry.
func (m *WhitelistManager) Add(ctx context.Context, e WhitelistEntry) error {
	mac, err := NormalizeMAC(e.MAC)
	if err != nil {
		return err
	}
	e.MAC = mac
	e.Name = strings.TrimSpace(e.Name)
	e.Label = strings.TrimSpace(e.Label)
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	if err := m.repo.PutWhitelist(ctx, e); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvWhitelistChanged, DeviceMAC: mac, DeviceName: e.Name,
			Message: fmt.Sprintf("Dispositivo añadido a la Whitelist (%s)", mac),
		})
	}
	return nil
}

// Remove deletes a MAC from the whitelist.
func (m *WhitelistManager) Remove(ctx context.Context, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	if err := m.repo.DeleteWhitelist(ctx, norm); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvWhitelistChanged, DeviceMAC: norm,
			Message: fmt.Sprintf("Dispositivo eliminado de la Whitelist (%s)", norm),
		})
	}
	return nil
}

// UpdateLabel changes the label of an existing whitelist entry.
func (m *WhitelistManager) UpdateLabel(ctx context.Context, mac, label string) error {
	entries, err := m.repo.ListWhitelist(ctx)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.MAC == strings.ToLower(strings.TrimSpace(mac)) {
			e.Label = strings.TrimSpace(label)
			return m.Add(ctx, e)
		}
	}
	return fmt.Errorf("%w: whitelist entry %s", ErrNotFound, mac)
}

// Export serialises the whitelist as indented JSON.
func (m *WhitelistManager) Export(ctx context.Context) ([]byte, error) {
	entries, err := m.List(ctx)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []WhitelistEntry{}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("hotspot: export whitelist: %w", err)
	}
	return data, nil
}

// Import merges JSON whitelist entries and reports how many were imported.
func (m *WhitelistManager) Import(ctx context.Context, data []byte) (int, error) {
	var entries []WhitelistEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return 0, fmt.Errorf("%w: invalid whitelist JSON: %v", ErrInvalid, err)
	}
	if len(entries) > 4096 {
		return 0, fmt.Errorf("%w: whitelist import too large", ErrInvalid)
	}
	if len(entries) == 0 {
		return 0, nil
	}
	imported := 0
	for _, e := range entries {
		mac, err := NormalizeMAC(e.MAC)
		if err != nil {
			return imported, fmt.Errorf("entry %q: %w", e.MAC, err)
		}
		e.MAC = mac
		if e.CreatedAt.IsZero() {
			e.CreatedAt = time.Now()
		}
		if err := m.repo.PutWhitelist(ctx, e); err != nil {
			return imported, err
		}
		imported++
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type:    EvWhitelistChanged,
			Message: fmt.Sprintf("Whitelist importada: %d dispositivos", imported),
		})
	}
	return imported, nil
}

// BlacklistManager manages blocked devices and keeps an inactive history.
type BlacklistManager struct {
	repo   Repository
	logger *EventLogger
}

// NewBlacklistManager creates a blacklist manager.
func NewBlacklistManager(repo Repository, logger *EventLogger) *BlacklistManager {
	return &BlacklistManager{repo: repo, logger: logger}
}

// List returns active and historical blocks, newest first.
func (m *BlacklistManager) List(ctx context.Context, includeInactive bool) ([]BlacklistEntry, error) {
	entries, err := m.repo.ListBlacklist(ctx, includeInactive)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].BlockedAt.After(entries[j].BlockedAt) })
	return entries, nil
}

// Block adds or reactivates a permanent block for a MAC.
func (m *BlacklistManager) Block(ctx context.Context, e BlacklistEntry) error {
	mac, err := NormalizeMAC(e.MAC)
	if err != nil {
		return err
	}
	e.MAC = mac
	e.Name = strings.TrimSpace(e.Name)
	e.Label = strings.TrimSpace(e.Label)
	e.Reason = strings.TrimSpace(e.Reason)
	if e.Reason == "" {
		e.Reason = "Bloqueo manual"
	}
	e.Active = true
	e.BlockedAt = time.Now()
	e.UnblockedAt = time.Time{}
	if err := m.repo.PutBlacklist(ctx, e); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvDeviceBlocked, Severity: "warning", DeviceMAC: mac, DeviceName: e.Name,
			Message: fmt.Sprintf("Dispositivo bloqueado: %s", e.Reason),
			Details: fmt.Sprintf("mac=%s motivo=%s", mac, e.Reason),
		})
	}
	return nil
}

// Unblock marks a MAC as unblocked while keeping the historical record.
func (m *BlacklistManager) Unblock(ctx context.Context, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	entries, err := m.repo.ListBlacklist(ctx, true)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.MAC == norm && e.Active {
			e.Active = false
			e.UnblockedAt = time.Now()
			if err := m.repo.PutBlacklist(ctx, e); err != nil {
				return err
			}
			if m.logger != nil {
				_ = m.logger.Log(ctx, Event{
					Type: EvDeviceUnblocked, DeviceMAC: norm, DeviceName: e.Name,
					Message: "Dispositivo desbloqueado",
				})
			}
			return nil
		}
	}
	return fmt.Errorf("%w: active blacklist entry %s", ErrNotFound, norm)
}

// Delete permanently removes a blacklist record.
func (m *BlacklistManager) Delete(ctx context.Context, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	if err := m.repo.DeleteBlacklist(ctx, norm); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvBlacklistChanged, Severity: "warning", DeviceMAC: norm,
			Message: "Registro eliminado de la Blacklist",
		})
	}
	return nil
}

// IsBlocked reports whether a MAC has an active permanent block.
func (m *BlacklistManager) IsBlocked(ctx context.Context, mac string) (bool, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return false, err
	}
	entries, err := m.repo.ListBlacklist(ctx, false)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if e.MAC == norm && e.Active {
			return true, nil
		}
	}
	return false, nil
}

// FilterBlacklist filters entries by free-text query, date window and active state.
func FilterBlacklist(entries []BlacklistEntry, query string, from, to time.Time) []BlacklistEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]BlacklistEntry, 0, len(entries))
	for _, e := range entries {
		if !from.IsZero() && e.BlockedAt.Before(from) {
			continue
		}
		if !to.IsZero() && e.BlockedAt.After(to) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(e.MAC + " " + e.Name + " " + e.Label + " " + e.Reason)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}
