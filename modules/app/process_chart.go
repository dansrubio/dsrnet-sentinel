// modules/app/process_chart.go
// Groups processes by name and computes the slices of the process donut chart.
// Used by sections.go; depends on modules/domain and the standard library.
package main

import (
	"slices"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// maxProcessSlices is how many named groups the donut shows before grouping
// the remaining value into a single neutral "others" slice.
const maxProcessSlices = 8

// processMetric selects which resource the process chart aggregates.
type processMetric int

const (
	processMetricRAM processMetric = iota
	processMetricCPU
	processMetricNet
	processMetricDisk
)

// processMetricChoices is the display order of the metric selector.
var processMetricChoices = []processMetric{
	processMetricRAM, processMetricCPU, processMetricNet, processMetricDisk,
}

// processMetricValue returns the value of p for metric.
func processMetricValue(p domain.Process, metric processMetric) float64 {
	switch metric {
	case processMetricCPU:
		return p.CPUPercent
	case processMetricNet:
		return float64(p.NetBytes)
	case processMetricDisk:
		return float64(p.DiskBytes)
	default:
		return float64(p.RSSBytes)
	}
}

// processSlice is one slice of the process donut chart. Other marks the
// aggregated bucket for processes beyond the top names.
type processSlice struct {
	Name  string
	Other bool
	Value float64
	Share float64 // percentage of the total metric, 0..100
}

// processChartData sums the selected metric by process name, keeps the largest
// max groups and folds the rest into an "others" slice. It returns the slices
// in descending value order and the total value of every counted process.
func processChartData(procs []domain.Process, metric processMetric, max int) ([]processSlice, float64) {
	if max <= 0 {
		max = maxProcessSlices
	}
	byName := make(map[string]float64)
	var total float64
	for _, p := range procs {
		v := processMetricValue(p, metric)
		if v <= 0 {
			continue
		}
		name := p.Name
		if name == "" {
			name = "?"
		}
		byName[name] += v
		total += v
	}
	if total <= 0 {
		return nil, 0
	}
	groups := make([]processSlice, 0, len(byName))
	for name, value := range byName {
		groups = append(groups, processSlice{Name: name, Value: value})
	}
	slices.SortFunc(groups, func(a, b processSlice) int {
		if a.Value != b.Value {
			if a.Value > b.Value {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(groups) > max {
		var rest float64
		for _, g := range groups[max:] {
			rest += g.Value
		}
		top := append([]processSlice(nil), groups[:max]...)
		top = append(top, processSlice{Other: true, Value: rest})
		groups = top
	}
	for i := range groups {
		groups[i].Share = groups[i].Value * 100 / total
	}
	return groups, total
}

// formatProcessMetric renders a chart value in the unit of its metric.
func formatProcessMetric(l lang, metric processMetric, value float64) string {
	switch metric {
	case processMetricCPU:
		return l.decimal(value) + " %"
	default:
		return dashboard.FormatBytes(uint64(value))
	}
}

// processMetricLabel translates the short name of a process chart metric.
func (a *app) processMetricLabel(metric processMetric) string {
	switch metric {
	case processMetricCPU:
		return a.tr("processes.metricCPU")
	case processMetricNet:
		return a.tr("processes.metricNet")
	case processMetricDisk:
		return a.tr("processes.metricDisk")
	default:
		return a.tr("processes.metricRAM")
	}
}
