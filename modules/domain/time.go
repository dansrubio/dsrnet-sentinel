// modules/domain/time.go
// Pure helpers for time windows and buckets.
// Used by the modules that query or aggregate data; depends only on the standard library.

package domain

import "time"

// Callers must pass UTC times. Every returned time is in UTC.

// Since returns the instant d before now.
func Since(d time.Duration, now time.Time) time.Time { return now.Add(-d).UTC() }

// Until returns now as the upper bound of a window.
func Until(now time.Time) time.Time { return now.UTC() }

// Window returns the bounds of the window of length d that ends at now.
func Window(d time.Duration, now time.Time) (from, to time.Time) {
	return Since(d, now), Until(now)
}

// Bucket floors ts to a multiple of size. A size of zero or less leaves ts
// unchanged. Multiples are counted from the zero time, so sizes that divide
// a day start at UTC midnight.
func Bucket(ts time.Time, size time.Duration) time.Time {
	return ts.UTC().Truncate(size)
}

// DayStart returns the UTC midnight that starts the day of ts.
func DayStart(ts time.Time) time.Time {
	y, m, d := ts.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// MonthStart returns the UTC midnight that starts the month of ts.
func MonthStart(ts time.Time) time.Time {
	y, m, _ := ts.UTC().Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

// InWindow reports whether ts is in [from, to).
func InWindow(ts, from, to time.Time) bool {
	return !ts.Before(from) && ts.Before(to)
}
