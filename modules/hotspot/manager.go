// modules/hotspot/manager.go
// HotspotManager: lifecycle, pre-apply validation, rollback, access policy and device actions.
// Used by HotspotService and tests; depends on all hotspot managers and repo.go.
package hotspot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// HotspotManager controls the access point lifecycle and privileged device actions.
type HotspotManager struct {
	repo   Repository
	os     OS
	caps   *HardwareCapabilityManager
	logger *EventLogger
	sec    *SecurityManager
	now    NowFunc

	mu          sync.Mutex
	lastKnown   bool
	hasKnown    bool
	startedAt   time.Time
	lastError   string
	quotaActive bool
}

// NewHotspotManager creates a hotspot manager.
func NewHotspotManager(repo Repository, osBackend OS, caps *HardwareCapabilityManager,
	logger *EventLogger, sec *SecurityManager, now NowFunc) *HotspotManager {
	if now == nil {
		now = time.Now
	}
	return &HotspotManager{repo: repo, os: osBackend, caps: caps, logger: logger, sec: sec, now: now}
}

// DefaultConfig returns the initial configuration for detected adapters.
func (m *HotspotManager) DefaultConfig(ctx context.Context) Config {
	var adapters []Adapter
	if m.caps != nil {
		if c, ok := m.caps.Get(); ok {
			adapters = c.Adapters
		} else if c, err := m.caps.Detect(ctx, Config{}); err == nil {
			adapters = c.Adapters
		}
	}
	return DefaultConfig(adapters)
}

// LoadConfig returns the saved configuration or a default one when none exists.
func (m *HotspotManager) LoadConfig(ctx context.Context) (Config, bool, error) {
	cfg, ok, err := m.repo.LoadConfig(ctx)
	if err != nil {
		return Config{}, false, err
	}
	if !ok {
		cfg = m.DefaultConfig(ctx)
	}
	cleanupConfig(&cfg)
	return cfg, ok, nil
}

func cleanupConfig(cfg *Config) {
	if cfg.Bandwidth.Limits == nil {
		cfg.Bandwidth.Limits = map[string]DeviceLimit{}
	}
	if cfg.Security == "" {
		cfg.Security = SecWPA2
	}
	if cfg.Band == "" {
		cfg.Band = BandAuto
	}
	if cfg.Standard == "" {
		cfg.Standard = StandardAuto
	}
	if cfg.TxPower == "" {
		cfg.TxPower = TxAuto
	}
	if cfg.Width24 == 0 {
		cfg.Width24 = 20
	}
	if cfg.Width5 == 0 {
		cfg.Width5 = 80
	}
	if cfg.MaxClients == 0 {
		cfg.MaxClients = 32
	}
	if cfg.DHCP.LeaseMinutes == 0 {
		cfg.DHCP = DefaultConfig(nil).DHCP
	}
	if !cfg.WPSOff {
		// WPS is always disabled by this implementation.
		cfg.WPSOff = true
	}
}

// Save persists a configuration after hardware-compatibility validation (no OS apply).
func (m *HotspotManager) Save(ctx context.Context, cfg Config) (ValidationResult, error) {
	cleanupConfig(&cfg)
	caps, ok := m.caps.Get()
	if !ok {
		var err error
		caps, err = m.caps.Detect(ctx, cfg)
		if err != nil {
			return ValidationResult{Errors: []string{err.Error()}}, err
		}
	}
	res := ValidateConfig(cfg, caps, false)
	if !res.OK() {
		return res, fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
	}
	old, hadOld, err := m.repo.LoadConfig(ctx)
	if err != nil {
		return res, err
	}
	if hadOld {
		// Whitelist state changes only through the dedicated operation.
		cfg.WhitelistOn = old.WhitelistOn
	}
	if err := m.repo.SaveConfig(ctx, cfg); err != nil {
		return res, err
	}
	m.logConfigChanges(ctx, old, hadOld, cfg)
	return res, nil
}

