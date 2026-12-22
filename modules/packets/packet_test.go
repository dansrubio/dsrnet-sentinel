// modules/packets/packet_test.go
// Tests for Ethernet, IPv4, IPv6, TCP, UDP, ICMP and ARP frame parsing.
// Depends only on the standard library; uses synthetic frames, no network access.
package packets

import (
	"encoding/binary"
	"testing"
	"time"
)

func ethernet(dst, src [6]byte, etherType uint16, payload []byte) []byte {
	frame := make([]byte, 14+len(payload))
	copy(frame[0:6], dst[:])
	copy(frame[6:12], src[:])
	binary.BigEndian.PutUint16(frame[12:14], etherType)
	copy(frame[14:], payload)
	return frame
}

func ipv4Packet(proto byte, src, dst [4]byte, payload []byte) []byte {
	h := make([]byte, 20+len(payload))
	h[0] = 0x45
	binary.BigEndian.PutUint16(h[2:4], uint16(len(h)))
	h[8] = 64
	h[9] = proto
	copy(h[12:16], src[:])
	copy(h[16:20], dst[:])
	copy(h[20:], payload)
	return h
}

func ipv6Packet(next byte, src, dst [16]byte, payload []byte) []byte {
	h := make([]byte, 40+len(payload))
	h[0] = 0x60
	binary.BigEndian.PutUint16(h[4:6], uint16(len(payload)))
	h[6] = next
	h[7] = 64
	copy(h[8:24], src[:])
	copy(h[24:40], dst[:])
	copy(h[40:], payload)
	return h
}

func tcpSegment(src, dst uint16, flags byte) []byte {
	s := make([]byte, 20)
	binary.BigEndian.PutUint16(s[0:2], src)
	binary.BigEndian.PutUint16(s[2:4], dst)
	s[12] = 5 << 4
	s[13] = flags
	return s
}

func TestParseIPv4TCP(t *testing.T) {
	macA := [6]byte{0x02, 0, 0, 0, 0, 1}
	macB := [6]byte{0x02, 0, 0, 0, 0, 2}
	seg := tcpSegment(443, 51000, 0x12) // SYN+ACK
	frame := ethernet(macB, macA, etherTypeIPv4, ipv4Packet(protoTCP, [4]byte{192, 168, 1, 2},
		[4]byte{93, 184, 216, 34}, seg))
	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	p := Parse(Frame{Time: at, Interface: "eth0", Data: frame})
	if p.Protocol != "TCP" || p.SrcIP != "192.168.1.2" || p.DstIP != "93.184.216.34" {
		t.Fatalf("unexpected packet: %+v", p)
	}
	if p.SrcPort != 443 || p.DstPort != 51000 || p.TCPFlags != "SYN,ACK" {
		t.Errorf("ports/flags = %d→%d %q", p.SrcPort, p.DstPort, p.TCPFlags)
	}
	if p.SrcMAC != "02:00:00:00:00:01" || p.DstMAC != "02:00:00:00:00:02" {
		t.Errorf("MACs = %s → %s", p.SrcMAC, p.DstMAC)
	}
	if p.Length != len(frame) || p.Time != at || p.Interface != "eth0" {
		t.Errorf("metadata = %+v", p)
	}
	if got := p.String(); got != "TCP [SYN,ACK] 192.168.1.2:443 → 93.184.216.34:51000 (54 bytes)" {
		t.Errorf("String() = %q", got)
	}
}

func TestParseIPv4UDPAndICMP(t *testing.T) {
	mac := [6]byte{1}
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 5353)
	binary.BigEndian.PutUint16(udp[2:4], 53)
	udpFrame := ethernet(mac, mac, etherTypeIPv4,
		ipv4Packet(protoUDP, [4]byte{10, 0, 0, 1}, [4]byte{10, 0, 0, 2}, udp))
	if p := Parse(Frame{Data: udpFrame}); p.Protocol != "UDP" || p.SrcPort != 5353 || p.DstPort != 53 {
		t.Errorf("UDP = %+v", p)
	}
	icmpFrame := ethernet(mac, mac, etherTypeIPv4,
		ipv4Packet(protoICMP, [4]byte{10, 0, 0, 1}, [4]byte{10, 0, 0, 2}, []byte{8, 0, 0, 0}))
	p := Parse(Frame{Data: icmpFrame})
	if p.Protocol != "ICMP" || !p.HasICMPType || p.ICMPType != 8 || p.ICMPCode != 0 {
		t.Errorf("ICMP = %+v", p)
	}
}

func TestParseIPv4FragmentAndUnknown(t *testing.T) {
	mac := [6]byte{1}
	ip := ipv4Packet(protoTCP, [4]byte{10, 0, 0, 1}, [4]byte{10, 0, 0, 2}, tcpSegment(1, 2, 0x02))
	binary.BigEndian.PutUint16(ip[6:8], 0x0010) // non-zero fragment offset
	p := Parse(Frame{Data: ethernet(mac, mac, etherTypeIPv4, ip)})
	if p.Protocol != "IPv4" || p.SrcPort != 0 || p.DstIP != "10.0.0.2" {
		t.Errorf("fragment = %+v", p)
	}
	other := Parse(Frame{Data: ethernet(mac, mac, 0x88cc, []byte{1, 2, 3})})
	if other.Protocol != "OTHER" || other.Length != 17 {
		t.Errorf("unknown = %+v", other)
	}
	short := Parse(Frame{Data: []byte{1, 2, 3}})
	if short.Protocol != "OTHER" || short.Length != 3 {
		t.Errorf("short = %+v", short)
	}
}

