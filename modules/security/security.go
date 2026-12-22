// modules/security/security.go
// Classifies open sockets and derives explicit, non-alarmist observations from them.
// Used by modules/app (Security page); depends on modules/domain and the standard library.

package security

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// Direction describes how a socket relates to this host.
type Direction string

const (
	DirectionListen   Direction = "listen"
	DirectionInbound  Direction = "inbound"
	DirectionOutbound Direction = "outbound"
	DirectionLocal    Direction = "local"
	DirectionOther    Direction = "other"
)

// Classified pairs one socket with its direction.
type Classified struct {
	Connection domain.Connection
	Direction  Direction
}

// Finding is an observation with its explicit facts. Severity is "info" or
// "warning"; findings never assert that a host is compromised.
type Finding struct {
	Code         string
	Severity     string
	Count        int
	Process      string
	Destinations int
	Ports        []int
	Endpoints    []string
}

// Report summarizes the sockets and the observations derived from them.
type Report struct {
	Total       int
	Listening   int
	Inbound     int
	Outbound    int
	Local       int
	Other       int
	Connections []Classified
	Findings    []Finding
}

const (
	manyDestinationsThreshold = 10
	maxFindingEndpoints       = 5
)

// sensitiveRemotePorts are cleartext or remote-administration ports worth
// mentioning when contacted outbound.
var sensitiveRemotePorts = map[int]struct{}{
	21: {}, 23: {}, 25: {}, 110: {}, 143: {}, 3389: {}, 5900: {}, 5985: {}, 5986: {},
}

// Analyze classifies conns and builds the report. It performs no I/O.
func Analyze(conns []domain.Connection) Report {
	rep := Report{Total: len(conns)}
	listenSet := make(map[string]struct{})
	for _, c := range conns {
		if isBoundSocket(c) {
			listenSet[listenKey(c.Protocol, c.LocalPort)] = struct{}{}
		}
	}
	rep.Connections = make([]Classified, 0, len(conns))
	for _, c := range conns {
		d := classify(c, listenSet)
		rep.Connections = append(rep.Connections, Classified{Connection: c, Direction: d})
		switch d {
		case DirectionListen:
			rep.Listening++
		case DirectionInbound:
			rep.Inbound++
		case DirectionOutbound:
			rep.Outbound++
		case DirectionLocal:
			rep.Local++
		default:
			rep.Other++
		}
	}
	rep.Findings = buildFindings(rep.Connections)
	return rep
}

func isBoundSocket(c domain.Connection) bool {
	if strings.EqualFold(c.State, "LISTEN") {
		return true
	}
	return isUDP(c.Protocol) && (isUnspecified(c.RemoteIP) || c.RemotePort == 0)
}

func classify(c domain.Connection, listenSet map[string]struct{}) Direction {
	state := strings.ToUpper(strings.TrimSpace(c.State))
	if state == "LISTEN" {
		return DirectionListen
	}
	if isUnspecified(c.RemoteIP) || c.RemotePort == 0 {
		if isUDP(c.Protocol) {
			return DirectionListen
		}
		return DirectionOther
	}
	if isLocalPair(c) {
		return DirectionLocal
	}
	if isListeningPort(listenSet, c) {
		return DirectionInbound
	}
	return DirectionOutbound
}

func isUDP(protocol string) bool {
	return strings.HasPrefix(strings.ToLower(protocol), "udp")
}

func listenKey(protocol string, port int) string {
	return strings.ToLower(protocol) + ":" + strconv.Itoa(port)
}

func isListeningPort(set map[string]struct{}, c domain.Connection) bool {
	proto := strings.ToLower(c.Protocol)
	if _, ok := set[listenKey(proto, c.LocalPort)]; ok {
		return true
	}
	base := strings.TrimSuffix(proto, "6")
	_, ok := set[listenKey(base, c.LocalPort)]
	return ok
}

func isLocalPair(c domain.Connection) bool {
	local := net.ParseIP(strings.TrimSpace(c.LocalIP))
	remote := net.ParseIP(strings.TrimSpace(c.RemoteIP))
	if local == nil || remote == nil {
		return false
	}
	if local.Equal(remote) {
		return true
	}
	return local.IsLoopback() && remote.IsLoopback()
}

