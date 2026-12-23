// modules/app/process_usage_test.go
// Tests for per-process CPU delta and network byte merging.
// Depends on modules/domain and the standard library; no system read is done.
package main

import (
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestApplyProcessUsage(t *testing.T) {
	prev := map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 3: time.Second}
	procs := []domain.Process{
		{PID: 1, CPUTime: 1500 * time.Millisecond},
		{PID: 2, CPUTime: 1500 * time.Millisecond},
		{PID: 3, CPUTime: 3 * time.Second},
		{PID: 4, CPUTime: 4 * time.Second},
	}
	got := applyProcessUsage(procs, prev, 2*time.Second)
	if got[0].CPUPercent != 25 {
		t.Errorf("PID 1 cpu = %v, want 25", got[0].CPUPercent)
	}
	if got[1].CPUPercent != 0 || got[2].CPUPercent != 100 {
		t.Errorf("backwards or full cpu = %v, %v; want 0, 100", got[1].CPUPercent, got[2].CPUPercent)
	}
	if got[3].CPUPercent != 0 {
		t.Errorf("first-seen PID 4 cpu = %v, want 0", got[3].CPUPercent)
	}
	if procs[0].CPUPercent != 0 {
		t.Error("applyProcessUsage modified its input")
	}
	if zero := applyProcessUsage(procs, prev, 0); zero[0].CPUPercent != 0 {
		t.Errorf("zero elapsed cpu = %v, want 0", zero[0].CPUPercent)
	}
}

func TestApplyProcessNetwork(t *testing.T) {
	procs := []domain.Process{{PID: 10}, {PID: 20}}
	got := applyProcessNetwork(procs, map[int]uint64{10: 4096})
	if got[0].NetBytes != 4096 || got[1].NetBytes != 0 {
		t.Errorf("network bytes = %+v", got)
	}
	if procs[0].NetBytes != 0 {
		t.Error("applyProcessNetwork modified its input")
	}
	if none := applyProcessNetwork(procs, nil); none[0].NetBytes != 0 {
		t.Errorf("nil network map = %+v", none)
	}
}

func TestProcessCPUStates(t *testing.T) {
	got := processCPUStates([]domain.Process{{PID: 7, CPUTime: 3 * time.Second}, {PID: 8}})
	if len(got) != 2 || got[7] != 3*time.Second || got[8] != 0 {
		t.Errorf("states = %+v", got)
	}
}
