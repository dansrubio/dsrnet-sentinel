// modules/platform/capture_linux.go
// Raw Ethernet packet capture on Linux through an AF_PACKET socket.
// Used by modules/app (Packet Analyzer); depends on modules/platform/capture.go and the standard library.
//go:build linux

package platform

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"
)

const (
	captureReadTimeout = 250 * time.Millisecond
	captureBufferSize  = 128 * 1024
)

// Capture is an open AF_PACKET socket bound to one interface.
type Capture struct {
	fd    int
	iface string
	buf   []byte
}

// OpenCapture opens a raw capture socket on iface. It requires root or the
// CAP_NET_RAW capability; without them it returns ErrCapturePermission.
func OpenCapture(iface string) (*Capture, error) {
	if iface == "" {
		return nil, errors.New("capture: interface name is required")
	}
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, fmt.Errorf("capture: interface %q: %w", iface, err)
	}
	proto := htons(syscall.ETH_P_ALL)
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, int(proto))
	if err != nil {
		return nil, captureOpenError(iface, err)
	}
	sa := &syscall.SockaddrLinklayer{Protocol: proto, Ifindex: ifi.Index}
	if err := syscall.Bind(fd, sa); err != nil {
		_ = syscall.Close(fd)
		return nil, captureOpenError(iface, err)
	}
	tv := syscall.Timeval{Usec: int64(captureReadTimeout / time.Microsecond)}
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv); err != nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("capture: set timeout on %q: %w", iface, err)
	}
	return &Capture{fd: fd, iface: iface, buf: make([]byte, captureBufferSize)}, nil
}

// captureOpenError translates permission failures to ErrCapturePermission so
// the GUI can explain how to grant CAP_NET_RAW.
func captureOpenError(iface string, err error) error {
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		return fmt.Errorf("%w: %s: %v", ErrCapturePermission, iface, err)
	}
	return fmt.Errorf("capture: open %q: %w", iface, err)
}

// htons converts a 16-bit value to network byte order.
func htons(v uint16) uint16 { return v<<8 | v>>8 }

// Read waits up to captureReadTimeout for one frame. It returns
// ErrCaptureTimeout when none arrived and ctx.Err() when canceled.
func (c *Capture) Read(ctx context.Context) ([]byte, time.Time, error) {
	if err := ctx.Err(); err != nil {
		return nil, time.Time{}, fmt.Errorf("capture: %w", err)
	}
	n, _, err := syscall.Recvfrom(c.fd, c.buf, 0)
	if err != nil {
		if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, time.Time{}, fmt.Errorf("capture: %w", ctxErr)
			}
			return nil, time.Time{}, ErrCaptureTimeout
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, time.Time{}, fmt.Errorf("capture: %w", ctxErr)
		}
		return nil, time.Time{}, fmt.Errorf("capture: read %q: %w", c.iface, err)
	}
	data := append([]byte(nil), c.buf[:n]...)
	return data, time.Now().UTC(), nil
}

// Close releases the socket. It is safe to call more than once.
func (c *Capture) Close() error {
	if c.fd < 0 {
		return nil
	}
	fd := c.fd
	c.fd = -1
	if err := syscall.Close(fd); err != nil {
		return fmt.Errorf("capture: close: %w", err)
	}
	return nil
}
