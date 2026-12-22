// modules/platform/routes_linux.go
// Reads the default gateways per interface from /proc/net/route and /proc/net/ipv6_route.
// Used by netinfo.go (ListInterfaces); depends only on the standard library.

//go:build linux

package platform

import (
	"cmp"
	"encoding/hex"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
)

const (
	procNetRoute     = "/proc/net/route"
	procNetIPv6Route = "/proc/net/ipv6_route"
)

// routeFlagsUp and routeFlagsGateway are the RTF_UP and RTF_GATEWAY bits of
// the IPv4 route table.
const (
	routeFlagsUp      = 0x1
	routeFlagsGateway = 0x2
)

// gatewayRoute is one default route with a next hop.
type gatewayRoute struct {
	iface   string
	gateway string
	metric  uint32
}

// defaultGateways returns the default gateways of every interface, IPv4 first
// and then IPv6, each ordered by metric and without duplicates. A route table
// that cannot be read is skipped: the interface still has its other data.
func defaultGateways() map[string][]string {
	var routes []gatewayRoute
	if data, err := os.ReadFile(procNetRoute); err == nil {
		routes = append(routes, parseProcNetRoute(string(data))...)
	}
	if data, err := os.ReadFile(procNetIPv6Route); err == nil {
		routes = append(routes, parseProcNetIPv6Route(string(data))...)
	}
	out := make(map[string][]string)
	for _, r := range routes {
		if r.iface == "" || r.gateway == "" || slices.Contains(out[r.iface], r.gateway) {
			continue
		}
		out[r.iface] = append(out[r.iface], r.gateway)
	}
	return out
}

// parseProcNetRoute parses the IPv4 route table and keeps the default routes
// that are up and have a gateway, ordered by metric. Malformed lines are skipped.
func parseProcNetRoute(content string) []gatewayRoute {
	var routes []gatewayRoute
	for i, line := range strings.Split(content, "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 8 {
			continue
		}
		if f[1] != "00000000" || f[7] != "00000000" {
			continue // not a default route
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil || flags&routeFlagsUp == 0 || flags&routeFlagsGateway == 0 {
			continue
		}
		gateway, ok := parseIPv4Hex(f[2])
		if !ok {
			continue
		}
		metric, err := strconv.ParseUint(f[6], 10, 32)
		if err != nil {
			continue
		}
		routes = append(routes, gatewayRoute{iface: f[0], gateway: gateway, metric: uint32(metric)})
	}
	return sortRoutes(routes)
}

// parseProcNetIPv6Route parses the IPv6 route table and keeps the default
// routes (::/0) that have a next hop, ordered by metric. Malformed lines are skipped.
func parseProcNetIPv6Route(content string) []gatewayRoute {
	var routes []gatewayRoute
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		if f[0] != strings.Repeat("0", 32) || f[1] != "00" {
			continue // not a default route
		}
		gateway, ok := parseIPv6Hex(f[4])
		if !ok || gateway == "::" {
			continue
		}
		metric, err := strconv.ParseUint(f[5], 16, 32)
		if err != nil {
			continue
		}
		routes = append(routes, gatewayRoute{iface: f[9], gateway: gateway, metric: uint32(metric)})
	}
	return sortRoutes(routes)
}

// parseIPv4Hex decodes the 8-digit little-endian hex address of /proc/net/route.
func parseIPv4Hex(s string) (string, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != net.IPv4len {
		return "", false
	}
	ip := net.IPv4(b[3], b[2], b[1], b[0])
	if ip.Equal(net.IPv4zero) {
		return "", false
	}
	return ip.String(), true
}

// parseIPv6Hex decodes the 32-digit big-endian hex address of /proc/net/ipv6_route.
func parseIPv6Hex(s string) (string, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != net.IPv6len {
		return "", false
	}
	return net.IP(b).String(), true
}

// sortRoutes orders routes by metric, keeping the original order on ties.
func sortRoutes(routes []gatewayRoute) []gatewayRoute {
	slices.SortStableFunc(routes, func(a, b gatewayRoute) int { return cmp.Compare(a.metric, b.metric) })
	return routes
}
