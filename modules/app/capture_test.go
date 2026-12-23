// modules/app/capture_test.go
// Tests for the pure PCAP helpers of the Packet Analyzer (no GTK window needed).
// Depends on modules/packets and the standard library.
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
)

func TestDefaultPCAPPath(t *testing.T) {
	if got := defaultPCAPPath(""); got != "capture.pcap" {
		t.Errorf("defaultPCAPPath(\"\") = %q", got)
	}
	if got, want := defaultPCAPPath("/data/app"), filepath.Join("/data/app", "captures", "capture.pcap"); got != want {
		t.Errorf("defaultPCAPPath = %q, want %q", got, want)
	}
}

func TestSaveLoadPCAPFile(t *testing.T) {
	at := time.Date(2026, 12, 21, 10, 11, 12, 345000000, time.UTC)
	frames := []packets.Frame{
		{Time: at, Interface: "enp1s0", Data: []byte{1, 2, 3, 4, 5, 6}, OriginalLength: 60},
		{Time: at.Add(time.Second), Interface: "enp1s0", Data: []byte{9, 8, 7}, OriginalLength: 64},
	}
	path := filepath.Join(t.TempDir(), "nested", "capture.pcap")
	if err := savePCAPFile(path, frames); err != nil {
		t.Fatalf("savePCAPFile: %v", err)
	}
	got, total, err := loadPCAPFile(path)
	if err != nil {
		t.Fatalf("loadPCAPFile: %v", err)
	}
	if total != len(frames) {
		t.Fatalf("loaded total = %d, want %d", total, len(frames))
	}
	if len(got) != len(frames) {
		t.Fatalf("loaded %d frames, want %d", len(got), len(frames))
	}
	for i := range frames {
		if !got[i].Time.Equal(frames[i].Time) || got[i].OriginalLength != frames[i].OriginalLength {
			t.Errorf("frame %d metadata = %+v, want %+v", i, got[i], frames[i])
		}
		if string(got[i].Data) != string(frames[i].Data) {
			t.Errorf("frame %d data = %v, want %v", i, got[i].Data, frames[i].Data)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat saved file: %v", err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Errorf("saved capture permissions = %o, want private", perm)
	}
}

func TestLoadPCAPFileKeepsNewestFrames(t *testing.T) {
	base := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	const extra = 25
	frames := make([]packets.Frame, maxCaptureFrames+extra)
	for i := range frames {
		frames[i] = packets.Frame{
			Time:           base.Add(time.Duration(i) * time.Second),
			Data:           []byte{byte(i), byte(i >> 8)},
			OriginalLength: 60,
		}
	}
	path := filepath.Join(t.TempDir(), "capture.pcap")
	if err := savePCAPFile(path, frames); err != nil {
		t.Fatalf("savePCAPFile: %v", err)
	}
	got, total, err := loadPCAPFile(path)
	if err != nil {
		t.Fatalf("loadPCAPFile: %v", err)
	}
	if total != len(frames) {
		t.Fatalf("total = %d, want %d", total, len(frames))
	}
	if len(got) != maxCaptureFrames {
		t.Fatalf("kept %d frames, want %d", len(got), maxCaptureFrames)
	}
	if !got[0].Time.Equal(frames[extra].Time) {
		t.Errorf("first kept frame time = %v, want %v", got[0].Time, frames[extra].Time)
	}
	last := frames[len(frames)-1]
	if !got[len(got)-1].Time.Equal(last.Time) || string(got[len(got)-1].Data) != string(last.Data) {
		t.Errorf("last kept frame = %+v, want %+v", got[len(got)-1], last)
	}
}

func TestSavePCAPFileErrors(t *testing.T) {
	if err := savePCAPFile(filepath.Join(t.TempDir(), "x.pcap"), nil); err == nil {
		t.Error("savePCAPFile with no frames succeeded, want error")
	}
	if _, _, err := loadPCAPFile(filepath.Join(t.TempDir(), "missing.pcap")); err == nil {
		t.Error("loadPCAPFile of missing file succeeded, want error")
	}
	bad := filepath.Join(t.TempDir(), "bad.pcap")
	if err := os.WriteFile(bad, []byte("not a pcap"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadPCAPFile(bad); err == nil {
		t.Error("loadPCAPFile of invalid file succeeded, want error")
	}
}
