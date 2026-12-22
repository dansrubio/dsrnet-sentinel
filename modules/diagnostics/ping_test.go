// modules/diagnostics/ping_test.go
// Fixture tests for the interactive ping and trace wrappers.
// Run by developers and CI; depends on modules/diagnostics, modules/domain and modules/platform.

package diagnostics

import (
	"context"
	"errors"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

type fakeICMP struct {
	gotCount int
	stats    domain.PingStats
	err      error
}

func (f *fakeICMP) Ping(_ context.Context, _ string, count int) (domain.PingStats, error) {
	f.gotCount = count
	return f.stats, f.err
}

type fakeTracer struct {
	gotHops int
	res     domain.TraceResult
	err     error
}

func (f *fakeTracer) Trace(_ context.Context, _ string, maxHops int) (domain.TraceResult, error) {
	f.gotHops = maxHops
	return f.res, f.err
}

func TestPinger(t *testing.T) {
	icmp := &fakeICMP{stats: domain.PingStats{Target: "1.1.1.1", Sent: 4}}
	p := NewPinger(icmp)
	stats, err := p.Ping(context.Background(), " 1.1.1.1 ", 0)
	if err != nil || stats.Target != "1.1.1.1" || icmp.gotCount != defaultPingCount {
		t.Fatalf("stats = %+v, err = %v, count = %d", stats, err, icmp.gotCount)
	}
	if _, err := p.Ping(context.Background(), "", 1); err == nil {
		t.Error("expected an error for an empty target")
	}
	icmp.err = errors.New("permission denied")
	if _, err := p.Ping(context.Background(), "1.1.1.1", 99); !errors.Is(err, icmp.err) {
		t.Errorf("err = %v, want wrapped %v", err, icmp.err)
	}
	if _, err := NewPinger(nil).Ping(context.Background(), "1.1.1.1", 1); !errors.Is(err, platform.ErrNotSupported) {
		t.Errorf("nil icmp err = %v, want ErrNotSupported", err)
	}
}

func TestTracerWrapper(t *testing.T) {
	tr := &fakeTracer{res: domain.TraceResult{Target: "example.com", Reached: true}}
	res, err := NewTracer(tr).Trace(context.Background(), "example.com", 0)
	if err != nil || !res.Reached || tr.gotHops != defaultMaxHops {
		t.Fatalf("res = %+v, err = %v, hops = %d", res, err, tr.gotHops)
	}
	if _, err := NewTracer(tr).Trace(context.Background(), "", 5); err == nil {
		t.Error("expected an error for an empty target")
	}
	if _, err := NewTracer(nil).Trace(context.Background(), "example.com", 5); !errors.Is(err, platform.ErrNotSupported) {
		t.Errorf("nil tracer err = %v, want ErrNotSupported", err)
	}
}
