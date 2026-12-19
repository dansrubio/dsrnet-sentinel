// modules/daemon/alert_sink.go
// AlertSink, the interface through which the daemon hands metrics to the alert engine.
// Used by modules/daemon and implemented by modules/alerts.Engine; depends on modules/domain.

package daemon

import (
	"context"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// AlertSink receives every batch of metrics the daemon has written to the
// store. It decouples this package from modules/alerts: cmd/sentineld wires an
// alerts.Engine in as the sink.
//
// A sink that also has a Close(context.Context) error method is closed by
// Daemon.Close, before the caller closes the store.
type AlertSink interface {
	OnMetrics(ctx context.Context, metrics []domain.Metric) error
}
