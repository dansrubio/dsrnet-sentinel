// modules/app/live_test.go
// Tests for concurrent background live host collection (no system reads or GTK needed).
// Depends on modules/domain, modules/platform and the standard library.
package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

type fakeWifiInspector struct{}

func (fakeWifiInspector) Interfaces(context.Context) ([]domain.WifiInterface, error) {
	return []domain.WifiInterface{{Name: "wlan0"}}, nil
}

func (fakeWifiInspector) Scan(context.Context, string) ([]domain.WifiNetwork, error) {
	return nil, nil
}

func TestDefaultLiveReaders(t *testing.T) {
	none := defaultLiveReaders(platform.Provider{})
	if none.connections == nil || none.processes == nil || none.routes == nil ||
		none.neighbors == nil || none.processNet == nil {
		t.Error("default live readers are missing a host reader")
	}
	if none.wifi != nil {
		t.Error("provider without Wi-Fi inspector exposed a wifi reader")
	}
	withWifi := defaultLiveReaders(platform.Provider{Wifi: fakeWifiInspector{}})
	if withWifi.wifi == nil {
		t.Error("provider with Wi-Fi inspector did not expose a wifi reader")
	}
}

func TestCollectLive(t *testing.T) {
	conns := []domain.Connection{{Protocol: "tcp"}, {Protocol: "udp"}}
	procs := []domain.Process{{PID: 1}, {PID: 2}, {PID: 3}}
	routes := []domain.Route{{Destination: "0.0.0.0/0"}}
	neighbors := []domain.Neighbor{{IP: "192.168.1.1"}}
	wifi := []domain.WifiInterface{{Name: "wlan0"}}
	deadline := func(ctx context.Context, name string) {
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("%s reader context has no deadline", name)
		}
	}
	readers := liveReaders{
		connections: func(ctx context.Context) ([]domain.Connection, error) {
			deadline(ctx, "connections")
			return conns, nil
		},
		processes: func(ctx context.Context) ([]domain.Process, error) {
			deadline(ctx, "processes")
			return procs, nil
		},
		routes: func(ctx context.Context) ([]domain.Route, error) {
			deadline(ctx, "routes")
			return routes, nil
		},
		neighbors: func(ctx context.Context) ([]domain.Neighbor, error) {
			deadline(ctx, "neighbors")
			return neighbors, nil
		},
		wifi: func(ctx context.Context) ([]domain.WifiInterface, error) {
			deadline(ctx, "wifi")
			return wifi, nil
		},
	}
	snap := collectLive(context.Background(), readers, time.Second)
	if len(snap.conns) != len(conns) || snap.connErr != nil {
		t.Errorf("connections = %d, err %v", len(snap.conns), snap.connErr)
	}
	if len(snap.procs) != len(procs) || snap.procErr != nil {
		t.Errorf("processes = %d, err %v", len(snap.procs), snap.procErr)
	}
	if len(snap.routes) != len(routes) || snap.routeErr != nil {
		t.Errorf("routes = %d, err %v", len(snap.routes), snap.routeErr)
	}
	if len(snap.neighbors) != len(neighbors) || snap.neighborErr != nil {
		t.Errorf("neighbors = %d, err %v", len(snap.neighbors), snap.neighborErr)
	}
	if len(snap.wifi) != len(wifi) || snap.wifiErr != nil || snap.wifiOff {
		t.Errorf("wifi = %d, err %v, off %v", len(snap.wifi), snap.wifiErr, snap.wifiOff)
	}
}

func TestCollectLivePartialFailure(t *testing.T) {
	errConns := errors.New("sockets failed")
	errWifi := errors.New("wifi failed")
	readers := liveReaders{
		connections: func(context.Context) ([]domain.Connection, error) { return nil, errConns },
		processes:   func(context.Context) ([]domain.Process, error) { return []domain.Process{{PID: 7}}, nil },
		routes:      func(context.Context) ([]domain.Route, error) { return nil, nil },
		neighbors:   func(context.Context) ([]domain.Neighbor, error) { return nil, nil },
		wifi:        func(context.Context) ([]domain.WifiInterface, error) { return nil, errWifi },
	}
	snap := collectLive(context.Background(), readers, time.Second)
	if !errors.Is(snap.connErr, errConns) {
		t.Errorf("connErr = %v, want %v", snap.connErr, errConns)
	}
	if len(snap.procs) != 1 || snap.procs[0].PID != 7 || snap.procErr != nil {
		t.Errorf("processes = %+v, err %v", snap.procs, snap.procErr)
	}
	if !errors.Is(snap.wifiErr, errWifi) {
		t.Errorf("wifiErr = %v, want %v", snap.wifiErr, errWifi)
	}
	if snap.wifiOff {
		t.Error("wifi reader was present but snapshot marked it off")
	}
}

func TestCollectLiveNoWifi(t *testing.T) {
	readers := liveReaders{
		connections: func(context.Context) ([]domain.Connection, error) { return nil, nil },
		processes:   func(context.Context) ([]domain.Process, error) { return nil, nil },
		routes:      func(context.Context) ([]domain.Route, error) { return nil, nil },
		neighbors:   func(context.Context) ([]domain.Neighbor, error) { return nil, nil },
	}
	snap := collectLive(context.Background(), readers, time.Second)
	if !snap.wifiOff || snap.wifiErr != nil {
		t.Errorf("wifiOff = %v, wifiErr = %v", snap.wifiOff, snap.wifiErr)
	}
}

func TestCollectLiveTimeoutAndCancel(t *testing.T) {
	block := func(ctx context.Context) ([]domain.WifiInterface, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	readers := liveReaders{
		connections: func(context.Context) ([]domain.Connection, error) { return nil, nil },
		processes:   func(context.Context) ([]domain.Process, error) { return nil, nil },
		routes:      func(context.Context) ([]domain.Route, error) { return nil, nil },
		neighbors:   func(context.Context) ([]domain.Neighbor, error) { return nil, nil },
		wifi:        block,
	}
	start := time.Now()
	snap := collectLive(context.Background(), readers, 20*time.Millisecond)
	if !errors.Is(snap.wifiErr, context.DeadlineExceeded) {
		t.Errorf("timeout wifiErr = %v, want deadline exceeded", snap.wifiErr)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("collectLive took %v after its timeout", elapsed)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	snap = collectLive(ctx, readers, time.Minute)
	if !errors.Is(snap.wifiErr, context.Canceled) {
		t.Errorf("cancelled wifiErr = %v, want context canceled", snap.wifiErr)
	}
}
