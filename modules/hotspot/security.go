// modules/hotspot/security.go
// SecurityManager: password generation, security mode availability and policy warnings.
// Used by HotspotManager and the GUI; depends on types.go, validation.go and crypto/rand.
package hotspot

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
)

const passAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// SecurityManager validates wireless security and generates strong passphrases.
type SecurityManager struct{}

// NewSecurityManager creates a security manager.
func NewSecurityManager() *SecurityManager { return &SecurityManager{} }

// GeneratePassphrase returns a cryptographically random passphrase of 20 characters.
func (s *SecurityManager) GeneratePassphrase() (string, error) {
	out := make([]byte, 20)
	max := big.NewInt(int64(len(passAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("hotspot: generate passphrase: %w", err)
		}
		out[i] = passAlphabet[n.Int64()]
	}
	return string(out), nil
}

// Validate checks the security-related subset of a configuration.
func (s *SecurityManager) Validate(cfg Config, caps Capabilities, apply bool) ValidationResult {
	full := ValidateConfig(cfg, caps, apply)
	filtered := ValidationResult{}
	for _, e := range full.Errors {
		// Keep password, security and WPS diagnostics for callers that only care about security.
		if containsAny(e, "Contraseña", "seguridad", "WPS", "SSID", "seguridad ") {
			filtered.Errors = append(filtered.Errors, e)
		}
	}
	filtered.Warnings = full.Warnings
	return filtered
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		if len(p) > 0 && len(s) >= len(p) {
			for i := 0; i+len(p) <= len(s); i++ {
				if s[i:i+len(p)] == p {
					return true
				}
			}
		}
	}
	return false
}

// SecurityOption is one selectable security mode with its availability.
type SecurityOption struct {
	Mode    string  `json:"mode"`
	Feature Feature `json:"feature"`
}

// Options returns security modes available for the selected adapter and system.
func (s *SecurityManager) Options(ctx context.Context, caps Capabilities, adapterName string) []SecurityOption {
	_ = ctx
	adapter, ok := caps.AdapterByName(adapterName)
	out := make([]SecurityOption, 0, 4)
	for _, mode := range []string{SecWPA2, SecWPA3, SecMixed, SecOpen} {
		var feat Feature
		if !ok {
			feat = Feature{State: StateUnavailable, Detail: "adaptador no disponible"}
		} else {
			feat = AdapterFeature(caps, adapter, securityFeatureKey(mode))
			if mode == SecOpen && feat.State == "" && adapter.SupportsAP {
				feat = Feature{State: StateAvailable}
			}
		}
		out = append(out, SecurityOption{Mode: mode, Feature: feat})
	}
	return out
}

// securityFeatureKey maps a security mode to its adapter feature key.
func securityFeatureKey(mode string) string {
	switch mode {
	case SecWPA2:
		return FeatWPA2
	case SecWPA3:
		return FeatWPA3
	case SecMixed:
		return FeatMixed
	case SecOpen:
		return FeatOpen
	}
	return mode
}

// ApplyPassword changes the passphrase, validates strength and returns warnings.
func (s *SecurityManager) ApplyPassword(cfg *Config, pass string) ([]string, error) {
	if err := ValidatePassphrase(cfg.Security, cfg.SSID, pass); err != nil {
		return nil, err
	}
	cfg.Passphrase = pass
	return PasswordWarnings(cfg.SSID, pass), nil
}
