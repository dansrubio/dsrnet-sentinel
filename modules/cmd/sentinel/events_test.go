// modules/cmd/sentinel/events_test.go
// Tests for "sentinel events": filters, --limit, output formats and the no-match exit code.
// Used by go test only; depends on the fixtures of common_test.go.

package main

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func eventIDs(rows []eventRow) []int64 {
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEventsAll(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	code, out, errText := execCLI(t, env, "events", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[[]eventRow](t, out)
	if !equalIDs(eventIDs(got), []int64{1, 2, 3}) {
		t.Fatalf("ids = %v, want [1 2 3] oldest first", eventIDs(got))
	}

	closed := got[0]
	if closed.Type != "internet_down" || closed.Severity != "critical" || closed.EndedAt == nil {
		t.Errorf("event 1 = %+v, want a closed critical internet_down", closed)
	}
	if closed.Duration != "1h" {
		t.Errorf("event 1 duration = %q, want 1h (two hours ago to one hour ago)", closed.Duration)
	}
	if closed.Labels["target"] != "1.1.1.1" || closed.Payload["failures"] != float64(3) {
		t.Errorf("event 1 labels/payload = %v / %v", closed.Labels, closed.Payload)
	}
	if got[1].EndedAt != nil || got[2].EndedAt != nil {
		t.Error("events 2 and 3 are open, want a null ended_at")
	}
	for _, e := range got {
		if e.StartedAt.Location() != time.UTC {
			t.Errorf("event %d: started_at is not UTC", e.ID)
		}
	}
}

func TestEventsEndedAtIsExplicitNull(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	_, out, _ := execCLI(t, env, "events", "--open", "--format", "json")
	if !strings.Contains(out, `"ended_at": null`) {
		t.Errorf("open events must serialize ended_at as null:\n%s", out)
	}
}

func TestEventsFilterByType(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	code, out, _ := execCLI(t, env, "events", "--type", "internet_down", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	got := decodeJSON[[]eventRow](t, out)
	if !equalIDs(eventIDs(got), []int64{1, 3}) {
		t.Errorf("ids = %v, want [1 3]", eventIDs(got))
	}
	for _, e := range got {
		if e.Type != "internet_down" {
			t.Errorf("event %d has type %q", e.ID, e.Type)
		}
	}
}

func TestEventsOpenOnly(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	_, out, _ := execCLI(t, env, "events", "--open", "--format", "json")
	got := decodeJSON[[]eventRow](t, out)
	if !equalIDs(eventIDs(got), []int64{2, 3}) {
		t.Errorf("ids = %v, want [2 3]", eventIDs(got))
	}
	for _, e := range got {
		if e.EndedAt != nil {
			t.Errorf("event %d is closed", e.ID)
		}
	}
}

func TestEventsSeverityFilter(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	_, out, _ := execCLI(t, env, "events", "--severity", "warning", "--format", "json")
	if got := decodeJSON[[]eventRow](t, out); !equalIDs(eventIDs(got), []int64{2}) {
		t.Errorf("ids = %v, want [2]", eventIDs(got))
	}
	_, out, _ = execCLI(t, env, "events", "--severity", "CRITICAL", "--format", "json") // case-insensitive
	if got := decodeJSON[[]eventRow](t, out); !equalIDs(eventIDs(got), []int64{1, 3}) {
		t.Errorf("ids = %v, want [1 3]", eventIDs(got))
	}
}

func TestEventsInvalidSeverityIsExit1(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	code, _, errText := execCLI(t, env, "events", "--severity", "bogus")
	if code != 1 || !strings.Contains(errText, `invalid severity "bogus"`) {
		t.Errorf("exit %d, stderr %q, want exit 1 about the severity", code, errText)
	}
}

func TestEventsSinceAndUntil(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t) // events start 2h, 30m and 10m ago

	_, out, _ := execCLI(t, env, "events", "--since", "1h", "--format", "json")
	if got := decodeJSON[[]eventRow](t, out); !equalIDs(eventIDs(got), []int64{2, 3}) {
		t.Errorf("--since 1h: ids = %v, want [2 3]", eventIDs(got))
	}
	_, out, _ = execCLI(t, env, "events", "--since", "3h", "--until", "1h", "--format", "json")
	if got := decodeJSON[[]eventRow](t, out); !equalIDs(eventIDs(got), []int64{1}) {
		t.Errorf("--since 3h --until 1h: ids = %v, want [1]", eventIDs(got))
	}
	_, out, _ = execCLI(t, env, "events", "--since", time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), "--format", "json")
	if got := decodeJSON[[]eventRow](t, out); !equalIDs(eventIDs(got), []int64{2, 3}) {
		t.Errorf("--since <RFC 3339>: ids = %v, want [2 3]", eventIDs(got))
	}
}

func TestEventsInvalidSinceIsExit1(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	for _, flag := range []string{"--since", "--until"} {
		code, _, errText := execCLI(t, env, "events", flag, "5y")
		if code != 1 || !strings.Contains(errText, "since:") {
			t.Errorf("%s 5y: exit %d, stderr %q, want exit 1", flag, code, errText)
		}
	}
}

func TestEventsLimitKeepsTheMostRecent(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	_, out, _ := execCLI(t, env, "events", "--limit", "2", "--format", "json")
	if got := decodeJSON[[]eventRow](t, out); !equalIDs(eventIDs(got), []int64{2, 3}) {
		t.Errorf("--limit 2: ids = %v, want the two newest [2 3]", eventIDs(got))
	}
	_, out, _ = execCLI(t, env, "events", "--limit", "0", "--format", "json")
	if got := decodeJSON[[]eventRow](t, out); len(got) != 3 {
		t.Errorf("--limit 0: %d events, want all 3", len(got))
	}
	if code, _, _ := execCLI(t, env, "events", "--limit", "-1"); code != 1 {
		t.Errorf("--limit -1: exit %d, want 1", code)
	}
}

func TestEventsNoMatchIsExit2(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	code, out, errText := execCLI(t, env, "events", "--type", "this_does_not_exist")
	if code != 2 || out != "" || !strings.Contains(errText, "no events match") {
		t.Errorf("exit %d, stdout %q, stderr %q, want exit 2 and a no-match message", code, out, errText)
	}
}

func TestEventsTableAndCSV(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	_, out, _ := execCLI(t, env, "events", "--format", "table")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 {
		t.Fatalf("table has %d lines, want header + 3:\n%s", len(lines), out)
	}
	for _, col := range []string{"ID", "TYPE", "SEVERITY", "STARTED", "ENDED", "DURATION"} {
		if !strings.Contains(lines[0], col) {
			t.Errorf("header %q lacks %q", lines[0], col)
		}
	}
	if !strings.Contains(lines[2], "open") {
		t.Errorf("row %q: an open event must show \"open\" as its end", lines[2])
	}

	_, out, _ = execCLI(t, env, "events", "--format", "csv", "--since", "1h")
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatalf("invalid CSV: %v\n%s", err, out)
	}
	if len(rows) != 3 || rows[0][0] != "ID" || rows[1][1] != "dns_failure" || rows[2][1] != "internet_down" {
		t.Errorf("csv rows = %v", rows)
	}
}

func TestEventsMissingStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	if code, _, errText := execCLI(t, env, "events"); code != 2 || !strings.Contains(errText, "sentineld") {
		t.Errorf("exit %d, stderr %q, want exit 2 mentioning sentineld", code, errText)
	}
}
