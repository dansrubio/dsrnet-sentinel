// modules/app/interact.go
// Pure helpers behind search filters, process sorting and protocol chart slices.
// Used by sections.go, traffic.go and capture.go; depends on modules/domain and modules/packets.
package main

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
)

// maxProtocolSlices is how many protocols the traffic donut shows before
// grouping the remaining bytes into a single neutral slice.
const maxProtocolSlices = 8

// listItem is a title/detail pair filtered by the page search entries.
type listItem struct {
	Title  string
	Detail string
}

// matchesQuery reports whether every whitespace-separated term of query
// appears (case-insensitively) in the joined parts. An empty query matches
// everything.
func matchesQuery(query string, parts ...string) bool {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join(parts, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

// filterItems keeps the items matching query.
func filterItems(items []listItem, query string) []listItem {
	if strings.TrimSpace(query) == "" {
		return items
	}
	out := make([]listItem, 0, len(items))
	for _, item := range items {
		if matchesQuery(query, item.Title, item.Detail) {
			out = append(out, item)
		}
	}
	return out
}

// processSortMode selects the order of the process list.
type processSortMode int

const (
	processSortMemory processSortMode = iota
	processSortCPU
	processSortNet
	processSortDisk
	processSortName
)

// processSortChoices is the dropdown order of the process sort selector.
var processSortChoices = []processSortMode{
	processSortMemory, processSortCPU, processSortNet, processSortDisk, processSortName,
}

// sortProcesses returns a sorted copy of procs. Memory and CPU time sort
// descending; names sort case-insensitively ascending.
func sortProcesses(procs []domain.Process, mode processSortMode) []domain.Process {
	out := append([]domain.Process(nil), procs...)
	slices.SortFunc(out, func(a, b domain.Process) int {
		switch mode {
		case processSortCPU:
			if c := cmp.Compare(b.CPUPercent, a.CPUPercent); c != 0 {
				return c
			}
			if c := cmp.Compare(b.CPUTime, a.CPUTime); c != 0 {
				return c
			}
			if c := cmp.Compare(b.RSSBytes, a.RSSBytes); c != 0 {
				return c
			}
		case processSortNet:
			if c := cmp.Compare(b.NetBytes, a.NetBytes); c != 0 {
				return c
			}
			if c := cmp.Compare(b.RSSBytes, a.RSSBytes); c != 0 {
				return c
			}
		case processSortDisk:
			if c := cmp.Compare(b.DiskBytes, a.DiskBytes); c != 0 {
				return c
			}
			if c := cmp.Compare(b.RSSBytes, a.RSSBytes); c != 0 {
				return c
			}
		case processSortName:
			if c := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
				return c
			}
			if c := cmp.Compare(a.Name, b.Name); c != 0 {
				return c
			}
		default:
			if c := cmp.Compare(b.RSSBytes, a.RSSBytes); c != 0 {
				return c
			}
			if c := cmp.Compare(b.CPUTime, a.CPUTime); c != 0 {
				return c
			}
		}
		if c := cmp.Compare(a.PID, b.PID); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

// protocolSlice is one slice of the protocol traffic donut chart.
type protocolSlice struct {
	Name    string
	Packets uint64
	Bytes   uint64
	Share   float64 // percentage of the captured bytes, 0..100
	Other   bool
}

// protocolChartData folds protocol statistics into at most max named slices
// plus an "others" bucket, ordered by bytes descending. Share is relative to
// the total captured bytes.
func protocolChartData(stats []packets.ProtocolStat, max int) ([]protocolSlice, uint64) {
	if max <= 0 {
		max = maxProtocolSlices
	}
	type acc struct {
		name    string
		packets uint64
		bytes   uint64
	}
	var totalBytes uint64
	groups := make([]acc, 0, len(stats))
	for _, st := range stats {
		if st.Bytes == 0 {
			continue
		}
		totalBytes += st.Bytes
		groups = append(groups, acc{name: st.Protocol, packets: uint64(st.Packets), bytes: st.Bytes})
	}
	if totalBytes == 0 {
		return nil, 0
	}
	// packets.Summarize already sorts by bytes, but keep the helper independent.
	slices.SortFunc(groups, func(a, b acc) int {
		if c := cmp.Compare(b.bytes, a.bytes); c != 0 {
			return c
		}
		return cmp.Compare(a.name, b.name)
	})
	var other acc
	other.name = "?"
	otherOther := false
	if len(groups) > max {
		for _, g := range groups[max:] {
			other.packets += g.packets
			other.bytes += g.bytes
		}
		groups = groups[:max]
		otherOther = true
	}
	out := make([]protocolSlice, 0, len(groups)+1)
	for _, g := range groups {
		out = append(out, protocolSlice{
			Name:    g.name,
			Packets: g.packets,
			Bytes:   g.bytes,
			Share:   float64(g.bytes) * 100 / float64(totalBytes),
		})
	}
	if otherOther {
		out = append(out, protocolSlice{
			Name:    other.name,
			Packets: other.packets,
			Bytes:   other.bytes,
			Share:   float64(other.bytes) * 100 / float64(totalBytes),
			Other:   true,
		})
	}
	return out, totalBytes
}

// clockLabel formats a sample timestamp for chart callouts.
func clockLabel(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("15:04:05")
}
