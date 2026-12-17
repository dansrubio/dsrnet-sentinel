// modules/domain/time_test.go
// Tests for the time window and bucket helpers.
// Run by developers and CI; depends on modules/domain.

package domain

import (
	"testing"
	"time"
)

func TestTimeHelpers(t *testing.T) {
	now := time.Date(2026, 3, 15, 13, 47, 31, 500, time.UTC)
	date := func(m time.Month, d, h, mi, s, ns int) time.Time {
		return time.Date(2026, m, d, h, mi, s, ns, time.UTC)
	}
	from, to := Window(time.Hour, now)
	// The same instant seen from a zone where it is already the next day.
	zoned := now.In(time.FixedZone("x", 14*3600))

	tests := []struct {
		name      string
		got, want time.Time
	}{
		{"Since", Since(time.Hour, now), date(3, 15, 12, 47, 31, 500)},
		{"Until", Until(zoned), now},
		{"Window from", from, date(3, 15, 12, 47, 31, 500)},
		{"Window to", to, now},
		{"Bucket", Bucket(zoned, 15*time.Minute), date(3, 15, 13, 45, 0, 0)},
		{"Bucket zero size", Bucket(now, 0), now},
		{"DayStart", DayStart(zoned), date(3, 15, 0, 0, 0, 0)},
		{"MonthStart", MonthStart(zoned), date(3, 1, 0, 0, 0, 0)},
	}
	for _, tt := range tests {
		if !tt.got.Equal(tt.want) || tt.got.Location() != time.UTC {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

func TestInWindow(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	tests := []struct {
		ts   time.Time
		want bool
	}{
		{from.Add(-1), false},
		{from, true},
		{to.Add(-1), true},
		{to, false},
	}
	for _, tt := range tests {
		if got := InWindow(tt.ts, from, to); got != tt.want {
			t.Errorf("InWindow(%v) = %v, want %v", tt.ts, got, tt.want)
		}
	}
}
