// modules/diagnostics/ports.go
// TCP connect port scanner with port-range parsing and service names.
// Used by the GUI diagnostics page; depends on the standard library only.

package diagnostics

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	defaultPortTimeout     = 2 * time.Second
	defaultPortConcurrency = 32
	maxScanPorts           = 2048
	bannerMaxBytes         = 128
	bannerReadTimeout      = 400 * time.Millisecond
)

// PortResult is the state of one scanned TCP port.
type PortResult struct {
	Port    int
	Open    bool
	Service string
	Banner  string
}

// PortScanResult is the outcome of scanning a host.
type PortScanResult struct {
	Host     string
	Ports    []PortResult
	Open     int
	Duration time.Duration
}

// PortScanner performs TCP connect scans.
type PortScanner struct {
	Dial        func(ctx context.Context, network, address string) (net.Conn, error)
	Timeout     time.Duration
	Concurrency int
	Banner      bool
}

// NewPortScanner returns a scanner with a 2s timeout and 32 workers.
func NewPortScanner() *PortScanner {
	return &PortScanner{Timeout: defaultPortTimeout, Concurrency: defaultPortConcurrency}
}

// ParsePorts parses a comma-separated list of ports and ranges, for example
// "22,80,443,8000-8010". It returns the sorted unique ports.
func ParsePorts(spec string) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("ports: empty port list")
	}
	seen := make(map[int]struct{})
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("ports: empty entry in %q", spec)
		}
		if strings.Contains(part, "-") {
			startStr, endStr, ok := strings.Cut(part, "-")
			if !ok {
				return nil, fmt.Errorf("ports: invalid range %q", part)
			}
			start, err := parsePort(startStr)
			if err != nil {
				return nil, err
			}
			end, err := parsePort(endStr)
			if err != nil {
				return nil, err
			}
			if start > end {
				return nil, fmt.Errorf("ports: range %q starts after it ends", part)
			}
			for p := start; p <= end; p++ {
				seen[p] = struct{}{}
				if len(seen) > maxScanPorts {
					return nil, fmt.Errorf("ports: more than %d ports", maxScanPorts)
				}
			}
			continue
		}
		p, err := parsePort(part)
		if err != nil {
			return nil, err
		}
		seen[p] = struct{}{}
		if len(seen) > maxScanPorts {
			return nil, fmt.Errorf("ports: more than %d ports", maxScanPorts)
		}
	}
	out := make([]int, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Ints(out)
	return out, nil
}

func parsePort(s string) (int, error) {
	s = strings.TrimSpace(s)
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("ports: invalid port %q", s)
	}
	return p, nil
}

// Scan probes every port of spec on host and reports the open ones.
func (s *PortScanner) Scan(ctx context.Context, host, spec string) (PortScanResult, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return PortScanResult{}, fmt.Errorf("ports: empty host")
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return PortScanResult{}, fmt.Errorf("ports: invalid host %q", host)
	}
	ports, err := ParsePorts(spec)
	if err != nil {
		return PortScanResult{}, err
	}
	if s == nil {
		return PortScanResult{}, fmt.Errorf("ports %s: no scanner", host)
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultPortTimeout
	}
	workers := s.Concurrency
	if workers <= 0 {
		workers = defaultPortConcurrency
	}
	if workers > len(ports) {
		workers = len(ports)
	}
	dial := s.Dial
	if dial == nil {
		dialer := &net.Dialer{}
		dial = dialer.DialContext
	}
	start := time.Now()
	results := make([]PortResult, len(ports))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, port := range ports {
		if ctx.Err() != nil {
			results[i] = PortResult{Port: port, Service: serviceName(port)}
			continue
		}
		wg.Add(1)
		go func(i, port int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = PortResult{Port: port, Service: serviceName(port)}
				return
			}
			if ctx.Err() != nil {
				results[i] = PortResult{Port: port, Service: serviceName(port)}
				return
			}
			results[i] = s.scanPort(ctx, dial, host, port, timeout)
		}(i, port)
	}
	wg.Wait()
	res := PortScanResult{Host: host, Ports: results, Duration: time.Since(start)}
	for _, r := range results {
		if r.Open {
			res.Open++
		}
	}
	if err := ctx.Err(); err != nil {
		return res, fmt.Errorf("ports %s: %w", host, err)
	}
	return res, nil
}

func (s *PortScanner) scanPort(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error),
	host string, port int, timeout time.Duration) PortResult {
	res := PortResult{Port: port, Service: serviceName(port)}
	if ctx.Err() != nil {
		return res
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := dial(dialCtx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return res
	}
	res.Open = true
	if s.Banner {
		_ = conn.SetReadDeadline(time.Now().Add(bannerReadTimeout))
		buf := make([]byte, bannerMaxBytes)
		n, _ := conn.Read(buf)
		if n > 0 {
			res.Banner = sanitizeBanner(string(buf[:n]))
		}
	}
	_ = conn.Close()
	return res
}

// sanitizeBanner trims control characters and limits the banner length.
func sanitizeBanner(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' {
			r = ' '
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
		if b.Len() >= bannerMaxBytes {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

var commonServices = map[int]string{
	20: "ftp-data", 21: "ftp", 22: "ssh", 23: "telnet", 25: "smtp", 53: "dns",
	67: "dhcp", 69: "tftp", 80: "http", 110: "pop3", 123: "ntp", 135: "msrpc",
	137: "netbios-ns", 138: "netbios-dgm", 139: "netbios-ssn", 143: "imap",
	161: "snmp", 162: "snmptrap", 389: "ldap", 443: "https", 445: "microsoft-ds",
	465: "smtps", 514: "syslog", 515: "printer", 548: "afp", 587: "submission",
	631: "ipp", 636: "ldaps", 993: "imaps", 995: "pop3s", 1080: "socks",
	1433: "ms-sql-s", 1521: "oracle", 1723: "pptp", 1883: "mqtt", 2049: "nfs",
	2375: "docker", 2376: "docker-tls", 3128: "squid", 3306: "mysql", 3389: "rdp",
	5432: "postgresql", 5672: "amqp", 5900: "vnc", 6379: "redis", 8080: "http-alt",
	8443: "https-alt", 8883: "mqtt-tls", 9090: "prometheus", 9200: "elasticsearch",
	11211: "memcached", 27017: "mongodb",
}

// serviceName returns the common service name of port, or "tcp".
func serviceName(port int) string {
	if name, ok := commonServices[port]; ok {
		return name
	}
	return "tcp"
}
