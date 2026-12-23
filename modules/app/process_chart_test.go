// modules/app/process_chart_test.go
// Tests for grouping processes and computing the metric donut slices.
// Depends on modules/domain and the standard library; no GTK widget is used.
package main

import (
	"math"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestProcessChartDataEmpty(t *testing.T) {
	if slices, total := processChartData(nil, processMetricRAM, 4); slices != nil || total != 0 {
		t.Errorf("nil processes = %v, %v; want nil, 0", slices, total)
	}
	procs := []domain.Process{{Name: "idle", RSSBytes: 0}, {Name: "zero", RSSBytes: 0}}
	if slices, total := processChartData(procs, processMetricRAM, 4); slices != nil || total != 0 {
		t.Errorf("zero RSS = %v, %v; want nil, 0", slices, total)
	}
}

func TestProcessChartDataGroupsAndSorts(t *testing.T) {
	procs := []domain.Process{
		{Name: "firefox", RSSBytes: 300},
		{Name: "kernel", RSSBytes: 100},
		{Name: "firefox", RSSBytes: 200},
		{Name: "small", RSSBytes: 100},
		{Name: "tiny", RSSBytes: 0},
	}
	got, total := processChartData(procs, processMetricRAM, 8)
	if total != 700 {
		t.Fatalf("total = %v, want 700", total)
	}
	want := []processSlice{
		{Name: "firefox", Value: 500, Share: 500.0 / 700 * 100},
		{Name: "kernel", Value: 100, Share: 100.0 / 700 * 100},
		{Name: "small", Value: 100, Share: 100.0 / 700 * 100},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d slices, want %d: %+v", len(got), len(want), got)
	}
	var sum float64
	for i, w := range want {
		g := got[i]
		if g.Name != w.Name || g.Value != w.Value || g.Other {
			t.Errorf("slice %d = %+v, want %+v", i, g, w)
		}
		if math.Abs(g.Share-w.Share) > 1e-9 {
			t.Errorf("slice %d share = %v, want %v", i, g.Share, w.Share)
		}
		sum += g.Share
	}
	if math.Abs(sum-100) > 1e-9 {
		t.Errorf("shares sum to %v, want 100", sum)
	}
}

func TestProcessChartDataOthers(t *testing.T) {
	procs := []domain.Process{
		{Name: "a", RSSBytes: 50},
		{Name: "b", RSSBytes: 40},
		{Name: "c", RSSBytes: 30},
		{Name: "d", RSSBytes: 20},
		{Name: "e", RSSBytes: 10},
	}
	got, total := processChartData(procs, processMetricRAM, 2)
	if total != 150 {
		t.Fatalf("total = %v, want 150", total)
	}
	if len(got) != 3 {
		t.Fatalf("got %d slices, want 3: %+v", len(got), got)
	}
	if got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("top slices = %+v, want a then b", got[:2])
	}
	other := got[2]
	if !other.Other || other.Name != "" || other.Value != 60 {
		t.Errorf("others slice = %+v, want Other with 60 bytes", other)
	}
	if math.Abs(other.Share-40) > 1e-9 {
		t.Errorf("others share = %v, want 40", other.Share)
	}
}

func TestProcessChartDataDefaultMax(t *testing.T) {
	procs := make([]domain.Process, 0, maxProcessSlices+3)
	for i := 0; i < maxProcessSlices+3; i++ {
		procs = append(procs, domain.Process{
			Name:     string(rune('a' + i)),
			RSSBytes: uint64((maxProcessSlices + 3 - i) * 10),
		})
	}
	got, _ := processChartData(procs, processMetricRAM, 0)
	if len(got) != maxProcessSlices+1 {
		t.Fatalf("got %d slices, want %d", len(got), maxProcessSlices+1)
	}
	if !got[len(got)-1].Other {
		t.Errorf("last slice is not the others bucket: %+v", got[len(got)-1])
	}
}

func TestProcessChartDataUnnamed(t *testing.T) {
	got, _ := processChartData([]domain.Process{{Name: "", RSSBytes: 10}}, processMetricRAM, 4)
	if len(got) != 1 || got[0].Name != "?" || got[0].Share != 100 {
		t.Errorf("unnamed process = %+v, want one slice named ? at 100%%", got)
	}
}

func TestProcessChartDataMetrics(t *testing.T) {
	procs := []domain.Process{
		{Name: "browser", CPUPercent: 25, NetBytes: 1024, DiskBytes: 64, RSSBytes: 10},
		{Name: "browser", CPUPercent: 35, NetBytes: 2048, DiskBytes: 32, RSSBytes: 10},
		{Name: "sync", CPUPercent: 10, NetBytes: 512, DiskBytes: 128, RSSBytes: 20},
	}
	cases := []struct {
		metric processMetric
		first  string
		value  float64
		total  float64
	}{
		{processMetricCPU, "browser", 60, 70},
		{processMetricNet, "browser", 3072, 3584},
		{processMetricDisk, "sync", 128, 224},
	}
	for _, c := range cases {
		got, total := processChartData(procs, c.metric, 4)
		if len(got) != 2 || got[0].Name != c.first || got[0].Value != c.value {
			t.Errorf("metric %d slices = %+v, want first %s with %v", c.metric, got, c.first, c.value)
		}
		if total != c.total {
			t.Errorf("metric %d total = %v, want %v", c.metric, total, c.total)
		}
	}
}
