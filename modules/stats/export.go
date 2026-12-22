// modules/stats/export.go
// CSV and JSON exporters for a statistics Snapshot.
// Used by the GUI export actions and tests; depends on the standard library and stats.go only.

package stats

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"
)

var csvHeader = []string{
	"bucket_start", "bucket_end", "complete", "rx_bytes", "tx_bytes",
	"rx_rate_avg", "rx_rate_max", "tx_rate_avg", "tx_rate_max",
	"ping_samples", "ping_ok", "ping_avg_rtt_ms", "ping_max_rtt_ms", "ping_max_loss_percent",
	"dns_samples", "dns_ok", "dns_avg_ms", "dns_max_ms",
	"http_samples", "http_ok", "http_avg_ms", "http_max_ms",
	"events",
}

// WriteJSON writes s as indented JSON followed by a newline. Times are RFC
// 3339 in UTC and HTML characters are not escaped.
func WriteJSON(w io.Writer, s Snapshot) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return fmt.Errorf("stats: write json: %w", err)
	}
	return nil
}

// WriteCSV writes one CSV row per bucket with the header listed in csvHeader.
// Floats use three decimals and times are RFC 3339 in UTC.
func WriteCSV(w io.Writer, s Snapshot) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return fmt.Errorf("stats: write csv header: %w", err)
	}
	for _, b := range s.Buckets {
		row := []string{
			b.Start.UTC().Format(time.RFC3339),
			b.End.UTC().Format(time.RFC3339),
			strconv.FormatBool(b.Complete),
			strconv.FormatUint(b.RxBytes, 10),
			strconv.FormatUint(b.TxBytes, 10),
			csvFloat(b.RxRateAvg), csvFloat(b.RxRateMax),
			csvFloat(b.TxRateAvg), csvFloat(b.TxRateMax),
			strconv.FormatInt(b.PingSamples, 10), strconv.FormatInt(b.PingOK, 10),
			csvFloat(b.PingAvgMS), csvFloat(b.PingMaxMS), csvFloat(b.PingMaxLoss),
			strconv.FormatInt(b.DNSSamples, 10), strconv.FormatInt(b.DNSOK, 10),
			csvFloat(b.DNSAvgMS), csvFloat(b.DNSMaxMS),
			strconv.FormatInt(b.HTTPSamples, 10), strconv.FormatInt(b.HTTPOK, 10),
			csvFloat(b.HTTPAvgMS), csvFloat(b.HTTPMaxMS),
			strconv.Itoa(b.Events),
		}
		if err := cw.Write(row); err != nil {
			return fmt.Errorf("stats: write csv row: %w", err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("stats: flush csv: %w", err)
	}
	return nil
}

func csvFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}
