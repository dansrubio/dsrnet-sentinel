// modules/cmdutil/time_test.go
// Tests for ParseSince, FormatDuration and FormatRelative.
// Used by go test; depends on modules/cmdutil and the standard library.

package cmdutil

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		in      string
		want    time.Time
		wantErr string // substring of the error; "" = success
	}{
		{name: "empty means no bound", in: "", want: time.Time{}},
		{name: "seconds", in: "30s", want: now.Add(-30 * time.Second)},
		{name: "minutes", in: "30m", want: now.Add(-30 * time.Minute)},
		{name: "hours", in: "24h", want: now.Add(-24 * time.Hour)},
		{name: "days", in: "7d", want: now.Add(-7 * 24 * time.Hour)},
		{name: "weeks", in: "2w", want: now.Add(-14 * 24 * time.Hour)},
		{name: "RFC3339 UTC", in: "2026-12-19T10:00:00Z", want: now},
		{name: "RFC3339 with offset", in: "2026-12-19T10:00:00+02:00", want: time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)},
		{name: "RFC3339 with fraction", in: "2026-12-19T10:00:00.5Z", want: now.Add(500 * time.Millisecond)},
		{name: "date only is UTC midnight", in: "2026-12-19", want: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)},

		{name: "zero", in: "0", wantErr: "since"},
		{name: "zero with unit", in: "0h", wantErr: "greater than zero"},
		{name: "negative", in: "-5h", wantErr: "greater than zero"},
		{name: "unknown unit", in: "5y", wantErr: "unknown unit"},
		{name: "number without unit", in: "24", wantErr: "since"},
		{name: "only a unit", in: "h", wantErr: "since"},
		{name: "garbage", in: "yesterday", wantErr: "since"},
		{name: "bad date", in: "2026-13-45", wantErr: "since"},
		{name: "overflow", in: "99999999999999999999d", wantErr: "out of range"},
		{name: "too large", in: "9999999999w", wantErr: "too large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSince(tt.in, now)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("ParseSince(%q) = %v, want an error containing %q", tt.in, got, tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %q, want it to contain %q", err, tt.wantErr)
				}
				if !strings.HasPrefix(err.Error(), "since: ") {
					t.Errorf("error = %q, want the prefix \"since: \"", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSince(%q) error = %v", tt.in, err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("ParseSince(%q) = %v, want %v", tt.in, got, tt.want)
			}
			if !got.IsZero() && got.Location() != time.UTC {
				t.Errorf("ParseSince(%q) location = %v, want UTC", tt.in, got.Location())
			}
		})
	}
}

func TestParseSinceUsesUTCFromLocalNow(t *testing.T) {
	loc := time.FixedZone("CUT", -4*3600)
	now := time.Date(2026, 12, 19, 6, 0, 0, 0, loc) // 10:00 UTC
	got, err := ParseSince("1h", now)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Errorf("ParseSince = %v (%v), want %v in UTC", got, got.Location(), want)
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{0, "0s"},
		{500 * time.Millisecond, "0s"},
		{12 * time.Second, "12s"},
		{60 * time.Second, "1m"},
		{90 * time.Second, "1m30s"},
		{3*time.Minute + 45*time.Second, "3m45s"},
		{3725 * time.Second, "1h2m"}, // two largest units; the 5s are truncated
		{2 * time.Hour, "2h"},
		{2*time.Hour + 15*time.Minute, "2h15m"},
		{24 * time.Hour, "1d"},
		{5*24*time.Hour + 3*time.Hour + 20*time.Minute, "5d3h"},
		{-90 * time.Second, "-1m30s"},
		{-500 * time.Millisecond, "0s"},
	}
	for _, tt := range tests {
		if got := FormatDuration(tt.in); got != tt.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestFormatDurationExtremes(t *testing.T) {
	if got := FormatDuration(time.Duration(math.MinInt64)); !strings.HasPrefix(got, "-") {
		t.Errorf("FormatDuration(MinInt64) = %q, want a leading '-'", got)
	}
	if got := FormatDuration(time.Duration(math.MaxInt64)); strings.HasPrefix(got, "-") || got == "" {
		t.Errorf("FormatDuration(MaxInt64) = %q", got)
	}
}

func TestFormatRelative(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		t    time.Time
		want string
	}{
		{"zero time", time.Time{}, "never"},
		{"past minutes", now.Add(-3 * time.Minute), "3m ago"},
		{"past hours", now.Add(-2 * time.Hour), "2h ago"},
		{"past days", now.Add(-5 * 24 * time.Hour), "5d ago"},
		{"past with two units", now.Add(-3*time.Minute - 45*time.Second), "3m45s ago"},
		{"future", now.Add(10 * time.Minute), "in 10m"},
		{"now", now, "0s ago"},
	}
	for _, tt := range tests {
		if got := FormatRelative(tt.t, now); got != tt.want {
			t.Errorf("%s: FormatRelative = %q, want %q", tt.name, got, tt.want)
		}
	}
}
