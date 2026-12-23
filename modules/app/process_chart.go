// modules/app/process_chart.go
// Groups processes by name and computes the slices of the memory donut chart.
// Used by sections.go; depends on modules/domain and the standard library.
package main

import (
	"slices"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// maxProcessSlices is how many named groups the donut shows before grouping
// the remaining memory into a single neutral "others" slice.
const maxProcessSlices = 8

// processSlice is one slice of the memory donut chart. Other marks the
// aggregated bucket for processes beyond the top names.
type processSlice struct {
	Name  string
	Other bool
	RSS   uint64
	Share float64 // percentage of the total resident memory, 0..100
}

// processChartData sums resident memory by process name, keeps the largest
// max groups and folds the rest into an "others" slice. It returns the slices
// in descending memory order and the total memory of every counted process.
func processChartData(procs []domain.Process, max int) ([]processSlice, uint64) {
	if max <= 0 {
		max = maxProcessSlices
	}
	byName := make(map[string]uint64)
	var total uint64
	for _, p := range procs {
		if p.RSSBytes == 0 {
			continue
		}
		name := p.Name
		if name == "" {
			name = "?"
		}
		byName[name] += p.RSSBytes
		total += p.RSSBytes
	}
	if total == 0 {
		return nil, 0
	}
	groups := make([]processSlice, 0, len(byName))
	for name, rss := range byName {
		groups = append(groups, processSlice{Name: name, RSS: rss})
	}
	slices.SortFunc(groups, func(a, b processSlice) int {
		if a.RSS != b.RSS {
			if a.RSS > b.RSS {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(groups) > max {
		var rest uint64
		for _, g := range groups[max:] {
			rest += g.RSS
		}
		top := append([]processSlice(nil), groups[:max]...)
		top = append(top, processSlice{Other: true, RSS: rest})
		groups = top
	}
	for i := range groups {
		groups[i].Share = float64(groups[i].RSS) * 100 / float64(total)
	}
	return groups, total
}
