// modules/hotspot/events.go
// EventLogger: validates, timestamps and persists HostPOS WiFi activity events.
// Used by every hotspot manager and the GUI; depends on types.go, repo.go and the standard library.
package hotspot

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// EventLogger persists hotspot events.
type EventLogger struct {
	repo Repository
	now  NowFunc
}

// NewEventLogger creates an event logger.
func NewEventLogger(repo Repository, now NowFunc) *EventLogger {
	if now == nil {
		now = time.Now
	}
	return &EventLogger{repo: repo, now: now}
}

// Log stores an event; timestamp and severity receive safe defaults.
func (l *EventLogger) Log(ctx context.Context, e Event) error {
	if l == nil || l.repo == nil {
		return nil
	}
	if e.TS.IsZero() {
		e.TS = l.now()
	}
	if e.Type == "" {
		e.Type = EvSystemError
	}
	if e.Severity == "" {
		e.Severity = "info"
	}
	if e.DeviceMAC != "" {
		if mac, err := NormalizeMAC(e.DeviceMAC); err == nil {
			e.DeviceMAC = mac
		}
	}
	if _, err := l.repo.AddEvent(ctx, e); err != nil {
		return fmt.Errorf("hotspot: log event %s: %w", e.Type, err)
	}
	return nil
}

// Logf logs a formatted message for a device.
func (l *EventLogger) Logf(ctx context.Context, typ, severity, mac, name, msg string, args ...any) {
	if l == nil {
		return
	}
	_ = l.Log(ctx, Event{
		Type: typ, Severity: severity, DeviceMAC: mac, DeviceName: name,
		Message: fmt.Sprintf(msg, args...),
	})
}

// List returns events matching filter.
func (l *EventLogger) List(ctx context.Context, f EventFilter) ([]Event, error) {
	if l == nil || l.repo == nil {
		return nil, nil
	}
	if f.Limit <= 0 || f.Limit > 2000 {
		f.Limit = 500
	}
	return l.repo.QueryEvents(ctx, f)
}

// MatchEventQuery reports whether an event matches a free-text query.
func MatchEventQuery(e Event, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	hay := strings.ToLower(strings.Join([]string{
		e.Type, e.Severity, e.DeviceMAC, e.DeviceName, e.Message, e.Details,
	}, " "))
	return strings.Contains(hay, q)
}

// EventTypes lists known event types for filters and tests.
var EventTypes = []string{
	EvHotspotStarted, EvHotspotStopped, EvHotspotRestarted, EvHotspotError,
	EvDeviceConnected, EvDeviceDisconnected, EvDeviceKicked, EvDeviceBlocked,
	EvDeviceUnblocked, EvWhitelistChanged, EvBlacklistChanged, EvPasswordChanged,
	EvSecurityChanged, EvConfigChanged, EvConfigRollback, EvConnectionRejected,
	EvLabelChanged, EvBandwidthChanged, EvDHCPChanged, EvSettingsChanged, EvSystemError,
}