func (m *HotspotManager) logConfigChanges(ctx context.Context, old Config, hadOld bool, cfg Config) {
	if m.logger == nil {
		return
	}
	if hadOld && old.Passphrase != cfg.Passphrase {
		_ = m.logger.Log(ctx, Event{Type: EvPasswordChanged, Message: "Contraseña WiFi actualizada"})
	}
	if !hadOld || old.Security != cfg.Security {
		_ = m.logger.Log(ctx, Event{
			Type: EvSecurityChanged, Message: "Modalidad de seguridad actualizada",
			Details: fmt.Sprintf("seguridad=%s", cfg.Security),
		})
	}
	_ = m.logger.Log(ctx, Event{
		Type: EvConfigChanged, Message: "Configuración WiFi guardada",
		Details: fmt.Sprintf("ssid=%s banda=%s canal24=%d canal5=%d ancho24=%d ancho5=%d",
			cfg.SSID, cfg.Band, cfg.Channel24, cfg.Channel5, cfg.Width24, cfg.Width5),
	})
}

// RollbackError describes a failed apply and whether the previous state was restored.
type RollbackError struct {
	Err      error
	Restored bool
	Detail   string
}

// Error implements error.
func (e *RollbackError) Error() string {
	if e.Restored {
		return fmt.Sprintf("%v; se restauró la configuración anterior", e.Err)
	}
	return fmt.Sprintf("%v; no se pudo restaurar por completo la configuración anterior: %s", e.Err, e.Detail)
}

// Unwrap returns the underlying failure.
func (e *RollbackError) Unwrap() error { return e.Err }

// Apply validates with service/privilege checks, saves, starts or restarts the hotspot,
// verifies success and restores the previous configuration if anything fails.
func (m *HotspotManager) Apply(ctx context.Context, cfg Config) (ValidationResult, error) {
	cleanupConfig(&cfg)
	old, hadOld, err := m.repo.LoadConfig(ctx)
	if err != nil {
		return ValidationResult{}, err
	}
	if !hadOld {
		old = m.DefaultConfig(ctx)
	}
	cfg.WhitelistOn = old.WhitelistOn
	res := m.ValidateForApply(ctx, cfg)
	if !res.OK() {
		return res, fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
	}
	prevStatus, statErr := m.os.Status(ctx, old)
	wasRunning := statErr == nil && prevStatus.Running
	if err := m.repo.SaveConfig(ctx, cfg); err != nil {
		return res, err
	}
	if err := m.restartForConfig(ctx, cfg, old, wasRunning); err != nil {
		rbErr := m.rollback(ctx, cfg, old, wasRunning)
		restored := rbErr == nil
		if m.logger != nil {
			if !restored {
				_ = m.logger.Log(ctx, Event{
					Type: EvConfigRollback, Severity: "error",
					Message: "Fallo al restaurar la configuración anterior", Details: rbErr.Error(),
				})
			}
			_ = m.logger.Log(ctx, Event{
				Type: EvSystemError, Severity: "error",
				Message: "No se pudo aplicar la configuración del hotspot", Details: err.Error(),
			})
		}
		return res, &RollbackError{Err: err, Restored: restored, Detail: errorString(rbErr)}
	}
	m.mu.Lock()
	m.lastKnown, m.hasKnown, m.lastError = true, true, ""
	m.startedAt = m.now()
	m.mu.Unlock()
	if m.logger != nil {
		if wasRunning {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotRestarted, Message: "Hotspot reiniciado con la nueva configuración"})
		} else {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotStarted, Message: "Hotspot iniciado y configuración aplicada"})
		}
	}
	return res, nil
}

