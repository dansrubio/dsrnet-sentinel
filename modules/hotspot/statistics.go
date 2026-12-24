// modules/hotspot/statistics.go
// StatisticsManager: real historical series, device consumption and availability periods.
// Used by HotspotService and the GUI; depends on types.go, repo.go, events.go and events logger.
package hotspot

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"
)

// StatisticsManager aggregates persisted hotspot samples and events.
type StatisticsManager struct {
	repo   Repository
	logger *EventLogger
	now    NowFunc
}

// NewStatisticsManager creates a statistics manager.
func NewStatisticsManager(repo Repository, logger *EventLogger, now NowFunc) *StatisticsManager {
	if now == nil {
		now = time.Now
	}
	return &StatisticsManager{repo: repo, logger: logger, now: now}
}

// RecordTraffic persists a traffic sample.
func (m *StatisticsManager) RecordTraffic(ctx context.Context, s TrafficSample) error {
	return m.repo.AddTrafficSample(ctx, s)
}

// TrafficSeries returns downsampled download/upload rates and connected counts for a range.
func (m *StatisticsManager) TrafficSeries(ctx context.Context, r TimeRange, maxPoints int) (TrafficSeries, error) {
	r = rangeWithLimit(r, m.now(), time.Hour)
	samples, err := m.repo.QueryTrafficSamples(ctx, r, 0)
	if err != nil {
		return TrafficSeries{}, err
	}
	return DownsampleTraffic(samples, maxPoints), nil
}

// DownsampleTraffic averages samples into at most maxPoints buckets.
func DownsampleTraffic(samples []TrafficSample, maxPoints int) TrafficSeries {
	var out TrafficSeries
	if maxPoints <= 0 {
		maxPoints = 180
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].TS.Before(samples[j].TS) })
	if len(samples) == 0 {
		return out
	}
	size := int(math.Ceil(float64(len(samples)) / float64(maxPoints)))
	if size < 1 {
		size = 1
	}
	for start := 0; start < len(samples); start += size {
		end := start + size
		if end > len(samples) {
			end = len(samples)
		}
		chunk := samples[start:end]
		var down, up float64
		for _, s := range chunk {
			down += s.DownloadBPS
			up += s.UploadBPS
		}
		n := float64(len(chunk))
		out.Timestamps = append(out.Timestamps, chunk[0].TS)
		out.Download = append(out.Download, down/n)
		out.Upload = append(out.Upload, up/n)
		out.Connected = append(out.Connected, chunk[len(chunk)-1].Connected)
	}
	return out
}

// DeviceConsumption aggregates per-device traffic in a range, enriched with labels and names.
func (m *StatisticsManager) DeviceConsumption(ctx context.Context, r TimeRange, metric string) ([]DeviceConsumption, error) {
	r = rangeWithLimit(r, m.now(), time.Hour)
	items, err := m.repo.QueryDeviceConsumption(ctx, r)
	if err != nil {
		return nil, err
	}
	labels, _ := m.repo.ListLabels(ctx)
	names := map[string]string{}
	if white, err := m.repo.ListWhitelist(ctx); err == nil {
		for _, w := range white {
			if w.Name != "" {
				names[w.MAC] = w.Name
			}
		}
	}
	if black, err := m.repo.ListBlacklist(ctx, true); err == nil {
		for _, b := range black {
			if b.Name != "" {
				names[b.MAC] = b.Name
			}
		}
	}
	for i := range items {
		it := &items[i]
		it.Name = names[it.MAC]
		if it.Name == "" {
			it.Name = it.MAC
		}
		it.Label = labels[it.MAC]
		it.Total = it.Download + it.Upload
	}
	sort.Slice(items, func(i, j int) bool {
		switch metric {
		case "download":
			return items[i].Download > items[j].Download
		case "upload":
			return items[i].Upload > items[j].Upload
		default:
			return items[i].Total > items[j].Total
		}
	})
	return items, nil
}

// ConnectionSeries is the history of connected device counts.
type ConnectionSeries struct {
	Timestamps []time.Time `json:"timestamps"`
	Connected  []int       `json:"connected"`
	MaxRange   int         `json:"max_range"`
	MaxEver    int         `json:"max_ever"`
}

// Connections returns the evolution of active connections and historical maxima.
func (m *StatisticsManager) Connections(ctx context.Context, r TimeRange, maxPoints int) (ConnectionSeries, error) {
	r = rangeWithLimit(r, m.now(), time.Hour)
	ts, err := m.TrafficSeries(ctx, r, maxPoints)
	if err != nil {
		return ConnectionSeries{}, err
	}
	out := ConnectionSeries{Timestamps: ts.Timestamps, Connected: ts.Connected}
	for _, n := range ts.Connected {
		if n > out.MaxRange {
			out.MaxRange = n
		}
	}
	if maxRange, err := m.repo.MaxConnectedSince(ctx, r.From); err == nil {
		out.MaxRange = maxRange
	}
	out.MaxEver, _ = m.repo.MaxConnectedSince(ctx, time.Unix(0, 0))
	return out, nil
}

// AvailabilityReport summarizes known active/inactive hotspot periods.
type AvailabilityReport struct {
	Segments        []AvailabilitySegment `json:"segments"`
	Restarts        int                   `json:"restarts"`
	Interruptions   int                   `json:"interruptions"`
	ActiveSeconds   int64                 `json:"active_seconds"`
	InactiveSeconds int64                 `json:"inactive_seconds"`
}

