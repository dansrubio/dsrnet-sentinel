// modules/cmdutil/time.go
// Time helpers of the sentinel CLI: --since parsing and short duration formatting.
// Used by modules/cmd/sentinel; depends only on the standard library.

package cmdutil

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"
)

// relativeRe matches a signed integer followed by letters, such as "24h" or "-5x".
var relativeRe = regexp.MustCompile(`^(-?\d+)([A-Za-z]+)$`)

// units maps the accepted relative units to their length.
var units = map[string]time.Duration{
	"s": time.Second,
	"m": time.Minute,
	"h": time.Hour,
	"d": 24 * time.Hour,
	"w": 7 * 24 * time.Hour,
}

// ParseSince converts the value of --since or --until into a UTC time.
//
// It accepts the empty string (zero time, meaning "no bound"), a relative
// duration back from now ("30s", "30m", "24h", "7d", "2w"), an RFC 3339
// timestamp ("2026-12-19T10:00:00Z", "2026-12-19T10:00:00+02:00") and a date
// ("2026-12-19", taken as UTC midnight). Zero, negative and unknown units are
// rejected. Errors have the form: since: "<input>": <reason>.
func ParseSince(s string, now time.Time) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}

	if m := relativeRe.FindStringSubmatch(s); m != nil {
		unit, ok := units[m[2]]
		if !ok {
			return time.Time{}, fmt.Errorf("since: %q: unknown unit %q (use s, m, h, d or w)", s, m[2])
		}
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("since: %q: number out of range", s)
		}
		if n <= 0 {
			return time.Time{}, fmt.Errorf("since: %q: duration must be greater than zero", s)
		}
		if n > math.MaxInt64/int64(unit) {
			return time.Time{}, fmt.Errorf("since: %q: duration too large", s)
		}
		return now.UTC().Add(-time.Duration(n) * unit), nil
	}

	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("since: %q: not a duration (e.g. 24h, 7d), an RFC 3339 timestamp or a YYYY-MM-DD date", s)
}

// FormatDuration writes d in a short human form using its two largest
// non-zero units, truncating the rest: "12s", "3m45s", "2h15m", "5d3h".
// Durations shorter than one second, in either direction, are "0s". Any other
// negative duration gets a leading "-".
func FormatDuration(d time.Duration) string {
	if d < 0 {
		if d == math.MinInt64 { // -d would overflow
			d = math.MaxInt64
		} else {
			d = -d
		}
		if s := FormatDuration(d); s != "0s" {
			return "-" + s
		}
		return "0s"
	}

	total := int64(d / time.Second)
	days := total / 86400
	hours := total % 86400 / 3600
	mins := total % 3600 / 60
	secs := total % 60

	switch {
	case days > 0:
		return pair(days, "d", hours, "h")
	case hours > 0:
		return pair(hours, "h", mins, "m")
	case mins > 0:
		return pair(mins, "m", secs, "s")
	}
	return fmt.Sprintf("%ds", secs)
}

// pair writes "<a><au>" followed by "<b><bu>" when b is not zero.
func pair(a int64, au string, b int64, bu string) string {
	if b == 0 {
		return fmt.Sprintf("%d%s", a, au)
	}
	return fmt.Sprintf("%d%s%d%s", a, au, b, bu)
}

// FormatRelative describes t relative to now: "3m ago" for the past and
// "in 3m" for the future. The zero time is "never".
func FormatRelative(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := now.Sub(t)
	if d < 0 {
		return "in " + FormatDuration(-max(d, -math.MaxInt64))
	}
	return FormatDuration(d) + " ago"
}