// ValidateForApply checks hardware, service availability, privileges and policy prerequisites.
func (m *HotspotManager) ValidateForApply(ctx context.Context, cfg Config) ValidationResult {
	caps, ok := m.caps.Get()
	if !ok {
		var err error
		caps, err = m.caps.Detect(ctx, cfg)
		if err != nil {
			return ValidationResult{Errors: []string{err.Error()}}
		}
	}
	res := ValidateConfig(cfg, caps, true)
	if !res.OK() {
		return res
	}
	addErr := func(f Feature, what string) {
		if err := ErrorForFeature(f); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", what, f.Detail))
		}
	}
	addErr(caps.Feature(FeatDHCP), "Servicio DHCP")
	if cfg.Bandwidth.Enabled {
		addErr(caps.Feature(FeatBandwidthLimit), "Limitación de ancho de banda")
	}
	needsPolicy, _ := m.needsPolicy(ctx, cfg)
	if needsPolicy {
		addErr(caps.Feature(FeatNftables), "Control de acceso (nftables)")
	}
	if caps.Backend == BackendNetworkManager {
		reservations, err := m.repo.ListReservations(ctx)
		if err != nil {
			res.Errors = append(res.Errors, "No se pudieron leer las reservas DHCP: "+err.Error())
		} else if len(reservations) > 0 {
			res.Errors = append(res.Errors,
				"NetworkManager compartido no admite reservas DHCP; elimínalas o usa hostapd con dnsmasq.")
		}
	}
	return res
}

func (m *HotspotManager) needsPolicy(ctx context.Context, cfg Config) (bool, error) {
	if cfg.WhitelistOn || cfg.ClientIsolation || !cfg.AllowInternet || cfg.LocalOnly {
		return true, nil
	}
	black, err := m.repo.ListBlacklist(ctx, false)
	if err != nil {
		return false, err
	}
	return len(black) > 0, nil
}

func (m *HotspotManager) restartForConfig(ctx context.Context, cfg, old Config, wasRunning bool) error {
	if wasRunning {
		_ = m.os.Stop(ctx, old)
	}
	return m.start(ctx, cfg, false)
}

func (m *HotspotManager) rollback(ctx context.Context, failed, old Config, wasRunning bool) error {
	_ = m.os.Stop(ctx, failed)
	var firstErr error
	if err := m.repo.SaveConfig(ctx, old); err != nil {
		firstErr = err
	}
	if wasRunning {
		if err := m.start(ctx, old, false); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr == nil {
		m.mu.Lock()
		m.lastKnown, m.hasKnown = wasRunning, true
		m.mu.Unlock()
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{
				Type: EvConfigRollback, Severity: "warning",
				Message: "Configuración anterior restaurada tras un fallo",
			})
		}
	}
	return firstErr
}

// Start validates and starts the hotspot, then installs policy and bandwidth rules.
func (m *HotspotManager) Start(ctx context.Context, cfg Config) error {
	return m.start(ctx, cfg, true)
}