func buildFindings(classified []Classified) []Finding {
	var findings []Finding

	var wildcard []string
	var inboundPublic []string
	var sensitive []string
	ports := map[int]struct{}{}
	type procStats struct {
		connections  int
		destinations map[string]struct{}
	}
	byProcess := map[string]*procStats{}
	unknownOwner := 0

	for _, item := range classified {
		c := item.Connection
		if c.PID == 0 {
			unknownOwner++
		}
		switch item.Direction {
		case DirectionListen:
			if strings.HasPrefix(strings.ToLower(c.Protocol), "tcp") &&
				isUnspecified(c.LocalIP) {
				wildcard = append(wildcard, formatEndpoint(c.Protocol, c.LocalIP, c.LocalPort))
			}
		case DirectionInbound:
			if isPublicIP(c.RemoteIP) {
				inboundPublic = append(inboundPublic, formatEndpoint(c.Protocol, c.RemoteIP, c.RemotePort))
			}
		case DirectionOutbound:
			if _, ok := sensitiveRemotePorts[c.RemotePort]; ok {
				sensitive = append(sensitive, formatEndpoint(c.Protocol, c.RemoteIP, c.RemotePort))
				ports[c.RemotePort] = struct{}{}
			}
			proc := strings.TrimSpace(c.Process)
			if proc == "" {
				continue
			}
			stats := byProcess[proc]
			if stats == nil {
				stats = &procStats{destinations: map[string]struct{}{}}
				byProcess[proc] = stats
			}
			stats.connections++
			stats.destinations[net.JoinHostPort(c.RemoteIP, strconv.Itoa(c.RemotePort))] = struct{}{}
		}
	}

	if len(wildcard) > 0 {
		findings = append(findings, Finding{
			Code: "wildcard_listener", Severity: "warning", Count: len(wildcard),
			Endpoints: limitEndpoints(wildcard),
		})
	}
	if len(inboundPublic) > 0 {
		findings = append(findings, Finding{
			Code: "inbound_public", Severity: "warning", Count: len(inboundPublic),
			Endpoints: limitEndpoints(inboundPublic),
		})
	}
	if len(sensitive) > 0 {
		findings = append(findings, Finding{
			Code: "sensitive_port", Severity: "warning", Count: len(sensitive),
			Ports: sortedPorts(ports), Endpoints: limitEndpoints(sensitive),
		})
	}
	procs := make([]string, 0, len(byProcess))
	for proc := range byProcess {
		procs = append(procs, proc)
	}
	sort.Strings(procs)
	for _, proc := range procs {
		stats := byProcess[proc]
		if len(stats.destinations) < manyDestinationsThreshold {
			continue
		}
		findings = append(findings, Finding{
			Code: "many_destinations", Severity: "warning",
			Process: proc, Count: stats.connections, Destinations: len(stats.destinations),
		})
	}
	if unknownOwner > 0 {
		findings = append(findings, Finding{
			Code: "unknown_owner", Severity: "info", Count: unknownOwner,
		})
	}
	sort.SliceStable(findings, func(i, j int) bool {
		ri, rj := severityRank(findings[i].Severity), severityRank(findings[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Process < findings[j].Process
	})
	return findings
}

func severityRank(sev string) int {
	if sev == "warning" {
		return 0
	}
	return 1
}

func sortedPorts(ports map[int]struct{}) []int {
	out := make([]int, 0, len(ports))
	for port := range ports {
		out = append(out, port)
	}
	sort.Ints(out)
	return out
}

func limitEndpoints(values []string) []string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	unique := sorted[:0]
	for _, v := range sorted {
		if len(unique) == 0 || unique[len(unique)-1] != v {
			unique = append(unique, v)
		}
	}
	if len(unique) > maxFindingEndpoints {
		return unique[:maxFindingEndpoints]
	}
	return unique
}

func formatEndpoint(protocol, ip string, port int) string {
	return fmt.Sprintf("%s %s", protocol, net.JoinHostPort(ip, strconv.Itoa(port)))
}

func isUnspecified(ip string) bool {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return true
	}
	parsed := net.ParseIP(ip)
	return parsed != nil && parsed.IsUnspecified()
}

func isPublicIP(s string) bool {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return false
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 {
		return false // 100.64.0.0/10 shared address space
	}
	return true
}