// Availability derives hotspot on/off periods from real persisted lifecycle events.
func (m *StatisticsManager) Availability(ctx context.Context, r TimeRange) (AvailabilityReport, error) {
	r = rangeWithLimit(r, m.now(), 24*time.Hour)
	if r.From.After(r.To) {
		return AvailabilityReport{}, nil
	}
	events, err := m.repo.QueryEvents(ctx, EventFilter{
		Types: []string{EvHotspotStarted, EvHotspotStopped, EvHotspotRestarted, EvHotspotError},
		To:    m.now().Add(time.Minute), Limit: 5000,
	})
	if err != nil {
		return AvailabilityReport{}, err
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].TS.Equal(events[j].TS) {
			return events[i].ID < events[j].ID
		}
		return events[i].TS.Before(events[j].TS)
	})
	var report AvailabilityReport
	running := false
	known := false
	var open time.Time
	closeSeg := func(end time.Time, active bool) {
		if open.IsZero() || !end.After(open) {
			return
		}
		clipped := clipSegment(open, end, r.From, r.To, active)
		if clipped != nil {
			report.Segments = append(report.Segments, *clipped)
			if active {
				report.ActiveSeconds += int64(clipped.End.Sub(clipped.Start).Seconds())
			} else {
				report.InactiveSeconds += int64(clipped.End.Sub(clipped.Start).Seconds())
			}
		}
	}
	inRange := func(t time.Time) bool { return !t.Before(r.From) && !t.After(r.To) }
	for _, e := range events {
		switch e.Type {
		case EvHotspotStarted:
			if !running {
				if known && !open.IsZero() {
					closeSeg(e.TS, false)
				}
				known, running, open = true, true, e.TS
			}
		case EvHotspotStopped:
			if running {
				closeSeg(e.TS, true)
				running = false
				open = e.TS
				known = true
				if inRange(e.TS) && looksUnexpected(e) {
					report.Interruptions++
				}
			} else if !known {
				known, running, open = true, false, e.TS
			}
		case EvHotspotRestarted:
			if running {
				closeSeg(e.TS, true)
			} else if known && !open.IsZero() {
				closeSeg(e.TS, false)
			}
			known, running, open = true, true, e.TS
			if inRange(e.TS) {
				report.Restarts++
			}
		case EvHotspotError:
			if inRange(e.TS) && running {
				report.Interruptions++
			}
		}
	}
	if known && !open.IsZero() {
		end := m.now()
		if end.After(r.To) {
			end = r.To
		}
		closeSeg(end, running)
	}
	sort.Slice(report.Segments, func(i, j int) bool { return report.Segments[i].Start.Before(report.Segments[j].Start) })
	return report, nil
}

func clipSegment(start, end, from, to time.Time, running bool) *AvailabilitySegment {
	if end.Before(from) || start.After(to) {
		return nil
	}
	if start.Before(from) {
		start = from
	}
	if end.After(to) {
		end = to
	}
	if !end.After(start) {
		return nil
	}
	return &AvailabilitySegment{Start: start, End: end, Running: running}
}

func looksUnexpected(e Event) bool {
	if e.Severity == "warning" || e.Severity == "error" {
		return true
	}
	return strings.Contains(strings.ToLower(e.Details), "inesperad") ||
		strings.Contains(strings.ToLower(e.Message), "inesperad")
}

// Prune removes obsolete samples while keeping the last 35 days for 30-day queries.
func (m *StatisticsManager) Prune(ctx context.Context) error {
	return m.repo.PruneHotspot(ctx, m.now().Add(-35*24*time.Hour))
}

// ParseRangeDuration converts a named UI range into a TimeRange ending now.
func ParseRangeDuration(name string, now time.Time) TimeRange {
	var d time.Duration
	switch name {
	case "1h":
		d = time.Hour
	case "24h":
		d = 24 * time.Hour
	case "7d":
		d = 7 * 24 * time.Hour
	case "30d":
		d = 30 * 24 * time.Hour
	default:
		d = time.Hour
	}
	return TimeRange{From: now.Add(-d), To: now}
}

// ParseCustomRange parses two "YYYY-MM-DD HH:MM" or RFC3339 values; empty bounds use defaults.
func ParseCustomRange(fromText, toText string, now time.Time) (TimeRange, error) {
	r := TimeRange{From: now.Add(-24 * time.Hour), To: now}
	if s := strings.TrimSpace(fromText); s != "" {
		t, err := parseTimeInput(s, now)
		if err != nil {
			return TimeRange{}, err
		}
		r.From = t
	}
	if s := strings.TrimSpace(toText); s != "" {
		t, err := parseTimeInput(s, now)
		if err != nil {
			return TimeRange{}, err
		}
		if len(s) <= 10 {
			t = t.Add(24*time.Hour - time.Second)
		}
		r.To = t
	}
	if r.From.After(r.To) {
		return TimeRange{}, ErrInvalid
	}
	return r, nil
}

func parseTimeInput(s string, now time.Time) (time.Time, error) {
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, now.Location()); err == nil {
			return t, nil
		}
	}
	return time.Time{}, ErrInvalid
}