// start performs the real start sequence; notifyStarted controls the success event
// so callers that emit their own Restarted/Applied event avoid duplicates.
func (m *HotspotManager) start(ctx context.Context, cfg Config, notifyStarted bool) error {
	res := m.ValidateForApply(ctx, cfg)
	if !res.OK() {
		err := fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
		m.noteError(err.Error())
		return err
	}
	if err := m.os.Start(ctx, cfg); err != nil {
		m.noteError(err.Error())
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotError, Severity: "error", Message: "No se pudo iniciar el hotspot", Details: err.Error()})
		}
		return err
	}
	cleanup := func(cause error) error {
		_ = m.os.Stop(ctx, cfg)
		m.noteError(cause.Error())
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotError, Severity: "error", Message: "El hotspot se detuvo tras un fallo de configuración", Details: cause.Error()})
		}
		return cause
	}
	if err := m.applyPolicy(ctx, cfg); err != nil {
		return cleanup(fmt.Errorf("no se pudo aplicar la política de acceso: %w", err))
	}
	if err := m.os.ApplyInternetAccess(ctx, cfg.Adapter, cfg.AllowInternet, cfg.LocalOnly); err != nil {
		return cleanup(fmt.Errorf("no se pudo aplicar el acceso a Internet: %w", err))
	}
	if caps, ok := m.caps.Get(); ok {
		if f := caps.Feature(FeatDHCP); f.Available() {
			reservations, rerr := m.repo.ListReservations(ctx)
			if rerr != nil {
				return cleanup(fmt.Errorf("no se pudieron leer las reservas DHCP: %w", rerr))
			}
			if derr := m.os.ApplyDHCP(ctx, cfg, reservations); derr != nil {
				return cleanup(fmt.Errorf("no se pudo iniciar el servidor DHCP: %w", derr))
			}
		} else if m.logger != nil {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotStarted, Severity: "warning",
				Message: "Hotspot iniciado sin servidor DHCP (dnsmasq no disponible)", Details: f.Detail})
		}
	}
	if cfg.Bandwidth.Enabled {
		if err := m.applyBandwidth(ctx, cfg); err != nil {
			return cleanup(fmt.Errorf("no se pudieron aplicar los límites de velocidad: %w", err))
		}
	}
	st, err := m.os.Status(ctx, cfg)
	if err != nil {
		return cleanup(err)
	}
	if !st.Running {
		detail := st.LastError
		if detail == "" {
			detail = "el servicio no quedó activo tras el arranque"
		}
		return cleanup(errors.New(detail))
	}
	m.mu.Lock()
	m.lastKnown, m.hasKnown, m.lastError = true, true, ""
	m.startedAt = m.now()
	m.mu.Unlock()
	if notifyStarted && m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvHotspotStarted, Message: "Hotspot activado", Details: fmt.Sprintf("adaptador=%s ssid=%s", cfg.Adapter, cfg.SSID)})
	}
	return nil
}

func (m *HotspotManager) applyBandwidth(ctx context.Context, cfg Config) error {
	feat := Feature{State: StateUnsupported, Detail: "tc no detectado"}
	if c, ok := m.caps.Get(); ok {
		feat = c.Feature(FeatBandwidthLimit)
	}
	if err := ErrorForFeature(feat); err != nil {
		return err
	}
	return m.os.ApplyBandwidth(ctx, cfg.Adapter, cfg.Bandwidth)
}

func (m *HotspotManager) applyPolicy(ctx context.Context, cfg Config) error {
	needs, err := m.needsPolicy(ctx, cfg)
	if err != nil {
		return err
	}
	if !needs {
		return nil
	}
	feat := Feature{State: StateUnsupported, Detail: "nftables no detectado"}
	if c, ok := m.caps.Get(); ok {
		feat = c.Feature(FeatNftables)
	}
	if err := ErrorForFeature(feat); err != nil {
		return err
	}
	white, err := m.repo.ListWhitelist(ctx)
	if err != nil {
		return err
	}
	black, err := m.repo.ListBlacklist(ctx, false)
	if err != nil {
		return err
	}
	denySet := map[string]bool{}
	deny := make([]string, 0, len(black))
	for _, b := range black {
		if b.Active && !denySet[b.MAC] {
			denySet[b.MAC] = true
			deny = append(deny, b.MAC)
		}
	}
	allow := make([]string, 0, len(white))
	if cfg.WhitelistOn {
		seen := map[string]bool{}
		for _, w := range white {
			if !denySet[w.MAC] && !seen[w.MAC] {
				seen[w.MAC] = true
				allow = append(allow, w.MAC)
			}
		}
	}
	return m.os.ApplyAccessPolicy(ctx, cfg, allow, deny, cfg.WhitelistOn)
}

// Stop tears down the hotspot and logs the transition.
func (m *HotspotManager) Stop(ctx context.Context, cfg Config) error {
	if err := m.os.Stop(ctx, cfg); err != nil {
		m.noteError(err.Error())
		if m.logger != nil {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotError, Severity: "error", Message: "No se pudo detener el hotspot", Details: err.Error()})
		}
		return err
	}
	m.mu.Lock()
	m.lastKnown, m.hasKnown = false, true
	m.startedAt = time.Time{}
	m.mu.Unlock()
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvHotspotStopped, Message: "Hotspot desactivado"})
	}
	return nil
}

