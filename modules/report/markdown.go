// modules/report/markdown.go
// Markdown exporter of a Report, with the local helpers that format bytes, durations and table rows.
// Used by the sentinel CLI (report --output markdown); depends on modules/domain, modules/usage, the standard library and report.go only.

package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

// WriteMarkdown writes r as a Markdown document that ends with a newline. The
// sections are Summary, Interfaces, Probes, Events, Usage (day) and Usage
// (month), followed by Projection. Byte counts are shown in KiB, MiB and so on
// with one decimal; rates in the Interfaces table are plain bytes per second.
func WriteMarkdown(w io.Writer, r Report) error {
	var b strings.Builder
	s := r.Summary

	fmt.Fprintf(&b, "# dsrnet-sentinel report\n\n")
	fmt.Fprintf(&b, "_Generated %s · window %s · store %s · schema v%d_\n\n",
		formatTime(s.GeneratedAt), s.Window, s.StorePath, s.SchemaVersion)

	writeSummary(&b, r)
	writeInterfaces(&b, r.Interfaces)
	writeProbes(&b, r.Probes)
	writeEvents(&b, r)
	writeUsage(&b, "Usage (day)", r.UsageDay)
	writeUsage(&b, "Usage (month)", r.UsageMonth)
	writeProjection(&b, r.Projection)

	text := strings.TrimRight(b.String(), "\n") + "\n"
	if _, err := io.WriteString(w, text); err != nil {
		return fmt.Errorf("report: write markdown: %w", err)
	}
	return nil
}

func writeSummary(b *strings.Builder, r Report) {
	s := r.Summary
	fmt.Fprintf(b, "## Summary\n\n")
	last := "never"
	if !s.LastMetricAt.IsZero() {
		last = formatTime(s.LastMetricAt)
	}
	fmt.Fprintf(b, "- Last metric: %s\n", last)

	switch {
	case !s.DaemonStale:
		fmt.Fprintf(b, "- Daemon: fresh\n\n")
	case s.LastMetricAt.IsZero():
		fmt.Fprintf(b, "- Daemon: stale (no metrics yet)\n\n")
	default:
		fmt.Fprintf(b, "- Daemon: stale (last metric %s ago)\n\n", formatDuration(s.GeneratedAt.Sub(s.LastMetricAt)))
	}
}

func writeInterfaces(b *strings.Builder, rows []InterfaceRow) {
	fmt.Fprintf(b, "## Interfaces\n\n")
	if len(rows) == 0 {
		fmt.Fprintf(b, "_no interface data_\n\n")
		return
	}
	b.WriteString(markdownRow("IFACE", "RX (B/s)", "TX (B/s)", "AT"))
	b.WriteString(markdownRow("---", "---", "---", "---"))
	for _, row := range rows {
		b.WriteString(markdownRow(row.Iface, fmt.Sprintf("%.0f", row.RxRate), fmt.Sprintf("%.0f", row.TxRate), formatTime(row.At)))
	}
	b.WriteString("\n")
}

func writeProbes(b *strings.Builder, rows []ProbeRow) {
	fmt.Fprintf(b, "## Probes\n\n")
	if len(rows) == 0 {
		fmt.Fprintf(b, "_no probe data_\n\n")
		return
	}
	b.WriteString(markdownRow("TARGET", "OK", "RTT (ms)", "AT"))
	b.WriteString(markdownRow("---", "---", "---", "---"))
	for _, row := range rows {
		ok, rtt := "no", "-"
		if row.OK >= 0.5 {
			ok = "yes"
			if row.RTTMs > 0 { // 0 means the round-trip time is unknown
				rtt = fmt.Sprintf("%.2f", row.RTTMs)
			}
		}
		b.WriteString(markdownRow(row.Target, ok, rtt, formatTime(row.At)))
	}
	b.WriteString("\n")
}

func writeEvents(b *strings.Builder, r Report) {
	fmt.Fprintf(b, "## Events\n\n")
	fmt.Fprintf(b, "Total in window: %d · Open: %d\n\n", len(r.Events), r.OpenEvents)
	if len(r.Events) == 0 {
		fmt.Fprintf(b, "_no events in window_\n\n")
		return
	}

	// Group by type, types in alphabetical order, events in the order they came.
	groups := make(map[string][]EventRow)
	var types []string
	for _, ev := range r.Events {
		if _, ok := groups[ev.Type]; !ok {
			types = append(types, ev.Type)
		}
		groups[ev.Type] = append(groups[ev.Type], ev)
	}
	sort.Strings(types)

	for _, typ := range types {
		evs := groups[typ]
		fmt.Fprintf(b, "### %s (%d)\n\n", typ, len(evs))
		for _, ev := range evs {
			length := "open"
			if ev.EndedAt != nil {
				length = formatDuration(ev.EndedAt.Sub(ev.StartedAt))
			}
			fmt.Fprintf(b, "- **%s** (%s) at %s · %s\n", ev.Type, severityString(ev.Severity), formatTime(ev.StartedAt), length)
			if extra := eventDetails(ev); extra != "" {
				fmt.Fprintf(b, "  %s\n", extra)
			}
		}
		b.WriteString("\n")
	}
}

