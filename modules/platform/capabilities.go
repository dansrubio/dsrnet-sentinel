// modules/platform/capabilities.go
// Describes what the host system supports.
// Used by the daemon and the CLI; depends only on the standard library.

package platform

import (
	"fmt"
	"strings"
)

// Capabilities lists the features available on the host.
type Capabilities struct {
	ICMPRaw    bool
	ICMPUDP    bool
	ICMPTCP    bool
	ARP        bool // arp-scan is installed
	ARPNoRoot  bool // the fallback (ip neigh) is available without root
	DNS        bool
	HTTP       bool
	Notifier   bool
	ServiceMgr bool
	Platform   string // "linux", "windows", "other"
}

// BestICMPMethod returns the preferred ping method, or "" if there is none.
func (cap Capabilities) BestICMPMethod() string {
	switch {
	case cap.ICMPRaw:
		return "icmp-raw"
	case cap.ICMPUDP:
		return "icmp-udp"
	case cap.ICMPTCP:
		return "tcp"
	}
	return ""
}

// Summary returns a one-line description for people.
func (cap Capabilities) Summary() string {
	features := []struct {
		name string
		ok   bool
	}{
		{"arp", cap.ARP},
		{"arp-noroot", cap.ARPNoRoot},
		{"dns", cap.DNS},
		{"http", cap.HTTP},
		{"notifier", cap.Notifier},
		{"service", cap.ServiceMgr},
	}
	var available []string
	for _, f := range features {
		if f.ok {
			available = append(available, f.name)
		}
	}
	return fmt.Sprintf("platform=%s ping=%s features=%s",
		orNone(cap.Platform), orNone(cap.BestICMPMethod()), orNone(strings.Join(available, ",")))
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
