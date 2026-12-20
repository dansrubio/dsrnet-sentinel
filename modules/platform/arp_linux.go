// modules/platform/arp_linux.go
// Linux ARP scanner that tries arp-scan, ip neigh and /proc/net/arp in order.
// Used by the Linux Detect wiring; depends on modules/domain and the standard library only.

//go:build linux

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// arpAttemptTimeout bounds every single discovery attempt.
const arpAttemptTimeout = 5 * time.Second

// LinuxARPScanner lists reachable LAN devices on Linux.
type LinuxARPScanner struct{}

// NewLinuxARPScanner builds the Linux ARP scanner.
func NewLinuxARPScanner() *LinuxARPScanner { return &LinuxARPScanner{} }

// Compile-time check that LinuxARPScanner implements ARPScanner.
var _ ARPScanner = (*LinuxARPScanner)(nil)

// arpAttempt is one discovery method. iface may be empty for all interfaces.
type arpAttempt func(ctx context.Context, iface string) ([]domain.Device, error)

// Scan lists the devices reachable through iface (all interfaces when empty).
// Methods are tried in order: arp-scan, ip -j neigh show, /proc/net/arp.
func (s *LinuxARPScanner) Scan(ctx context.Context, iface string) ([]domain.Device, error) {
	attempts := []arpAttempt{arpScanAttempt, ipNeighAttempt, procArpAttempt}
	devices, err := scanAll(ctx, attempts, iface)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range devices {
		if devices[i].Iface == "" {
			devices[i].Iface = iface
		}
		devices[i].FirstSeen = now
		devices[i].LastSeen = now
		devices[i].Present = true
	}
	return devices, nil
}

// scanAll runs each attempt with its own timeout until one succeeds.
func scanAll(ctx context.Context, attempts []arpAttempt, iface string) ([]domain.Device, error) {
	var firstErr error
	for _, attempt := range attempts {
		attemptCtx, cancel := context.WithTimeout(ctx, arpAttemptTimeout)
		devices, err := attempt(attemptCtx, iface)
		cancel()
		if err == nil {
			return dedupDevices(devices), nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, fmt.Errorf("arp scan: all methods failed: %w", firstErr)
}

func arpScanAttempt(ctx context.Context, iface string) ([]domain.Device, error) {
	args := []string{"--localnet", "--plain"}
	if iface != "" {
		args = append(args, "--interface="+iface)
	}
	out, err := runCommand(ctx, "arp-scan", args...)
	if err != nil {
		return nil, err
	}
	return parseArpScan(out)
}

func ipNeighAttempt(ctx context.Context, iface string) ([]domain.Device, error) {
	args := []string{"-j", "neigh", "show"}
	if iface != "" {
		args = append(args, "dev", iface)
	}
	out, err := runCommand(ctx, "ip", args...)
	if err != nil {
		return nil, err
	}
	return parseIPNeigh(out)
}

func procArpAttempt(ctx context.Context, _ string) ([]domain.Device, error) {
	f, err := os.Open("/proc/net/arp")
	if err != nil {
		return nil, fmt.Errorf("arp scan: /proc/net/arp: %w", err)
	}
	defer func() { _ = f.Close() }()
	return parseProcNetArp(f)
}

// runCommand runs a system binary, resolving it also under /usr/sbin and /sbin.
func runCommand(ctx context.Context, name string, args ...string) (io.Reader, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		for _, dir := range []string{"/usr/sbin", "/sbin"} {
			candidate := dir + "/" + name
			if _, statErr := os.Stat(candidate); statErr == nil {
				path = candidate
				err = nil
				break
			}
		}
		if err != nil {
			return nil, fmt.Errorf("arp scan: %s: %w", name, err)
		}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = commandEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("arp scan: %s: %w: %s", name, err, detail)
		}
		return nil, fmt.Errorf("arp scan: %s: %w", name, err)
	}
	return bytes.NewReader(out), nil
}

// commandEnv returns the environment with PATH extended to find system binaries.
func commandEnv() []string {
	env := os.Environ()
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			if !strings.Contains(kv, "/usr/sbin") {
				env[i] = kv + ":/usr/sbin:/sbin"
			}
			return env
		}
	}
	return append(env, "PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin")
}

// parseArpScan parses the --plain output of arp-scan: IP<TAB>MAC<TAB>Vendor.
func parseArpScan(r io.Reader) ([]domain.Device, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("arp scan: read arp-scan output: %w", err)
	}
	var devices []domain.Device
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			// Tolerate space separated output as a fallback.
			fields = strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
		}
		ip := strings.TrimSpace(fields[0])
		mac, ok := normalizeMAC(fields[1])
		if ip == "" || !ok {
			continue
		}
		vendor := strings.TrimSpace(strings.Join(fields[2:], " "))
		devices = append(devices, domain.Device{IP: ip, MAC: mac, Vendor: vendor})
	}
	return devices, nil
}

// ipNeighEntry is one element of the JSON output of "ip -j neigh show".
type ipNeighEntry struct {
	Dst    string `json:"dst"`
	Dev    string `json:"dev"`
	LLAddr string `json:"lladdr"`
	State  string `json:"state"`
}

// parseIPNeigh parses "ip -j neigh show" JSON, keeping reachable states only.
func parseIPNeigh(r io.Reader) ([]domain.Device, error) {
	var entries []ipNeighEntry
	if err := json.NewDecoder(r).Decode(&entries); err != nil {
		return nil, fmt.Errorf("arp scan: parse ip neigh output: %w", err)
	}
	var devices []domain.Device
	for _, e := range entries {
		if e.Dst == "" || e.LLAddr == "" {
			continue
		}
		switch strings.ToUpper(e.State) {
		case "REACHABLE", "STALE", "DELAY", "PROBE", "PERMANENT":
		default:
			continue
		}
		mac, ok := normalizeMAC(e.LLAddr)
		if !ok {
			continue
		}
		devices = append(devices, domain.Device{IP: e.Dst, MAC: mac, Iface: e.Dev})
	}
	return devices, nil
}

// parseProcNetArp parses /proc/net/arp. Only complete entries (flags&0x2) are kept.
func parseProcNetArp(r io.Reader) ([]domain.Device, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("arp scan: read /proc/net/arp: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	var devices []domain.Device
	for i, line := range lines {
		if i == 0 {
			continue // header
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		flags, err := strconv.ParseUint(fields[2], 0, 32)
		if err != nil || flags&0x2 == 0 {
			continue
		}
		mac, ok := normalizeMAC(fields[3])
		if !ok || fields[0] == "" {
			continue
		}
		devices = append(devices, domain.Device{IP: fields[0], MAC: mac, Iface: fields[5]})
	}
	return devices, nil
}

// normalizeMAC returns the canonical lowercase colon form of a 6-byte MAC.
func normalizeMAC(s string) (string, bool) {
	hw, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(hw) != 6 {
		return "", false
	}
	return hw.String(), true
}

// dedupDevices removes repeated MACs, keeping the last entry at the first position.
func dedupDevices(devices []domain.Device) []domain.Device {
	index := make(map[string]int, len(devices))
	out := devices[:0]
	for _, d := range devices {
		key := strings.ToLower(strings.TrimSpace(d.MAC))
		if pos, seen := index[key]; seen {
			out[pos] = d
			continue
		}
		index[key] = len(out)
		out = append(out, d)
	}
	return out
}
