// modules/tui/messages.go
// Internal Bubble Tea message types exchanged between the loaders and the model.
// Depends on bubbletea (tea.Msg), modules/cmdutil, modules/domain and modules/usage.

package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

// tickMsg is delivered by the refresh ticker; the payload is the tick time.
type tickMsg time.Time

// refreshMsg is delivered on a manual refresh (the r key).
type refreshMsg struct{ At time.Time }

// windowSizeMsg aliases tea.WindowSizeMsg for clarity in Update.
type windowSizeMsg = tea.WindowSizeMsg

// summaryData is the snapshot behind the Summary tab.
type summaryData struct {
	LastMetricAt time.Time
	Stale        bool
	StaleAfter   time.Duration
	IfaceCount   int
	Events24h    int64
	EventsOpen   int64
	GeoLine      string // "city, country · ASN · org" or ""
	Err          error
}

// networkRow is one interface's latest rates.
type networkRow struct {
	Iface  string
	RxRate float64
	TxRate float64
	At     time.Time
}

// networkData is the snapshot behind the Network tab.
type networkData struct {
	Rows []networkRow
	Err  error
}

// diagRow is the newest probe result of one target.
type diagRow struct {
	Target   string
	OK       bool
	RTTMs    float64
	JitterMs float64
	LossPct  float64
	At       time.Time
}

// diagnosticsData is the snapshot behind the Diagnostics tab.
type diagnosticsData struct {
	Rows []diagRow
	Err  error
}

// deviceRow is one discovered device, as present in the latest scan.
type deviceRow struct {
	MAC      string
	IP       string
	Iface    string
	Hostname string
	Vendor   string
	LastSeen time.Time
}

// devicesData is the snapshot behind the Devices tab.
type devicesData struct {
	Rows []deviceRow
	Err  error
}

// usageData is the snapshot behind the Usage tab.
type usageData struct {
	Day        usage.Result
	Month      usage.Result
	Projection usage.Projection
	Err        error
}

// alertRow is one event, flattened for display.
type alertRow struct {
	ID        int64
	Type      string
	Severity  domain.Severity
	StartedAt time.Time
	EndedAt   *time.Time
	Duration  string // preformatted with cmdutil.FormatDuration
	Labels    domain.Labels
}

// alertsData is the snapshot behind the Alerts tab.
type alertsData struct {
	Open   []alertRow
	Recent []alertRow
	Err    error
}
