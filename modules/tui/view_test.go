// modules/tui/view_test.go
// Pure renderer tests: direct Model construction, no Bubble Tea program.
// Depends on modules/domain and modules/usage for fixture literals.

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

func mustContain(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func viewModel() Model {
	now := testNow()
	return Model{
		keys:  defaultKeys(),
		clock: func() time.Time { return now },
		width: 120,
	}
}

func TestRenderSummaryEmpty(t *testing.T) {
	mustContain(t, renderSummary(viewModel()), "no metrics yet — is sentineld running?")
}

func TestRenderSummaryWithData(t *testing.T) {
	m := viewModel()
	now := m.now()
	m.summary = summaryData{
		LastMetricAt: now.Add(-5 * time.Second),
		IfaceCount:   2,
		Events24h:    3,
		EventsOpen:   1,
		GeoLine:      "Mountain View, United States · AS15169 · Google LLC",
	}
	mustContain(t, renderSummary(m),
		"Last metric:", "Daemon:", "fresh",
		"Interfaces active:", "Events (24h):", "Open events:", "Location:",
		"Mountain View, United States")
}

func TestRenderSummaryStale(t *testing.T) {
	m := viewModel()
	m.summary = summaryData{LastMetricAt: m.now().Add(-time.Hour), Stale: true}
	mustContain(t, renderSummary(m), "Daemon:", "stale")
}

func TestRenderNetwork(t *testing.T) {
	mustContain(t, renderNetwork(viewModel()), "no interface rate data")

	m := viewModel()
	m.network = networkData{Rows: []networkRow{
		{Iface: "eth0", RxRate: 100, TxRate: 50, At: m.now()},
	}}
	mustContain(t, renderNetwork(m), "IFACE", "RX (B/s)", "eth0")
}

func TestRenderDiagnostics(t *testing.T) {
	mustContain(t, renderDiagnostics(viewModel()), "no probe data")

	m := viewModel()
	m.diagnostics = diagnosticsData{Rows: []diagRow{
		{Target: "1.1.1.1", OK: true, RTTMs: 12, At: m.now()},
		{Target: "8.8.8.8", OK: false, LossPct: 100, At: m.now()},
	}}
	mustContain(t, renderDiagnostics(m), "TARGET", "1.1.1.1", "yes", "8.8.8.8", "no")
}

func TestRenderDevices(t *testing.T) {
	mustContain(t, renderDevices(viewModel()), "no devices discovered")

	m := viewModel()
	m.devices = devicesData{Rows: []deviceRow{
		{MAC: "aa:bb:cc:dd:ee:ff", IP: "192.168.1.10", Iface: "eth0",
			Hostname: "host-a", Vendor: "Vendor A", LastSeen: m.now()},
		{MAC: "aa:bb:cc:dd:ee:09", IP: "192.168.1.19", LastSeen: m.now()},
	}}
	mustContain(t, renderDevices(m), "MAC", "aa:bb:cc:dd:ee:ff", "host-a", "Vendor A")
}

func TestRenderUsage(t *testing.T) {
	mustContain(t, renderUsage(viewModel()), "no usage data")

	m := viewModel()
	bucket := usage.Bucket{Iface: "eth0", RxBytes: 2000, TxBytes: 1000}
	res := usage.Result{TotalRx: 2000, TotalTx: 1000, Buckets: []usage.Bucket{bucket}}
	m.usage = usageData{
		Day:   res,
		Month: res,
		Projection: usage.Projection{
			ProjRx: 6000, ProjTx: 3000, DaysElapsed: 10.5, DaysInMonth: 30,
		},
	}
	mustContain(t, renderUsage(m), "Day:", "Month:", "Projection (month end):", "RX:")
}

func TestRenderAlerts(t *testing.T) {
	mustContain(t, renderAlerts(viewModel()), "Open events:", "none")

	m := viewModel()
	now := m.now()
	m.alerts = alertsData{
		Open: []alertRow{{
			ID: 1, Type: "device_appeared", Severity: domain.SeverityWarning,
			StartedAt: now.Add(-2 * time.Hour), Duration: "2h",
		}},
		Recent: []alertRow{{
			ID: 2, Type: "internet_down", Severity: domain.SeverityCritical,
			StartedAt: now.Add(-3 * time.Hour), EndedAt: &now, Duration: "1h",
		}},
	}
	mustContain(t, renderAlerts(m),
		"Open events:", "device_appeared", "warning",
		"Recent events", "internet_down", "critical")
}

func TestRenderHeaderStaleFresh(t *testing.T) {
	m := viewModel()
	m.activeTab = tabNetwork
	m.summary = summaryData{LastMetricAt: m.now().Add(-time.Minute), Stale: true}
	mustContain(t, m.renderHeader(), "dsrnet-sentinel", "Summary", "Network", "stale")

	m.summary = summaryData{LastMetricAt: m.now().Add(-5 * time.Second)}
	mustContain(t, m.renderHeader(), "fresh")

	m.summary = summaryData{}
	mustContain(t, m.renderHeader(), "no metrics yet")
}

func TestRenderFooter(t *testing.T) {
	mustContain(t, viewModel().renderFooter(), "tab: next", "q: quit")
}

func TestRenderHelp(t *testing.T) {
	mustContain(t, renderHelp(), "Tabs:", "Keys:", "dsrnet-sentinel TUI — help")
}
