// modules/packets/packet.go
// Parses Ethernet frames into a small read-only packet view for the analyzer.
// Used by modules/app (Packet Analyzer) and pcap.go; depends only on the standard library.
package packets

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"time"
)

// Ethernet EtherTypes understood by Parse.
const (
	etherTypeIPv4 = 0x0800
	etherTypeIPv6 = 0x86dd
	etherTypeARP  = 0x0806
	etherTypeVLAN = 0x8100
	etherTypeQinQ = 0x88a8
)

// Transport protocol numbers.
const (
	protoICMP   = 1
	protoTCP    = 6
	protoUDP    = 17
	protoICMPv6 = 58
)

// Frame is one captured link-layer frame. OriginalLength is the on-wire size
// reported by the capture source or pcap header; zero means len(Data).
type Frame struct {
	Time           time.Time
	Interface      string
	Data           []byte
	OriginalLength int
}

// Packet is the decoded view of a frame shown by the analyzer. Fields that do
// not apply to the frame's protocol stay at their zero value.
type Packet struct {
	Time        time.Time
	Interface   string
	Length      int
	SrcMAC      string
	DstMAC      string
	SrcIP       string
	DstIP       string
	Protocol    string
	SrcPort     int
	DstPort     int
	TCPFlags    string
	ARPOp       uint16
	ICMPType    uint8
	ICMPCode    uint8
	HasICMPType bool
}

// Parse decodes one Ethernet frame. Unknown, truncated or non-IP frames still
// produce a Packet with Protocol "OTHER" (or the partially decoded network
// protocol) so the analyzer can list every captured frame.
func Parse(f Frame) Packet {
	length := len(f.Data)
	if f.OriginalLength > length {
		length = f.OriginalLength
	}
	p := Packet{Time: f.Time, Interface: f.Interface, Length: length, Protocol: "OTHER"}
	data := f.Data
	if len(data) < 14 {
		return p
	}
	p.DstMAC = net.HardwareAddr(data[0:6]).String()
	p.SrcMAC = net.HardwareAddr(data[6:12]).String()
	etherType := binary.BigEndian.Uint16(data[12:14])
	offset := 14
	for (etherType == etherTypeVLAN || etherType == etherTypeQinQ) && len(data) >= offset+4 {
		etherType = binary.BigEndian.Uint16(data[offset+2 : offset+4])
		offset += 4
	}
	payload := data[offset:]
	switch etherType {
	case etherTypeIPv4:
		parseIPv4(&p, payload)
	case etherTypeIPv6:
		parseIPv6(&p, payload)
	case etherTypeARP:
		parseARP(&p, payload)
	}
	return p
}

// parseIPv4 fills p from an IPv4 packet (header and transport).
func parseIPv4(p *Packet, data []byte) {
	p.Protocol = "IPv4"
	if len(data) < 20 || data[0]>>4 != 4 {
		return
	}
	ihl := int(data[0]&0x0f) * 4
	if ihl < 20 || ihl > len(data) {
		return
	}
	total := int(binary.BigEndian.Uint16(data[2:4]))
	if total == 0 || total > len(data) {
		total = len(data)
	}
	if total < ihl {
		return
	}
	p.SrcIP = net.IP(data[12:16]).String()
	p.DstIP = net.IP(data[16:20]).String()
	frag := binary.BigEndian.Uint16(data[6:8])
	if frag&0x1fff != 0 {
		return // non-first fragment: transport header is not here
	}
	transport := data[ihl:total]
	switch data[9] {
	case protoTCP:
		p.Protocol = "TCP"
		parseTCP(p, transport)
	case protoUDP:
		p.Protocol = "UDP"
		parseUDP(p, transport)
	case protoICMP:
		p.Protocol = "ICMP"
		if len(transport) >= 2 {
			p.ICMPType, p.ICMPCode, p.HasICMPType = transport[0], transport[1], true
		}
	}
}

