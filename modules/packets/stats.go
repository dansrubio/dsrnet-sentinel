// modules/packets/stats.go
// Aggregates captured frames into per-protocol packet and byte counters.
// Used by modules/app (Protocol Statistics); depends on packet.go and the standard library.
package packets

import (
	"cmp"
	"slices"
)

// ProtocolStat is the traffic of one protocol in a set of frames.
type ProtocolStat struct {
	Protocol string
	Packets  int
	Bytes    uint64
}

// Summary is the aggregate of a set of captured frames.
type Summary struct {
	TotalPackets int
	TotalBytes   uint64
	Protocols    []ProtocolStat
}

// Summarize counts packets and wire bytes per protocol. Protocols are ordered
// by bytes descending and then by name, so the biggest traffic source is first.
func Summarize(frames []Frame) Summary {
	byProto := make(map[string]*ProtocolStat)
	var sum Summary
	for _, f := range frames {
		p := Parse(f)
		stat := byProto[p.Protocol]
		if stat == nil {
			stat = &ProtocolStat{Protocol: p.Protocol}
			byProto[p.Protocol] = stat
		}
		stat.Packets++
		stat.Bytes += uint64(p.Length)
		sum.TotalPackets++
		sum.TotalBytes += uint64(p.Length)
	}
	sum.Protocols = make([]ProtocolStat, 0, len(byProto))
	for _, stat := range byProto {
		sum.Protocols = append(sum.Protocols, *stat)
	}
	slices.SortFunc(sum.Protocols, func(a, b ProtocolStat) int {
		if c := cmp.Compare(b.Bytes, a.Bytes); c != 0 {
			return c
		}
		return cmp.Compare(a.Protocol, b.Protocol)
	})
	return sum
}
