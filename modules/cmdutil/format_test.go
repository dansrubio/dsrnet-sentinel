// modules/cmdutil/format_test.go
// Tests for format parsing, resolution and the table, CSV and JSON renderers.
// Used by go test; depends on modules/cmdutil and the standard library.

package cmdutil

import (
	"bytes"
	"encoding/csv"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseFormat(t *testing.T) {
	tests := []struct {
		in      string
		want    Format
		wantErr bool
	}{
		{"", FormatAuto, false},
		{"auto", FormatAuto, false},
		{"table", FormatTable, false},
		{"json", FormatJSON, false},
		{"csv", FormatCSV, false},
		{"JSON", FormatJSON, false},
		{"  Table ", FormatTable, false},
		{"bogus", "", true},
		{"yaml", "", true},
	}
	for _, tt := range tests {
		got, err := ParseFormat(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseFormat(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseFormat(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name   string
		format Format
		isTTY  bool
		want   Format
	}{
		{"auto on a TTY", FormatAuto, true, FormatTable},
		{"auto in a pipe", FormatAuto, false, FormatJSON},
		{"table passes through", FormatTable, false, FormatTable},
		{"json passes through", FormatJSON, true, FormatJSON},
		{"csv passes through", FormatCSV, true, FormatCSV},
	}
	for _, tt := range tests {
		if got := Resolve(tt.format, tt.isTTY); got != tt.want {
			t.Errorf("%s: Resolve(%q, %v) = %q, want %q", tt.name, tt.format, tt.isTTY, got, tt.want)
		}
	}
}

func TestIsTTY(t *testing.T) {
	if IsTTY(nil) {
		t.Error("IsTTY(nil) = true, want false")
	}
	f, err := os.CreateTemp(t.TempDir(), "plain")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if IsTTY(f) {
		t.Error("IsTTY(regular file) = true, want false")
	}
	_ = f.Close()
	if IsTTY(f) {
		t.Error("IsTTY(closed file) = true, want false")
	}
}

func TestRenderTable(t *testing.T) {
	var buf bytes.Buffer
	header := []string{"IFACE", "RX", "TX"}
	rows := [][]string{
		{"eth0", "1000", "20"},
		{"wlan0-long-name", "5", "30000"},
	}
	if err := RenderTable(&buf, header, rows); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3 (header + 2 rows, no separator):\n%s", len(lines), buf.String())
	}
	if !strings.HasPrefix(lines[0], "IFACE") {
		t.Errorf("first line = %q, want the header", lines[0])
	}
	// Every row must start its second column at the same offset as the header.
	col := strings.Index(lines[0], "RX")
	for _, l := range lines[1:] {
		fields := strings.Fields(l)
		if len(fields) != 3 {
			t.Fatalf("row %q has %d fields, want 3", l, len(fields))
		}
		if got := strings.Index(l, fields[1]); got != col {
			t.Errorf("row %q: second column at %d, want %d (aligned with header)", l, got, col)
		}
	}
}

func TestRenderCSV(t *testing.T) {
	var buf bytes.Buffer
	header := []string{"ID", "NOTE"}
	rows := [][]string{
		{"1", "plain"},
		{"2", `has "quotes", and a comma`},
	}
	if err := RenderCSV(&buf, header, rows); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\r") {
		t.Errorf("CSV contains CR; want \\n line endings: %q", buf.String())
	}
	got, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("output is not valid CSV: %v", err)
	}
	if len(got) != 3 || got[0][0] != "ID" || got[2][1] != rows[1][1] {
		t.Errorf("CSV round trip = %v", got)
	}
}

func TestRenderJSON(t *testing.T) {
	ts := time.Date(2026, 12, 19, 10, 0, 0, 123456789, time.UTC)
	payload := map[string]any{
		"zeta":  1,
		"alpha": "a<b>&c",
		"at":    ts,
	}
	var buf bytes.Buffer
	if err := RenderJSON(&buf, payload); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasSuffix(out, "\n") {
		t.Error("output has no trailing newline")
	}
	if !strings.Contains(out, `"a<b>&c"`) {
		t.Errorf("HTML characters were escaped: %s", out)
	}
	if !strings.Contains(out, `"2026-12-19T10:00:00.123456789Z"`) {
		t.Errorf("time is not RFC 3339 nano UTC: %s", out)
	}
	if !strings.Contains(out, "\n  \"alpha\"") {
		t.Errorf("output is not indented with two spaces: %s", out)
	}
	// Go marshals map keys in sorted order.
	if a, at, z := strings.Index(out, `"alpha"`), strings.Index(out, `"at"`), strings.Index(out, `"zeta"`); !(a < at && at < z) {
		t.Errorf("keys are not sorted: %s", out)
	}
}

func TestRender(t *testing.T) {
	header := []string{"A"}
	rows := [][]string{{"1"}}
	payload := map[string]int{"a": 1}

	t.Run("auto is an error", func(t *testing.T) {
		var buf bytes.Buffer
		err := Render(&buf, FormatAuto, header, rows, payload)
		if err == nil || !strings.Contains(err.Error(), "unresolved") {
			t.Errorf("Render(auto) error = %v, want an \"unresolved format\" error", err)
		}
		if buf.Len() != 0 {
			t.Errorf("Render(auto) wrote %q", buf.String())
		}
	})
	t.Run("unknown is an error", func(t *testing.T) {
		if err := Render(&bytes.Buffer{}, Format("xml"), header, rows, payload); err == nil {
			t.Error("Render(xml) = nil, want an error")
		}
	})
	t.Run("table uses rows", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, FormatTable, header, rows, payload); err != nil || !strings.Contains(buf.String(), "A") {
			t.Errorf("Render(table) = %q, %v", buf.String(), err)
		}
	})
	t.Run("csv uses rows", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, FormatCSV, header, rows, payload); err != nil || buf.String() != "A\n1\n" {
			t.Errorf("Render(csv) = %q, %v", buf.String(), err)
		}
	})
	t.Run("json uses payload", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, FormatJSON, header, rows, payload); err != nil || !strings.Contains(buf.String(), `"a": 1`) {
			t.Errorf("Render(json) = %q, %v", buf.String(), err)
		}
	})
}

// failWriter fails every write.
type failWriter struct{}

var errWrite = errors.New("disk full")

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestRenderPropagatesWriterErrors(t *testing.T) {
	header := []string{"A"}
	rows := [][]string{{"1"}}
	for name, fn := range map[string]func() error{
		"table": func() error { return RenderTable(failWriter{}, header, rows) },
		"csv":   func() error { return RenderCSV(failWriter{}, header, rows) },
		"json":  func() error { return RenderJSON(failWriter{}, map[string]int{"a": 1}) },
	} {
		if err := fn(); !errors.Is(err, errWrite) {
			t.Errorf("%s: error = %v, want it to wrap the writer error", name, err)
		}
	}
}
