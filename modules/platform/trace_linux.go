// modules/platform/trace_linux.go
// Linux traceroute/tracepath implementation of Tracer, parsing both command outputs.
// Used by Detect on Linux; depends on arp_linux.go (commandEnv), modules/domain and os/exec.

//go:build linux

package platform

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	defaultTraceMaxHops = 30
	defaultTraceTimeout = 20 * time.Second
	traceProbeWaitSecs  = 2
)

// linuxTracer runs traceroute, falling back to tracepath when traceroute is
// not installed.
type linuxTracer struct{}

var _ Tracer = (*linuxTracer)(nil)

// NewTracer returns the Linux traceroute/tracepath implementation.
func NewTracer() Tracer { return &linuxTracer{} }

// Trace follows the route to host up to maxHops hops (30 when <= 0).
func (t *linuxTracer) Trace(ctx context.Context, host string, maxHops int) (domain.TraceResult, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return domain.TraceResult{}, fmt.Errorf("trace: empty host")
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return domain.TraceResult{}, fmt.Errorf("trace: invalid host %q", host)
	}
	if maxHops <= 0 {
		maxHops = defaultTraceMaxHops
	}
	runCtx, cancel := context.WithTimeout(ctx, defaultTraceTimeout)
	defer cancel()

	args := []string{"-n", "-q", "1", "-w", strconv.Itoa(traceProbeWaitSecs),
		"-m", strconv.Itoa(maxHops), host}
	out, err := runTraceCommand(runCtx, "traceroute", args...)
	if err == nil && len(bytes.TrimSpace(out)) > 0 {
		return parseTraceroute(out, host, maxHops), nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return domain.TraceResult{}, fmt.Errorf("trace %s: %w", host, ctxErr)
	}

	tpArgs := []string{"-n", "-m", strconv.Itoa(maxHops), host}
	out, tpErr := runTraceCommand(runCtx, "tracepath", tpArgs...)
	if tpErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return domain.TraceResult{}, fmt.Errorf("trace %s: %w", host, ctxErr)
		}
		if err != nil {
			return domain.TraceResult{}, fmt.Errorf("trace %s: %w", host, err)
		}
		return domain.TraceResult{}, fmt.Errorf("trace %s: %w", host, tpErr)
	}
	return parseTracepath(out, host, maxHops), nil
}

// runTraceCommand runs one tracer binary with the extended PATH and returns its
// combined output. A non-zero exit still returns the output when available.
func runTraceCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = commandEnv()
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		if buf.Len() > 0 {
			return buf.Bytes(), nil
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// parseTraceroute parses `traceroute -n -q 1` output.
func parseTraceroute(data []byte, host string, maxHops int) domain.TraceResult {
	res := domain.TraceResult{Target: host}
	targetIP := net.ParseIP(host)
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "traceroute to ") {
			if targetIP == nil {
				if ip := tracerouteHeaderIP(line); ip != nil {
					targetIP = ip
				}
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ttl, err := strconv.Atoi(fields[0])
		if err != nil || ttl < 1 || ttl > maxHops {
			continue
		}
		hop := domain.TraceHop{TTL: ttl}
		if ip := net.ParseIP(fields[1]); ip != nil {
			hop.Address = ip.String()
			hop.RTT = parseTrailingMillis(fields[2:])
		} else if fields[1] != "*" {
			hop.Host = fields[1]
			hop.RTT = parseTrailingMillis(fields[2:])
		} else {
			hop.Timeout = true
		}
		res.Hops = append(res.Hops, hop)
		if targetIP != nil && hop.Address == targetIP.String() {
			res.Reached = true
			break
		}
	}
	return res
}

// parseTracepath parses `tracepath -n` output, keeping the first probe per hop.
func parseTracepath(data []byte, host string, maxHops int) domain.TraceResult {
	res := domain.TraceResult{Target: host}
	targetIP := net.ParseIP(host)
	seen := make(map[int]struct{})
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		ttlField, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		ttlField = strings.TrimSpace(ttlField)
		if ttlField == "" || strings.HasSuffix(ttlField, "?") {
			continue
		}
		ttl, err := strconv.Atoi(ttlField)
		if err != nil || ttl < 1 || ttl > maxHops {
			continue
		}
		if _, dup := seen[ttl]; dup {
			continue
		}
		seen[ttl] = struct{}{}
		hop := domain.TraceHop{TTL: ttl}
		fields := strings.Fields(rest)
		for _, f := range fields {
			if ip := net.ParseIP(strings.Trim(f, "[]()")); ip != nil && hop.Address == "" {
				hop.Address = ip.String()
			}
			if ms, ok := parseMillisToken(f); ok && hop.RTT == 0 {
				hop.RTT = ms
			}
		}
		if hop.Address == "" {
			hop.Timeout = true
		}
		res.Hops = append(res.Hops, hop)
		if targetIP != nil && hop.Address == targetIP.String() {
			res.Reached = true
		}
	}
	return res
}

// tracerouteHeaderIP extracts the destination IP from
// "traceroute to example.com (93.184.216.34), 30 hops max".
func tracerouteHeaderIP(line string) net.IP {
	start := strings.IndexByte(line, '(')
	end := strings.IndexByte(line, ')')
	if start < 0 || end <= start+1 {
		return nil
	}
	return net.ParseIP(strings.TrimSpace(line[start+1 : end]))
}

// parseTrailingMillis finds the numeric value before the first "ms" token.
func parseTrailingMillis(fields []string) time.Duration {
	for i, f := range fields {
		if f == "ms" && i > 0 {
			if v, err := strconv.ParseFloat(fields[i-1], 64); err == nil {
				return time.Duration(v * float64(time.Millisecond))
			}
		}
	}
	return 0
}

// parseMillisToken parses tokens such as "93.607ms" or "104.495ms".
func parseMillisToken(token string) (time.Duration, bool) {
	if !strings.HasSuffix(token, "ms") {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(token, "ms"), 64)
	if err != nil {
		return 0, false
	}
	return time.Duration(v * float64(time.Millisecond)), true
}
