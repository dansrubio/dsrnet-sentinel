// modules/report/json.go
// JSON exporter of a Report.
// Used by the sentinel CLI (report --output json); depends on the standard library and report.go only.

package report

import (
	"encoding/json"
	"fmt"
	"io"
)

// WriteJSON writes r as indented JSON followed by a newline. The field names
// are the snake_case tags of the Report types; times are RFC 3339 in UTC, and
// "<" and "&" are not escaped.
func WriteJSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil { // Encode adds the newline
		return fmt.Errorf("report: write json: %w", err)
	}
	return nil
}