func TestParseIPv6UDPAndICMPv6(t *testing.T) {
	mac := [6]byte{1}
	src := [16]byte{0x20, 0x01, 0x0d, 0xb8}
	dst := [16]byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 40000)
	binary.BigEndian.PutUint16(udp[2:4], 443)
	p := Parse(Frame{Data: ethernet(mac, mac, etherTypeIPv6, ipv6Packet(protoUDP, src, dst, udp))})
	if p.Protocol != "UDP" || p.SrcIP != "2001:db8::" || p.DstIP != "2001:db8::1" {
		t.Errorf("IPv6 UDP = %+v", p)
	}
	if p.SrcPort != 40000 || p.DstPort != 443 {
		t.Errorf("IPv6 ports = %d→%d", p.SrcPort, p.DstPort)
	}
	icmp := []byte{128, 0, 0, 0}
	p = Parse(Frame{Data: ethernet(mac, mac, etherTypeIPv6, ipv6Packet(protoICMPv6, src, dst, icmp))})
	if p.Protocol != "ICMPv6" || !p.HasICMPType || p.ICMPType != 128 {
		t.Errorf("ICMPv6 = %+v", p)
	}
}

func TestParseIPv6ExtensionHeader(t *testing.T) {
	mac := [6]byte{1}
	src := [16]byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	dst := src
	ext := []byte{protoUDP, 0, 0, 0, 0, 0, 0, 0} // 8-byte Hop-by-Hop header
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 1234)
	binary.BigEndian.PutUint16(udp[2:4], 53)
	payload := append(ext, udp...)
	p := Parse(Frame{Data: ethernet(mac, mac, etherTypeIPv6, ipv6Packet(0, src, dst, payload))})
	if p.Protocol != "UDP" || p.SrcPort != 1234 || p.DstPort != 53 {
		t.Errorf("extension header = %+v", p)
	}
}

func TestParseARPAndVLAN(t *testing.T) {
	mac := [6]byte{1}
	arp := make([]byte, 28)
	binary.BigEndian.PutUint16(arp[0:2], 1)
	binary.BigEndian.PutUint16(arp[2:4], etherTypeIPv4)
	arp[4], arp[5] = 6, 4
	binary.BigEndian.PutUint16(arp[6:8], 1)
	copy(arp[8:14], []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff})
	copy(arp[14:18], []byte{192, 168, 1, 10})
	copy(arp[24:28], []byte{192, 168, 1, 1})
	p := Parse(Frame{Data: ethernet([6]byte{0xff}, mac, etherTypeARP, arp)})
	if p.Protocol != "ARP" || p.ARPOp != 1 || p.SrcIP != "192.168.1.10" || p.DstIP != "192.168.1.1" {
		t.Errorf("ARP = %+v", p)
	}
	if p.SrcMAC != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("ARP sender MAC = %q", p.SrcMAC)
	}
	// VLAN-tagged IPv4 UDP.
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 5000)
	binary.BigEndian.PutUint16(udp[2:4], 5001)
	inner := ipv4Packet(protoUDP, [4]byte{10, 0, 0, 1}, [4]byte{10, 0, 0, 2}, udp)
	vlan := make([]byte, 4+len(inner))
	binary.BigEndian.PutUint16(vlan[0:2], 0x0064)
	binary.BigEndian.PutUint16(vlan[2:4], etherTypeIPv4)
	copy(vlan[4:], inner)
	p = Parse(Frame{Data: ethernet(mac, mac, etherTypeVLAN, vlan)})
	if p.Protocol != "UDP" || p.SrcPort != 5000 || p.DstPort != 5001 {
		t.Errorf("VLAN = %+v", p)
	}
}

func TestParseMalformed(t *testing.T) {
	mac := [6]byte{1}
	badVersion := make([]byte, 20)
	badVersion[0] = 0x65
	if p := Parse(Frame{Data: ethernet(mac, mac, etherTypeIPv4, badVersion)}); p.Protocol != "IPv4" {
		t.Errorf("bad version = %+v", p)
	}
	shortTCP := ethernet(mac, mac, etherTypeIPv4,
		ipv4Packet(protoTCP, [4]byte{10, 0, 0, 1}, [4]byte{10, 0, 0, 2}, []byte{0, 80}))
	if p := Parse(Frame{Data: shortTCP}); p.Protocol != "TCP" || p.SrcPort != 0 {
		t.Errorf("short TCP = %+v", p)
	}
	shortIPv6 := ethernet(mac, mac, etherTypeIPv6, []byte{0x60, 0, 0})
	if p := Parse(Frame{Data: shortIPv6}); p.Protocol != "IPv6" {
		t.Errorf("short IPv6 = %+v", p)
	}
	// OriginalLength larger than captured data is used as wire length.
	p := Parse(Frame{Data: ethernet(mac, mac, 0x88cc, nil), OriginalLength: 120})
	if p.Length != 120 {
		t.Errorf("wire length = %d, want 120", p.Length)
	}
}
