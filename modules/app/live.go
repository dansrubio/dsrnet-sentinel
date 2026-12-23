// modules/app/live.go
// Background collection of live host data (sockets, processes, routes, neighbours and Wi-Fi).
// Used by window.go; depends on modules/domain and modules/platform.
package main

import (
	"context"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// liveReadTimeout bounds each live host read so one slow source cannot stall
// the refresh or the GTK main loop.
const liveReadTimeout = 3 * time.Second

// liveSnapshot carries the live host data collected off the GTK thread.
type liveSnapshot struct {
	conns       []domain.Connection
	connErr     error
	procs       []domain.Process
	procErr     error
	procNet     map[int]uint64
	routes      []domain.Route
	routeErr    error
	neighbors   []domain.Neighbor
	neighborErr error
	wifi        []domain.WifiInterface
	wifiErr     error
	wifiOff     bool
}

// liveReaders groups the host readers invoked on every background refresh.
// A nil wifi reader means the platform has no Wi-Fi inspector.
type liveReaders struct {
	connections func(context.Context) ([]domain.Connection, error)
	processes   func(context.Context) ([]domain.Process, error)
	processNet  func(context.Context) (map[int]uint64, error)
	routes      func(context.Context) ([]domain.Route, error)
	neighbors   func(context.Context) ([]domain.Neighbor, error)
	wifi        func(context.Context) ([]domain.WifiInterface, error)
}

// defaultLiveReaders binds the platform host readers for a provider.
func defaultLiveReaders(prov platform.Provider) liveReaders {
	r := liveReaders{
		connections: platform.ListConnections,
		processes:   platform.ListProcesses,
		processNet:  platform.ProcessNetworkBytes,
		routes:      platform.ListRoutes,
		neighbors:   platform.ListNeighbors,
	}
	if prov.Wifi != nil {
		r.wifi = prov.Wifi.Interfaces
	}
	return r
}

// collectLive runs every reader concurrently, each with its own timeout
// derived from ctx, and gathers the results into one snapshot. A failure in
// one source never discards the others.
func collectLive(ctx context.Context, readers liveReaders, timeout time.Duration) liveSnapshot {
	if timeout <= 0 {
		timeout = liveReadTimeout
	}
	var snap liveSnapshot
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		snap.conns, snap.connErr = readLive(ctx, timeout, readers.connections)
	}()
	go func() {
		defer wg.Done()
		snap.procs, snap.procErr = readLive(ctx, timeout, readers.processes)
	}()
	if readers.processNet != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snap.procNet, _ = readLive(ctx, timeout, readers.processNet)
		}()
	}
	go func() {
		defer wg.Done()
		snap.routes, snap.routeErr = readLive(ctx, timeout, readers.routes)
	}()
	go func() {
		defer wg.Done()
		snap.neighbors, snap.neighborErr = readLive(ctx, timeout, readers.neighbors)
	}()
	if readers.wifi == nil {
		snap.wifiOff = true
	} else {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snap.wifi, snap.wifiErr = readLive(ctx, timeout, readers.wifi)
		}()
	}
	wg.Wait()
	return snap
}

// readLive runs one reader under a timeout derived from ctx.
func readLive[T any](ctx context.Context, timeout time.Duration,
	fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if fn == nil {
		return zero, nil
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return fn(qctx)
}
