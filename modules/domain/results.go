// modules/domain/results.go
// Result types produced by probes, scanners and traffic counters.
// Used by modules/platform and the functional modules; depends only on the standard library.

package domain

import "time"

// TraceHop is one hop of a route trace. Timeout marks a hop that did not answer.
type TraceHop struct {
	TTL     int
	Address string
	Host    string
	RTT     time.Duration
	Timeout bool
}

// TraceResult is the route to one target, with the hops in order.
type TraceResult struct {
	Target  string
	Hops    []TraceHop
	Reached bool
}

// Counters are the cumulative byte counters of a network interface.
type Counters struct {
	RxBytes, TxBytes uint64
}

// PingStats summarizes a series of echo requests to one target.
type PingStats struct {
	Target      string
	Sent        int
	Received    int
	LossPercent float64
	RTTMin      time.Duration
	RTTMean     time.Duration
	RTTMax      time.Duration
	Jitter      time.Duration
	Method      string // "icmp-raw", "icmp-udp", "tcp"
}

// DNSResult is the outcome of one name lookup.
type DNSResult struct {
	Host     string
	Resolver string
	Answers  []string
	Duration time.Duration
	OK       bool
	Err      string
}

// HTTPResult is the outcome of one HTTP(S) check.
type HTTPResult struct {
	URL      string
	Status   int
	Duration time.Duration
	TLSValid bool
	OK       bool
	Err      string
}

// Device is a host seen on the local network.
type Device struct {
	IP        string
	MAC       string
	Iface     string
	Hostname  string // empty unless opt-in resolution enabled
	Vendor    string // empty unless opt-in resolution enabled
	Model     string // model advertised on the LAN (UPnP/mDNS); empty when unknown
	FirstSeen time.Time
	LastSeen  time.Time
	Present   bool
}

// Valid reports whether the device has an IP and a MAC address written as
// "aa:bb:cc:dd:ee:ff".
func (d Device) Valid() bool {
	return d.IP != "" && canonicalMAC(d.MAC)
}

func canonicalMAC(mac string) bool {
	if len(mac) != len("aa:bb:cc:dd:ee:ff") {
		return false
	}
	for i := 0; i < len(mac); i++ {
		c := mac[i]
		if i%3 == 2 {
			if c != ':' {
				return false
			}
			continue
		}
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