// Restart restarts the hotspot with the current configuration.
func (m *HotspotManager) Restart(ctx context.Context, cfg Config) error {
	res := m.ValidateForApply(ctx, cfg)
	if !res.OK() {
		return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(res.Errors, "; "))
	}
	if err := m.os.Stop(ctx, cfg); err != nil {
		if !errors.Is(err, ErrNotSupported) {
			// Continue with a start attempt; the backend may report not-running.
			_ = err
		}
	}
	if err := m.start(ctx, cfg, false); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvHotspotRestarted, Message: "Hotspot reiniciado"})
	}
	return nil
}

// Observe reads the real OS status, updates uptime and logs external state transitions.
func (m *HotspotManager) Observe(ctx context.Context, cfg Config) (RuntimeStatus, error) {
	st, err := m.os.Status(ctx, cfg)
	if err != nil {
		return st, err
	}
	m.mu.Lock()
	prev, had := m.lastKnown, m.hasKnown
	m.lastKnown, m.hasKnown = st.Running, true
	startedAt := m.startedAt
	if st.Running && (startedAt.IsZero() || startedAt.After(m.now())) {
		startedAt = m.now()
		m.startedAt = startedAt
	}
	if !st.Running {
		m.startedAt = time.Time{}
	}
	m.mu.Unlock()
	if st.Running && st.Since.IsZero() {
		st.Since = startedAt
	}
	if st.Running && !st.Since.IsZero() {
		st.UptimeSeconds = int64(m.now().Sub(st.Since).Seconds())
		if st.UptimeSeconds < 0 {
			st.UptimeSeconds = 0
		}
	}
	if had && prev != st.Running && m.logger != nil {
		if st.Running {
			_ = m.logger.Log(ctx, Event{Type: EvHotspotStarted, Message: "Hotspot activo detectado"})
		} else {
			_ = m.logger.Log(ctx, Event{
				Type: EvHotspotStopped, Severity: "warning", Message: "El hotspot se detuvo inesperadamente",
				Details: "cambio de estado externo detectado",
			})
		}
	}
	return st, nil
}

func (m *HotspotManager) noteError(detail string) {
	m.mu.Lock()
	m.lastError = detail
	m.mu.Unlock()
}

// LastError returns the most recent start/stop error recorded by the manager.
func (m *HotspotManager) LastError() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastError
}

// KickDevice disconnects one client without changing its authorization.
func (m *HotspotManager) KickDevice(ctx context.Context, cfg Config, dev Device) error {
	if err := m.os.Kick(ctx, cfg.Adapter, dev.MAC); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvDeviceKicked, Severity: "warning", DeviceMAC: dev.MAC, DeviceName: dev.Name,
			Message: "Dispositivo expulsado manualmente",
		})
	}
	return nil
}

// DisconnectAll disconnects every client without blocking anyone.
func (m *HotspotManager) DisconnectAll(ctx context.Context, cfg Config) error {
	if err := m.os.DisconnectAll(ctx, cfg.Adapter); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvDeviceKicked, Severity: "warning", Message: "Todos los dispositivos fueron desconectados"})
	}
	return nil
}

