// modules/app/interact_test.go
// Pure tests for search filters, process sorting, protocol slices and donut hit testing.
// Runs without GTK widgets; depends on modules/domain, modules/packets and gtkui geometry.
package main

import (
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
)

func TestMatchesQuery(t *testing.T) {
	if !matchesQuery("", "anything") {
		t.Fatal("empty query must match")
	}
	if !matchesQuery("  tcp   443 ", "TCP 192.168.1.5:443", "ESTABLISHED") {
		t.Fatal("terms must match across parts ignoring case")
	}
	if matchesQuery("tcp 80", "TCP 192.168.1.5:443") {
		t.Fatal("every term must match")
	}
}

func TestFilterItems(t *testing.T) {
	items := []listItem{
		{Title: "Firefox", Detail: "PID 10 · 2 threads"},
		{Title: "sshd", Detail: "PID 20 · listening"},
		{Title: "curl", Detail: "PID 30"},
	}
	if got := filterItems(items, "  "); len(got) != 3 {
		t.Fatalf("empty query kept %d items", len(got))
	}
	got := filterItems(items, "PID 20")
	if len(got) != 1 || got[0].Title != "sshd" {
		t.Fatalf("filter got %+v", got)
	}
	if got := filterItems(items, "missing"); len(got) != 0 {
		t.Fatalf("expected no matches, got %+v", got)
	}
}

func TestSortProcesses(t *testing.T) {
	procs := []domain.Process{
		{PID: 1, Name: "zeta", RSSBytes: 10, CPUTime: time.Second},
		{PID: 2, Name: "alpha", RSSBytes: 30, CPUTime: 2 * time.Second},
		{PID: 3, Name: "beta", RSSBytes: 20, CPUTime: 5 * time.Second},
		{PID: 4, Name: "Alpha", RSSBytes: 15, CPUTime: 3 * time.Second},
	}
	byMem := sortProcesses(procs, processSortMemory)
	if byMem[0].PID != 2 || byMem[1].PID != 3 || byMem[2].PID != 4 || byMem[3].PID != 1 {
		t.Fatalf("memory order wrong: %+v", byMem)
	}
	byCPU := sortProcesses(procs, processSortCPU)
	if byCPU[0].PID != 3 || byCPU[1].PID != 4 || byCPU[2].PID != 2 || byCPU[3].PID != 1 {
		t.Fatalf("cpu order wrong: %+v", byCPU)
	}
	byName := sortProcesses(procs, processSortName)
	if byName[0].PID != 4 || byName[1].PID != 2 || byName[2].PID != 3 || byName[3].PID != 1 {
		t.Fatalf("name order wrong: %+v", byName)
	}
	if procs[0].PID != 1 {
		t.Fatal("sortProcesses modified its input")
	}
}

func TestProtocolChartData(t *testing.T) {
	if slices, total := protocolChartData(nil, 0); len(slices) != 0 || total != 0 {
		t.Fatalf("empty protocols: %+v %d", slices, total)
	}
	stats := []packets.ProtocolStat{
		{Protocol: "TCP", Packets: 5, Bytes: 500},
		{Protocol: "UDP", Packets: 3, Bytes: 300},
		{Protocol: "ICMP", Packets: 2, Bytes: 100},
		{Protocol: "ZERO", Packets: 9, Bytes: 0},
	}
	slices, total := protocolChartData(stats, 2)
	if total != 900 || len(slices) != 3 {
		t.Fatalf("slices=%+v total=%d", slices, total)
	}
	if slices[0].Name != "TCP" || slices[0].Share < 55.5 || slices[0].Share > 55.6 {
		t.Fatalf("first slice = %+v", slices[0])
	}
	if !slices[2].Other || slices[2].Bytes != 100 || slices[2].Packets != 2 {
		t.Fatalf("other slice = %+v", slices[2])
	}
	if slices[2].Name != "?" {
		t.Fatalf("other name = %q", slices[2].Name)
	}
	var sum float64
	for _, s := range slices {
		sum += s.Share
	}
	if sum < 99.9 || sum > 100.1 {
		t.Fatalf("shares sum to %f", sum)
	}
	defaulted, _ := protocolChartData(stats, 0)
	if len(defaulted) != 3 {
		t.Fatalf("default max should keep all 3 protocols, got %d", len(defaulted))
	}
}

func TestClockLabel(t *testing.T) {
	if got := clockLabel(time.Time{}); got != "" {
		t.Fatalf("zero time = %q", got)
	}
	ts := time.Date(2026, 12, 22, 9, 5, 7, 0, time.UTC)
	if got := clockLabel(ts); got != "09:05:07" {
		t.Fatalf("clock = %q", got)
	}
}

func TestDonutSliceAt(t *testing.T) {
	vals := []float64{50, 30, 20}
	// Chart is 200x200, so centre is (100,100). Point right of centre is at
	// angle 0, which is 90 degrees into the ring (first 180-degree slice is 0..50).
	hit := gtkui.DonutSliceAt(100+80, 100, 200, 200, vals)
	if hit != 0 {
		t.Fatalf("expected first slice, got %d", hit)
	}
	// Directly below the centre (angle 180°) falls in the 50..80 slice.
	if hit := gtkui.DonutSliceAt(100, 100+80, 200, 200, vals); hit != 1 {
		t.Fatalf("expected second slice, got %d", hit)
	}
	// Up and to the left (around 85% of the circle) falls in the 80..100 slice.
	if hit := gtkui.DonutSliceAt(35, 53, 200, 200, vals); hit != 2 {
		t.Fatalf("expected third slice, got %d", hit)
	}
	// Centre and far outside are not on the ring.
	if hit := gtkui.DonutSliceAt(100, 100, 200, 200, vals); hit != -1 {
		t.Fatalf("centre should miss, got %d", hit)
	}
	if hit := gtkui.DonutSliceAt(5, 5, 200, 200, vals); hit != -1 {
		t.Fatalf("corner should miss, got %d", hit)
	}
	if hit := gtkui.DonutSliceAt(180, 100, 200, 200, nil); hit != -1 {
		t.Fatalf("no values should miss, got %d", hit)
	}
	// Zero-valued slices are skipped.
	hit = gtkui.DonutSliceAt(24, 75, 200, 200, []float64{60, 0, 40})
	if hit != 2 {
		t.Fatalf("expected second positive value index, got %d", hit)
	}
}
