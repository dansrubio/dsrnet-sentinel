// modules/cmdutil/format.go
// Output formats of the sentinel CLI: parsing, TTY detection and table, CSV and JSON rendering.
// Used by modules/cmd/sentinel; depends only on the standard library.

// Package cmdutil holds the formatting helpers shared by the command line
// tools. It has no global state, prints nothing by itself and imports nothing
// from this repository: every function writes only to the io.Writer it is given.
package cmdutil

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

// Format is an output format of the CLI.
type Format string

// Supported formats. FormatAuto is only a request: call Resolve to turn it
// into a concrete format before rendering.
const (
	FormatAuto  Format = "auto"
	FormatTable Format = "table"
	FormatJSON  Format = "json"
	FormatCSV   Format = "csv"
)

// ParseFormat converts the value of a --format flag into a Format. It is case
// insensitive, ignores surrounding spaces and maps the empty string to FormatAuto.
func ParseFormat(s string) (Format, error) {
	switch f := Format(strings.ToLower(strings.TrimSpace(s))); f {
	case "":
		return FormatAuto, nil
	case FormatAuto, FormatTable, FormatJSON, FormatCSV:
		return f, nil
	}
	return "", fmt.Errorf("unknown format %q (want auto, table, json or csv)", s)
}

// Resolve turns FormatAuto into FormatTable when isTTY is true and into
// FormatJSON otherwise. Any other format is returned unchanged.
func Resolve(format Format, isTTY bool) Format {
	if format != FormatAuto {
		return format
	}
	if isTTY {
		return FormatTable
	}
	return FormatJSON
}

// IsTTY reports whether f is a character device, such as a terminal. A nil
// file, or one that cannot be inspected, is not a TTY.
func IsTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// RenderTable writes header and rows as aligned columns separated by at least
// two spaces. The header is the first line; there is no separator line below it.
func RenderTable(w io.Writer, header []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 8, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, strings.Join(header, "\t")); err != nil {
		return fmt.Errorf("render table: %w", err)
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(tw, strings.Join(row, "\t")); err != nil {
			return fmt.Errorf("render table: %w", err)
		}
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("render table: %w", err)
	}
	return nil
}

// RenderCSV writes header and rows as CSV with "\n" line endings.
func RenderCSV(w io.Writer, header []string, rows [][]string) error {
	cw := csv.NewWriter(w)
	cw.UseCRLF = false
	if err := cw.Write(header); err != nil {
		return fmt.Errorf("render csv: %w", err)
	}
	if err := cw.WriteAll(rows); err != nil { // WriteAll flushes
		return fmt.Errorf("render csv: %w", err)
	}
	return nil
}

// RenderJSON writes v as indented JSON followed by a newline. HTML characters
// such as '<' are not escaped.
func RenderJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil { // Encode appends the newline
		return fmt.Errorf("render json: %w", err)
	}
	return nil
}

// Render writes the data in the given format. Table and CSV use header and
// rows; JSON ignores them and marshals payload. FormatAuto is an error:
// callers must call Resolve first.
func Render(w io.Writer, format Format, header []string, rows [][]string, payload any) error {
	switch format {
	case FormatTable:
		return RenderTable(w, header, rows)
	case FormatCSV:
		return RenderCSV(w, header, rows)
	case FormatJSON:
		return RenderJSON(w, payload)
	case FormatAuto:
		return errors.New("render: unresolved format \"auto\"; call Resolve first")
	}
	return fmt.Errorf("render: unknown format %q", string(format))
}
