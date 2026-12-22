// modules/diagnostics/ping.go
// Interactive ping wrapper around the platform ICMPSender.
// Used by the GUI diagnostics page; depends on modules/platform and modules/domain.

package diagnostics

import (
	"context"
	"fmt"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

const (
	defaultPingCount = 4
	maxPingCount     = 20
)

// Pinger runs interactive pings with the platform ICMP implementation.
type Pinger struct {
	ICMP platform.ICMPSender
}

// NewPinger wraps icmp for interactive use.
func NewPinger(icmp platform.ICMPSender) *Pinger { return &Pinger{ICMP: icmp} }

// Ping sends count echo requests to target; count is clamped to 1..20.
func (p *Pinger) Ping(ctx context.Context, target string, count int) (domain.PingStats, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return domain.PingStats{}, fmt.Errorf("ping: empty target")
	}
	if strings.ContainsAny(target, " \t\r\n") {
		return domain.PingStats{}, fmt.Errorf("ping: invalid target %q", target)
	}
	if p == nil || p.ICMP == nil {
		return domain.PingStats{}, fmt.Errorf("ping %s: %w", target, platform.ErrNotSupported)
	}
	if count <= 0 {
		count = defaultPingCount
	}
	if count > maxPingCount {
		count = maxPingCount
	}
	stats, err := p.ICMP.Ping(ctx, target, count)
	if err != nil {
		return stats, fmt.Errorf("ping %s: %w", target, err)
	}
	return stats, nil
}