// BlockDevice adds a permanent blacklist entry and tries to disconnect and enforce it.
func (m *HotspotManager) BlockDevice(ctx context.Context, cfg Config, dev Device, reason string) error {
	mac, err := NormalizeMAC(dev.MAC)
	if err != nil {
		return err
	}
	if err := CheckName("motivo", reason); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Bloqueo manual desde HostPOS WiFi"
	}
	entry := BlacklistEntry{MAC: mac, Name: dev.Name, Label: dev.Label, Reason: reason, BlockedAt: m.now(), Active: true}
	if err := m.repo.PutBlacklist(ctx, entry); err != nil {
		return err
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{
			Type: EvDeviceBlocked, Severity: "warning", DeviceMAC: mac, DeviceName: dev.Name,
			Message: "Dispositivo bloqueado permanentemente",
			Details: fmt.Sprintf("motivo=%s fecha=%s", reason, entry.BlockedAt.Format(time.RFC3339)),
		})
	}
	if st, err := m.os.Status(ctx, cfg); err == nil && st.Running {
		if dev.Connected {
			if err := m.os.Kick(ctx, cfg.Adapter, mac); err != nil && m.logger != nil {
				_ = m.logger.Log(ctx, Event{
					Type: EvSystemError, Severity: "warning", DeviceMAC: mac,
					Message: "No se pudo expulsar al dispositivo bloqueado", Details: err.Error(),
				})
			}
		}
		if err := m.applyPolicy(ctx, cfg); err != nil && m.logger != nil {
			_ = m.logger.Log(ctx, Event{
				Type: EvSystemError, Severity: "warning", DeviceMAC: mac,
				Message: "No se pudo aplicar la política de acceso tras el bloqueo", Details: err.Error(),
			})
		}
	}
	return nil
}

// UnblockDevice removes the active block while preserving history and reapplies policy.
func (m *HotspotManager) UnblockDevice(ctx context.Context, cfg Config, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	entries, err := m.repo.ListBlacklist(ctx, true)
	if err != nil {
		return err
	}
	found := false
	for _, e := range entries {
		if e.MAC == norm && e.Active {
			e.Active = false
			e.UnblockedAt = m.now()
			if err := m.repo.PutBlacklist(ctx, e); err != nil {
				return err
			}
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("%w: active blacklist entry %s", ErrNotFound, norm)
	}
	if m.logger != nil {
		_ = m.logger.Log(ctx, Event{Type: EvDeviceUnblocked, DeviceMAC: norm, Message: "Dispositivo desbloqueado"})
	}
	if st, err := m.os.Status(ctx, cfg); err == nil && st.Running {
		if err := m.applyPolicy(ctx, cfg); err != nil && m.logger != nil {
			_ = m.logger.Log(ctx, Event{
				Type: EvSystemError, Severity: "warning", DeviceMAC: norm,
				Message: "No se pudo reaplicar la política de acceso tras el desbloqueo", Details: err.Error(),
			})
		}
	}
	return nil
}

// SetWhitelistEnabled toggles the whitelist gate, persists it and enforces policy when running.
func (m *HotspotManager) SetWhitelistEnabled(ctx context.Context, cfg *Config, on bool) error {
	cfg.WhitelistOn = on
	if err := m.repo.SaveConfig(ctx, *cfg); err != nil {
		return err
	}
	if m.logger != nil {
		state := "desactivada"
		if on {
			state = "activada"
		}
		_ = m.logger.Log(ctx, Event{Type: EvWhitelistChanged, Severity: "warning", Message: "Whitelist " + state})
	}
	if st, err := m.os.Status(ctx, *cfg); err == nil && st.Running {
		if err := m.applyPolicy(ctx, *cfg); err != nil && m.logger != nil {
			_ = m.logger.Log(ctx, Event{
				Type: EvSystemError, Severity: "warning",
				Message: "No se pudo aplicar la política de Whitelist", Details: err.Error(),
			})
		}
	}
	return nil
}

// ReapplyPolicy re-installs nftables rules for the current config.
func (m *HotspotManager) ReapplyPolicy(ctx context.Context, cfg Config) error {
	return m.applyPolicy(ctx, cfg)
}

// ConfiguredQuotaBlocked reports whether the quota monitor blocked Internet access.
func (m *HotspotManager) QuotaBlocked() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.quotaActive
}

// SetQuotaBlocked records the quota monitor state.
func (m *HotspotManager) SetQuotaBlocked(v bool) {
	m.mu.Lock()
	m.quotaActive = v
	m.mu.Unlock()
}

func errorString(err error) string {
	if err == nil {
		return "sin errores"
	}
	return err.Error()
}
