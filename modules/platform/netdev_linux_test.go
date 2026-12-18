// modules/platform/netdev_linux_test.go
// Tests for ProcNetDevReader against fixture files, never the real /proc.
// Run by developers and CI on Linux; depends on modules/platform and modules/domain.

//go:build linux

package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestProcNetDevReaderFixture(t *testing.T) {
	r := NewProcNetDevReaderFromFile(filepath.Join("testdata", "proc_net_dev"))
	got, err := r.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]domain.Counters{
		"lo":      {RxBytes: 5000, TxBytes: 5000},
		"eth0":    {RxBytes: 123456789, TxBytes: 987654321},
		"wlp3s0":  {RxBytes: 42000000, TxBytes: 1500000},
		"docker0": {RxBytes: 0, TxBytes: 648},
	}
	if len(got) != len(want) {
		t.Errorf("got %d interfaces, want %d: %v", len(got), len(want), got)
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s = %+v, want %+v", name, got[name], w)
		}
	}
}

func TestProcNetDevReaderErrors(t *testing.T) {
	header := "Inter-|   Receive\n face |bytes\n"
	tests := map[string]string{
		"no colon":       header + "eth0 1 2 3\n",
		"few columns":    header + "eth0: 1 2 3\n",
		"bad rx":         header + "eth0: x 1 0 0 0 0 0 0 1 1 0 0 0 0 0 0\n",
		"bad tx":         header + "eth0: 1 1 0 0 0 0 0 0 y 1 0 0 0 0 0 0\n",
		"negative bytes": header + "eth0: -1 1 0 0 0 0 0 0 1 1 0 0 0 0 0 0\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "net_dev")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewProcNetDevReaderFromFile(path).Read(context.Background()); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestProcNetDevReaderMissingFile(t *testing.T) {
	r := NewProcNetDevReaderFromFile(filepath.Join(t.TempDir(), "missing"))
	if _, err := r.Read(context.Background()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want os.ErrNotExist", err)
	}
}

func TestProcNetDevReaderCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := NewProcNetDevReaderFromFile(filepath.Join("testdata", "proc_net_dev"))
	if _, err := r.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
