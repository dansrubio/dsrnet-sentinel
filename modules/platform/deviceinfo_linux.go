// modules/platform/deviceinfo_linux.go
// Model discovery on Linux: SSDP/UPnP plus mDNS through avahi-browse.
// Used by registry_linux.go; depends on deviceinfo.go and the system avahi-browse binary.

//go:build linux

package platform

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	avahiDiscoverTimeout = 2 * time.Second
	avahiMaxOutputBytes  = 1 << 20
)

// LinuxDeviceInfo combines SSDP/UPnP and mDNS model discovery.
type LinuxDeviceInfo struct{}

// NewDeviceInfoDiscoverer returns the Linux model discoverer.
func NewDeviceInfoDiscoverer() DeviceInfoDiscoverer { return &LinuxDeviceInfo{} }

// Compile-time check that LinuxDeviceInfo implements DeviceInfoDiscoverer.
var _ DeviceInfoDiscoverer = (*LinuxDeviceInfo)(nil)

// Discover queries SSDP/UPnP and avahi-browse concurrently and merges the
// models found. A missing avahi-browse or a silent network is not an error.
func (d *LinuxDeviceInfo) Discover(ctx context.Context, ips []string) (map[string]DeviceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("device info discover: %w", err)
	}
	if len(ips) == 0 {
		return map[string]DeviceInfo{}, nil
	}
	type result struct{ infos map[string]DeviceInfo }
	results := make(chan result, 2)
	var wg sync.WaitGroup
	run := func(fn func(context.Context, []string) (map[string]DeviceInfo, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			infos, err := fn(ctx, ips)
			if err == nil && len(infos) > 0 {
				results <- result{infos: infos}
			}
		}()
	}
	run(NewSSDPDeviceInfo().Discover)
	run(discoverAvahi)
	go func() {
		wg.Wait()
		close(results)
	}()

	out := make(map[string]DeviceInfo)
	for res := range results {
		for ip, info := range res.infos {
			if info.Model == "" {
				continue
			}
			if _, exists := out[ip]; !exists {
				out[ip] = info
			}
		}
	}
	return out, nil
}

// discoverAvahi runs avahi-browse with a short timeout and parses its output.
func discoverAvahi(ctx context.Context, ips []string) (map[string]DeviceInfo, error) {
	runCtx, cancel := context.WithTimeout(ctx, avahiDiscoverTimeout)
	defer cancel()
	r, err := runCommand(runCtx, "avahi-browse", "-a", "-r", "-t", "-p")
	if err != nil {
		return nil, fmt.Errorf("avahi discover: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(r, avahiMaxOutputBytes))
	if err != nil {
		return nil, fmt.Errorf("avahi discover: %w", err)
	}
	return parseAvahiBrowse(data, ips), nil
}

// parseAvahiBrowse extracts model metadata from avahi-browse -a -r -t -p
// output, keeping only resolved records whose address is in ips.
func parseAvahiBrowse(data []byte, ips []string) map[string]DeviceInfo {
	wanted := make(map[string]struct{}, len(ips))
	for _, ip := range ips {
		if ip != "" {
			wanted[ip] = struct{}{}
		}
	}
	out := make(map[string]DeviceInfo)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "=;") {
			continue
		}
		fields := splitAvahiFields(line)
		if len(fields) < 10 {
			continue
		}
		ip := fields[7]
		if len(wanted) > 0 {
			if _, ok := wanted[ip]; !ok {
				continue
			}
		}
		if _, exists := out[ip]; exists {
			continue
		}
		model := avahiModel(fields[9])
		if model == "" {
			continue
		}
		out[ip] = DeviceInfo{Model: model}
	}
	return out
}

// splitAvahiFields splits a ';'-separated avahi-browse line, keeping escaped
// separators inside their field for avahiModel to unescape.
func splitAvahiFields(line string) []string {
	var fields []string
	var cur strings.Builder
	escaped := false
	for _, r := range line {
		if escaped {
			cur.WriteRune('\\')
			cur.WriteRune(r)
			escaped = false
			continue
		}
		switch r {
		case '\\':
			escaped = true
		case ';':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if escaped {
		cur.WriteRune('\\')
	}
	fields = append(fields, cur.String())
	return fields
}

// avahiModelKeys are the TXT keys commonly used to advertise a device model,
// in priority order.
var avahiModelKeys = []string{
	"model", "md", "ty", "usb_mdl", "product", "modelname", "devicemodel",
}

// avahiModel returns the first model-like TXT value of a service record.
func avahiModel(txt string) string {
	txt = strings.TrimSpace(txt)
	txt = strings.Trim(txt, "\"")
	if txt == "" {
		return ""
	}
	values := make(map[string]string)
	for _, pair := range strings.Split(txt, " ") {
		if pair == "" {
			continue
		}
		rawKey, rawValue, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(unescapeAvahi(rawKey))
		value := strings.TrimSpace(unescapeAvahi(rawValue))
		if key == "" || value == "" {
			continue
		}
		if _, exists := values[key]; !exists {
			values[key] = value
		}
	}
	for _, key := range avahiModelKeys {
		if value := values[key]; value != "" {
			return value
		}
	}
	return ""
}

// unescapeAvahi decodes avahi's backslash escapes, including decimal \DDD.
func unescapeAvahi(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		if i+3 < len(s) && isDigit(s[i+1]) && isDigit(s[i+2]) && isDigit(s[i+3]) {
			n, err := strconv.Atoi(s[i+1 : i+4])
			if err == nil && n >= 0 && n <= 255 {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		i++
		b.WriteByte(s[i])
	}
	return b.String()
}

// isDigit reports whether b is an ASCII decimal digit.
func isDigit(b byte) bool { return b >= '0' && b <= '9' }
