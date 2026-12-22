// modules/platform/deviceinfo.go
// SSDP/UPnP discovery of the model that LAN devices advertise about themselves.
// Used by deviceinfo_linux.go and deviceinfo_other.go; depends on the standard library only.

package platform

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	ssdpMulticastAddress = "239.255.255.250:1900"
	ssdpDiscoverTimeout  = 2 * time.Second
	ssdpFetchTimeout     = 1500 * time.Millisecond
	ssdpMaxBodyBytes     = 512 << 10
	ssdpMaxResponses     = 64
)

// SSDPDeviceInfo discovers LAN device models through SSDP/UPnP.
type SSDPDeviceInfo struct{}

// NewSSDPDeviceInfo returns an SSDP/UPnP model discoverer.
func NewSSDPDeviceInfo() *SSDPDeviceInfo { return &SSDPDeviceInfo{} }

// Compile-time check that SSDPDeviceInfo implements DeviceInfoDiscoverer.
var _ DeviceInfoDiscoverer = (*SSDPDeviceInfo)(nil)

// Discover sends one SSDP M-SEARCH and fetches the UPnP description of every
// answer whose IP is in ips, extracting the model name. It is best-effort:
// devices that do not answer or return invalid XML are omitted.
func (s *SSDPDeviceInfo) Discover(ctx context.Context, ips []string) (map[string]DeviceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ssdp discover: %w", err)
	}
	wanted := make(map[string]struct{}, len(ips))
	for _, ip := range ips {
		if ip != "" {
			wanted[ip] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return map[string]DeviceInfo{}, nil
	}

	locations := searchSSDP(ctx, wanted)
	out := make(map[string]DeviceInfo, len(locations))
	seen := make(map[string]struct{}, len(locations))
	for ip, location := range locations {
		if location == "" {
			continue
		}
		if _, dup := seen[location]; dup {
			continue
		}
		seen[location] = struct{}{}
		if model := fetchUPnPModel(ctx, location); model != "" {
			out[ip] = DeviceInfo{Model: model}
		}
	}
	return out, nil
}

// searchSSDP multicasts one M-SEARCH and maps each answering IP to its
// LOCATION header. It returns whatever arrived before the discover timeout.
func searchSSDP(ctx context.Context, wanted map[string]struct{}) map[string]string {
	locations := make(map[string]string)
	addr, err := net.ResolveUDPAddr("udp4", ssdpMulticastAddress)
	if err != nil {
		return locations
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return locations
	}
	defer func() { _ = conn.Close() }()

	searchCtx, cancel := context.WithTimeout(ctx, ssdpDiscoverTimeout)
	defer cancel()
	if deadline, ok := searchCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	query := []byte("M-SEARCH * HTTP/1.1\r\n" +
		"HOST: " + ssdpMulticastAddress + "\r\n" +
		"MAN: \"ssdp:discover\"\r\n" +
		"MX: 1\r\n" +
		"ST: ssdp:all\r\n\r\n")
	if _, err := conn.WriteToUDP(query, addr); err != nil {
		return locations
	}

	buf := make([]byte, 4096)
	for len(locations) < ssdpMaxResponses {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		if from == nil {
			continue
		}
		ip := from.IP.String()
		if _, ok := wanted[ip]; !ok {
			continue
		}
		if _, exists := locations[ip]; exists {
			continue
		}
		if location := parseSSDPLocation(buf[:n]); location != "" {
			locations[ip] = location
		}
		if searchCtx.Err() != nil {
			break
		}
	}
	return locations
}

// parseSSDPLocation extracts the LOCATION header of an SSDP 200 response.
func parseSSDPLocation(data []byte) string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return ""
	}
	status := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(status, "HTTP/1.1 200") && !strings.HasPrefix(status, "HTTP/1.0 200") {
		return ""
	}
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "LOCATION") {
			continue
		}
		location := strings.TrimSpace(value)
		if strings.HasPrefix(location, "http://") || strings.HasPrefix(location, "https://") {
			return location
		}
	}
	return ""
}

// fetchUPnPModel downloads one UPnP description and extracts its model.
func fetchUPnPModel(ctx context.Context, location string) string {
	fetchCtx, cancel := context.WithTimeout(ctx, ssdpFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, location, nil)
	if err != nil {
		return ""
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, ssdpMaxBodyBytes))
	if err != nil {
		return ""
	}
	return parseUPnPModel(body)
}

// upnpDevice mirrors the device fields of a UPnP description document.
type upnpDevice struct {
	ModelName   string       `xml:"modelName"`
	ModelNumber string       `xml:"modelNumber"`
	Devices     []upnpDevice `xml:"deviceList>device"`
}

// upnpRoot is the root element of a UPnP description document.
type upnpRoot struct {
	Device upnpDevice `xml:"device"`
}

// parseUPnPModel extracts the model of a UPnP description, descending into
// embedded devices when the root device has no model.
func parseUPnPModel(data []byte) string {
	var root upnpRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return ""
	}
	return findUPnPModel(root.Device)
}

// findUPnPModel returns "name (number)" when both exist, or whichever is set.
func findUPnPModel(d upnpDevice) string {
	name := strings.TrimSpace(d.ModelName)
	number := strings.TrimSpace(d.ModelNumber)
	switch {
	case name != "" && number != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(number)):
		return name + " (" + number + ")"
	case name != "":
		return name
	case number != "":
		return number
	}
	for _, child := range d.Devices {
		if model := findUPnPModel(child); model != "" {
			return model
		}
	}
	return ""
}
