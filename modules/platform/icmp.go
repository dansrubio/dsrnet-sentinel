// modules/platform/icmp.go
// ICMPPinger, the ICMPSender that pings a host with the pro-bing library.
// Used by Detect; depends on modules/domain and github.com/prometheus-community/pro-bing.

package platform

import (
	"context"
	"fmt"
	"strings"
	"time"

	probing "github.com/prometheus-community/pro-bing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	defaultPingCount   = 3
	defaultICMPTimeout = 3 * time.Second

	methodICMPRaw   = "icmp-raw"
	methodICMPUDP   = "icmp-udp"
	methodCancelled = "cancelled"
)

// ICMPPinger implements ICMPSender with echo requests. In privileged mode it
// uses raw sockets (CAP_NET_RAW or root); otherwise it uses unprivileged
// datagram sockets, which on Linux need the user's group inside
// net.ipv4.ping_group_range.
type ICMPPinger struct {
	timeout    time.Duration
	privileged bool
}

// ICMPOption configures an ICMPPinger.
type ICMPOption func(*ICMPPinger)

// WithICMPTimeout sets how long Ping waits for the last reply after it has sent
// the last request. The requests themselves go out one per second, and that time
// is added on top. The default is 3s.
func WithICMPTimeout(d time.Duration) ICMPOption {
	return func(p *ICMPPinger) { p.timeout = d }
}

// NewICMPPinger returns a pinger that uses raw sockets when privileged is true.
func NewICMPPinger(privileged bool, opts ...ICMPOption) *ICMPPinger {
	p := &ICMPPinger{timeout: defaultICMPTimeout, privileged: privileged}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func (p *ICMPPinger) method() string {
	if p.privileged {
		return methodICMPRaw
	}
	return methodICMPUDP
}

// pingCount returns count, or the default when it is not positive.
func pingCount(count int) int {
	if count <= 0 {
		return defaultPingCount
	}
	return count
}

// Ping sends count echo requests to host and summarizes the replies. A count
// that is not positive means 3.
//
// Jitter is approximated by the standard deviation of the round-trip times,
// which is what pro-bing reports.
//
// If ctx ends before the pings finish, Ping stops them and returns stats with
// Method "cancelled" and every packet lost, together with ctx.Err(). A
// permission failure returns an error that contains "permission denied".
func (p *ICMPPinger) Ping(ctx context.Context, host string, count int) (domain.PingStats, error) {
	count = pingCount(count)
	if err := ctx.Err(); err != nil {
		return cancelledPing(host, count), fmt.Errorf("ping %s: %w", host, err)
	}

	pinger, err := probing.NewPinger(host)
	if err != nil {
		return domain.PingStats{Target: host, Method: p.method()}, p.wrapErr(host, err)
	}
	pinger.Count = count
	// pro-bing sends one request per Interval and its Timeout covers the whole
	// run, so the time for the requests is added to the wait for the last reply.
	pinger.Timeout = p.timeout + time.Duration(count-1)*pinger.Interval
	pinger.SetPrivileged(p.privileged)

	done := make(chan error, 1) // buffered: the goroutine never blocks after a cancel
	go func() { done <- pinger.Run() }()

	select {
	case <-ctx.Done():
		pinger.Stop()
		return cancelledPing(host, count), fmt.Errorf("ping %s: %w", host, ctx.Err())
	case err := <-done:
		if err != nil {
			return domain.PingStats{Target: host, Method: p.method()}, p.wrapErr(host, err)
		}
	}

	st := pinger.Statistics()
	return domain.PingStats{
		Target:      host,
		Sent:        st.PacketsSent,
		Received:    st.PacketsRecv,
		LossPercent: st.PacketLoss,
		RTTMin:      st.MinRtt,
		RTTMean:     st.AvgRtt,
		RTTMax:      st.MaxRtt,
		Jitter:      st.StdDevRtt,
		Method:      p.method(),
	}, nil
}

// wrapErr adds the target and, for permission failures, a clear hint.
func (p *ICMPPinger) wrapErr(host string, err error) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "permission denied") || strings.Contains(msg, "operation not permitted") {
		return fmt.Errorf("ping %s: permission denied for %s sockets: %w", host, p.method(), err)
	}
	return fmt.Errorf("ping %s: %w", host, err)
}

func cancelledPing(host string, count int) domain.PingStats {
	return domain.PingStats{
		Target:      host,
		Sent:        count,
		LossPercent: 100,
		Method:      methodCancelled,
	}
}