// parseIPv6 fills p from an IPv6 packet, skipping common extension headers.
func parseIPv6(p *Packet, data []byte) {
	p.Protocol = "IPv6"
	if len(data) < 40 || data[0]>>4 != 6 {
		return
	}
	p.SrcIP = net.IP(data[8:24]).String()
	p.DstIP = net.IP(data[24:40]).String()
	payloadLen := int(binary.BigEndian.Uint16(data[4:6]))
	end := len(data)
	if payloadLen > 0 && 40+payloadLen <= len(data) {
		end = 40 + payloadLen
	}
	next := data[6]
	offset := 40
	fragmented := false
	for i := 0; i < 4; i++ {
		switch next {
		case 0, 43, 60: // Hop-by-Hop, Routing, Destination Options
			if offset+2 > end {
				return
			}
			next = data[offset]
			offset += (int(data[offset+1]) + 1) * 8
		case 44: // Fragment
			if offset+8 > end {
				return
			}
			next = data[offset]
			fragOff := binary.BigEndian.Uint16(data[offset+2:offset+4]) >> 3
			fragmented = fragOff != 0
			offset += 8
		case 51: // Authentication Header
			if offset+2 > end {
				return
			}
			next = data[offset]
			offset += (int(data[offset+1]) + 2) * 4
		default:
			i = 4
		}
	}
	if offset > end {
		return
	}
	transport := data[offset:end]
	switch next {
	case protoTCP:
		p.Protocol = "TCP"
		if !fragmented {
			parseTCP(p, transport)
		}
	case protoUDP:
		p.Protocol = "UDP"
		if !fragmented {
			parseUDP(p, transport)
		}
	case protoICMPv6:
		p.Protocol = "ICMPv6"
		if !fragmented && len(transport) >= 2 {
			p.ICMPType, p.ICMPCode, p.HasICMPType = transport[0], transport[1], true
		}
	}
}

// parseTCP reads ports and flags from a TCP segment.
func parseTCP(p *Packet, data []byte) {
	if len(data) < 4 {
		return
	}
	p.SrcPort = int(binary.BigEndian.Uint16(data[0:2]))
	p.DstPort = int(binary.BigEndian.Uint16(data[2:4]))
	if len(data) < 14 {
		return
	}
	if offset := int(data[12]>>4) * 4; offset < 20 || offset > len(data) {
		return
	}
	p.TCPFlags = tcpFlags(data[13])
}

// parseUDP reads ports from a UDP datagram.
func parseUDP(p *Packet, data []byte) {
	if len(data) < 4 {
		return
	}
	p.SrcPort = int(binary.BigEndian.Uint16(data[0:2]))
	p.DstPort = int(binary.BigEndian.Uint16(data[2:4]))
}

// parseARP reads an Ethernet/IPv4 ARP request or reply.
func parseARP(p *Packet, data []byte) {
	p.Protocol = "ARP"
	if len(data) < 28 {
		return
	}
	if binary.BigEndian.Uint16(data[0:2]) != 1 || binary.BigEndian.Uint16(data[2:4]) != etherTypeIPv4 {
		return
	}
	if data[4] != 6 || data[5] != 4 {
		return
	}
	p.ARPOp = binary.BigEndian.Uint16(data[6:8])
	p.SrcMAC = net.HardwareAddr(data[8:14]).String()
	p.SrcIP = net.IP(data[14:18]).String()
	p.DstIP = net.IP(data[24:28]).String()
}

// tcpFlags renders the control bits in a stable, tcpdump-like order.
func tcpFlags(b byte) string {
	names := []struct {
		mask byte
		name string
	}{
		{0x01, "FIN"}, {0x02, "SYN"}, {0x04, "RST"}, {0x08, "PSH"},
		{0x10, "ACK"}, {0x20, "URG"}, {0x40, "ECE"}, {0x80, "CWR"},
	}
	var out []string
	for _, f := range names {
		if b&f.mask != 0 {
			out = append(out, f.name)
		}
	}
	return strings.Join(out, ",")
}

// String renders the packet as a compact one-line summary, useful for logs
// and tests. The GUI uses its own localized texts.
func (p Packet) String() string {
	src, dst := p.SrcIP, p.DstIP
	if p.SrcPort != 0 || p.DstPort != 0 {
		src = net.JoinHostPort(src, fmt.Sprint(p.SrcPort))
		dst = net.JoinHostPort(dst, fmt.Sprint(p.DstPort))
	}
	head := p.Protocol
	if p.TCPFlags != "" {
		head += " [" + p.TCPFlags + "]"
	}
	return fmt.Sprintf("%s %s → %s (%d bytes)", head, src, dst, p.Length)
}
