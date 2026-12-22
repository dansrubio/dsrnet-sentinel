// modules/platform/capture_linux_test.go
// Tests for packet-capture error mapping and cancellation without raw sockets.
// Depends only on the standard library; needs no privileges or network access.
//go:build linux

package platform

import (
	"context"
	"errors"
	"syscall"
	"testing"
)

func TestCaptureOpenError(t *testing.T) {
	if err := captureOpenError("eth0", syscall.EPERM); !errors.Is(err, ErrCapturePermission) {
		t.Errorf("EPERM mapping = %v, want ErrCapturePermission", err)
	}
	if err := captureOpenError("eth0", syscall.EACCES); !errors.Is(err, ErrCapturePermission) {
		t.Errorf("EACCES mapping = %v, want ErrCapturePermission", err)
	}
	if err := captureOpenError("eth0", syscall.ENODEV); errors.Is(err, ErrCapturePermission) {
		t.Errorf("ENODEV should not map to permission: %v", err)
	}
}

func TestOpenCaptureInvalid(t *testing.T) {
	if _, err := OpenCapture(""); err == nil {
		t.Error("empty interface: expected error")
	}
	if _, err := OpenCapture("no-such-interface-xyz"); err == nil {
		t.Error("unknown interface: expected error")
	}
}

func TestCaptureReadCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Capture{fd: -1, iface: "eth0"}
	if _, _, err := c.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Read canceled = %v, want context.Canceled", err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("Close on closed capture = %v", err)
	}
}

func TestHtons(t *testing.T) {
	if got := htons(0x0003); got != 0x0300 {
		t.Errorf("htons(3) = %#x, want 0x0300", got)
	}
}
