// modules/platform/icmp_test.go
// Tests for ICMPPinger; they need no network beyond the loopback interface.
// Run by developers and CI; depends on modules/platform and modules/domain.

package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPingCount(t *testing.T) {
	for in, want := range map[int]int{-5: 3, 0: 3, 1: 1, 10: 10} {
		if got := pingCount(in); got != want {
			t.Errorf("pingCount(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestPingerMethod(t *testing.T) {
	if got := NewICMPPinger(true).method(); got != "icmp-raw" {
		t.Errorf("privileged method = %q", got)
	}
	if got := NewICMPPinger(false).method(); got != "icmp-udp" {
		t.Errorf("unprivileged method = %q", got)
	}
}

func TestPingerOptions(t *testing.T) {
	if got := NewICMPPinger(false).timeout; got != 3*time.Second {
		t.Errorf("default timeout = %v, want 3s", got)
	}
	if got := NewICMPPinger(false, WithICMPTimeout(time.Second)).timeout; got != time.Second {
		t.Errorf("timeout = %v, want 1s", got)
	}
}

func TestPingLoopback(t *testing.T) {
	p := NewICMPPinger(false, WithICMPTimeout(2*time.Second))
	stats, err := p.Ping(context.Background(), "127.0.0.1", 0) // 0 means the default, 3
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "permission denied") || strings.Contains(msg, "operation not permitted") {
			t.Skipf("unprivileged ICMP is not allowed here: %v", err)
		}
		t.Fatal(err)
	}
	if stats.Method != "icmp-udp" || stats.Target != "127.0.0.1" {
		t.Errorf("stats = %+v", stats)
	}
	if stats.Sent != 3 {
		t.Errorf("Sent = %d, want the default 3", stats.Sent)
	}
	if stats.Received == 0 {
		t.Errorf("no replies from loopback: %+v", stats)
	}
}

func TestPingCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, tt := range []struct{ count, wantSent int }{{0, 3}, {5, 5}} {
		stats, err := NewICMPPinger(false).Ping(ctx, "127.0.0.1", tt.count)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if stats.Method != "cancelled" || stats.LossPercent != 100 || stats.Received != 0 ||
			stats.Sent != tt.wantSent || stats.Target != "127.0.0.1" {
			t.Errorf("count %d: stats = %+v", tt.count, stats)
		}
	}
}

func TestPingCanceledWhileRunning(t *testing.T) {
	// TEST-NET-1 never answers, so the ping is still running when ctx ends.
	p := NewICMPPinger(false, WithICMPTimeout(5*time.Second))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	stats, err := p.Ping(ctx, "192.0.2.1", 3)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "permission denied") {
		t.Skipf("unprivileged ICMP is not allowed here: %v", err)
	}
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "network is unreachable") {
		t.Skipf("no route to the test address: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if stats.Method != "cancelled" || stats.LossPercent != 100 {
		t.Errorf("stats = %+v", stats)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("took %v, the cancel should return quickly", elapsed)
	}
}

func TestWrapErrPermission(t *testing.T) {
	p := NewICMPPinger(true)
	err := p.wrapErr("h", errors.New("listen ip4:icmp: socket: Operation not permitted"))
	if !strings.Contains(err.Error(), "permission denied") || !strings.Contains(err.Error(), "icmp-raw") {
		t.Errorf("err = %v", err)
	}
	if err := p.wrapErr("h", errors.New("other")); strings.Contains(err.Error(), "permission denied") {
		t.Errorf("unexpected permission text: %v", err)
	}
}