// eventDetails returns "labels: k=v, ..." and "payload: {...}" for the parts
// the event has, or "" when it has neither.
func eventDetails(ev EventRow) string {
	var parts []string
	if len(ev.Labels) > 0 {
		keys := make([]string, 0, len(ev.Labels))
		for k := range ev.Labels {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		pairs := make([]string, len(keys))
		for i, k := range keys {
			pairs[i] = k + "=" + ev.Labels[k]
		}
		parts = append(parts, "labels: "+strings.Join(pairs, ", "))
	}
	if len(ev.Payload) > 0 {
		if data, err := json.Marshal(ev.Payload); err == nil {
			parts = append(parts, "payload: "+string(data))
		}
	}
	return strings.Join(parts, " · ")
}

func writeUsage(b *strings.Builder, title string, res usage.Result) {
	fmt.Fprintf(b, "## %s\n\n", title)
	if len(res.Buckets) == 0 {
		fmt.Fprintf(b, "_no usage data_\n\n")
		return
	}
	fmt.Fprintf(b, "Total: RX %s · TX %s\n\n", humanBytes(res.TotalRx), humanBytes(res.TotalTx))

	type sum struct{ rx, tx uint64 }
	perIface := make(map[string]*sum)
	for _, bk := range res.Buckets {
		s := perIface[bk.Iface]
		if s == nil {
			s = &sum{}
			perIface[bk.Iface] = s
		}
		s.rx += bk.RxBytes
		s.tx += bk.TxBytes
	}
	names := make([]string, 0, len(perIface))
	for n := range perIface {
		names = append(names, n)
	}
	sort.Strings(names)

	b.WriteString(markdownRow("IFACE", "RX", "TX"))
	b.WriteString(markdownRow("---", "---", "---"))
	for _, n := range names {
		b.WriteString(markdownRow(n, humanBytes(perIface[n].rx), humanBytes(perIface[n].tx)))
	}
	b.WriteString(markdownRow("**TOTAL**", humanBytes(res.TotalRx), humanBytes(res.TotalTx)))
	b.WriteString("\n")
}

func writeProjection(b *strings.Builder, p usage.Projection) {
	fmt.Fprintf(b, "## Projection\n\n")
	if p.DaysElapsed <= 0 || p.DaysInMonth <= 0 {
		fmt.Fprintf(b, "_not enough data to project the month_\n\n")
		return
	}
	fmt.Fprintf(b, "- Spent so far: RX %s · TX %s\n", humanBytes(p.SpentRx), humanBytes(p.SpentTx))
	fmt.Fprintf(b, "- Elapsed: %.1f of %.0f days (%.0f%%)\n", p.DaysElapsed, p.DaysInMonth, p.DaysElapsed/p.DaysInMonth*100)
	fmt.Fprintf(b, "- Projected for the month: RX %s · TX %s\n\n", humanBytes(p.ProjRx), humanBytes(p.ProjTx))
}

// humanBytes writes n with a binary unit: "0 B", "1023 B", "1.5 KiB", "1.0 GiB".
// Whole bytes have no decimals; every other unit has one.
func humanBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	v := float64(n)
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	// 1023.96 KiB prints as 1024.0: show it as 1.0 MiB instead.
	if s := fmt.Sprintf("%.1f", v); s == "1024.0" && i < len(units)-1 {
		v, i = 1, i+1
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// markdownRow returns one table row, with "|" and line breaks in the cells escaped.
func markdownRow(cells ...string) string {
	escaped := make([]string, len(cells))
	for i, c := range cells {
		c = strings.ReplaceAll(c, "|", `\|`)
		c = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(c)
		escaped[i] = c
	}
	return "| " + strings.Join(escaped, " | ") + " |\n"
}

// severityString returns the name of s, or "unknown" when it is empty.
func severityString(s domain.Severity) string {
	if s == "" {
		return "unknown"
	}
	return s.String()
}

// formatTime writes t in UTC as RFC 3339, or "never" for the zero time.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.UTC().Format(time.RFC3339)
}

// formatDuration writes d with its two largest units: "45s", "3m45s", "2h15m", "5d3h".
// This package may not import modules/cmdutil, so the helper is repeated here.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	days, hours, mins, secs := total/86400, total%86400/3600, total%3600/60, total%60
	two := func(a int64, au string, c int64, cu string) string {
		if c == 0 {
			return fmt.Sprintf("%d%s", a, au)
		}
		return fmt.Sprintf("%d%s%d%s", a, au, c, cu)
	}
	switch {
	case days > 0:
		return two(days, "d", hours, "h")
	case hours > 0:
		return two(hours, "h", mins, "m")
	case mins > 0:
		return two(mins, "m", secs, "s")
	}
	return fmt.Sprintf("%ds", secs)
}
