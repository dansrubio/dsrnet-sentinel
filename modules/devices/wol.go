// modules/devices/wol.go
// Wake-on-LAN magic packet building, MAC parsing and UDP sending.
// Used by the wol CLI command; depends only on the standard library.

// Package devices discovers devices on the LAN and wakes them up.
package devices

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"
)

// Default broadcast address and port of Wake-on-LAN packets.
const (
	defaultBroadcast = "255.255.255.255"
	defaultWoLPort   = 9
	wolSendTimeout   = 2 * time.Second
)

// ParseMAC parses a MAC address in colon, dash or bare 12-hex form and
// returns its 6 bytes. Every error has the form invalid MAC: "<input>".
func ParseMAC(s string) (net.HardwareAddr, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) == 12 {
		if raw, err := hex.DecodeString(trimmed); err == nil && len(raw) == 6 {
			return net.HardwareAddr(raw), nil
		}
	}
	hw, err := net.ParseMAC(trimmed)
	if err != nil || len(hw) != 6 {
		return nil, fmt.Errorf("invalid MAC: %q", s)
	}
	return hw, nil
}

// MagicPacket builds the 102-byte Wake-on-LAN magic packet for mac:
// six 0xFF bytes followed by the MAC repeated 16 times.
func MagicPacket(mac net.HardwareAddr) ([]byte, error) {
	if len(mac) != 6 {
		return nil, fmt.Errorf("invalid MAC: %q", mac.String())
	}
	packet := make([]byte, 0, 102)
	for i := 0; i < 6; i++ {
		packet = append(packet, 0xFF)
	}
	for i := 0; i < 16; i++ {
		packet = append(packet, mac...)
	}
	return packet, nil
}

// SendWoL sends the magic packet for mac to broadcast:port over UDP.
// An empty broadcast means 255.255.255.255 and a port <= 0 means 9.
func SendWoL(ctx context.Context, mac net.HardwareAddr, broadcast string, port int) error {
	if broadcast == "" {
		broadcast = defaultBroadcast
	}
	if port <= 0 {
		port = defaultWoLPort
	}
	ip := net.ParseIP(broadcast)
	if ip == nil {
		return fmt.Errorf("invalid broadcast address %q", broadcast)
	}
	packet, err := MagicPacket(mac)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(wolSendTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok {
		deadline = ctxDeadline
	}
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip, Port: port})
	if err != nil {
		return fmt.Errorf("send wake-on-lan packet: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("send wake-on-lan packet: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("send wake-on-lan packet: %w", err)
	}
	n, err := conn.Write(packet)
	if err != nil {
		return fmt.Errorf("send wake-on-lan packet: %w", err)
	}
	if n != len(packet) {
		return fmt.Errorf("send wake-on-lan packet: wrote %d of %d bytes", n, len(packet))
	}
	return nil
}
