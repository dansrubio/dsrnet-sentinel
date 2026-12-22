// modules/diagnostics/whois.go
// Pure-Go Whois client over TCP port 43 with one level of IANA referral.
// Used by the GUI diagnostics page; depends on the standard library only.

package diagnostics

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	defaultWhoisServer    = "whois.iana.org"
	defaultWhoisTimeout   = 10 * time.Second
	defaultWhoisMaxBytes  = 256 << 10
	defaultWhoisReferrals = 2
	whoisPort             = "43"
)

// WhoisClient queries Whois servers over TCP.
type WhoisClient struct {
	Dial          func(ctx context.Context, network, address string) (net.Conn, error)
	Timeout       time.Duration
	MaxBytes      int64
	InitialServer string
	MaxReferrals  int
}

// WhoisResult is the final response and the server that produced it.
type WhoisResult struct {
	Query  string
	Server string
	Text   string
}

// NewWhoisClient returns a client with a 10s timeout and IANA referral.
func NewWhoisClient() *WhoisClient {
	return &WhoisClient{
		Timeout:       defaultWhoisTimeout,
		MaxBytes:      defaultWhoisMaxBytes,
		InitialServer: defaultWhoisServer,
		MaxReferrals:  defaultWhoisReferrals,
	}
}

// Lookup queries the initial server and follows its referral, if any.
func (c *WhoisClient) Lookup(ctx context.Context, query string) (WhoisResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return WhoisResult{}, fmt.Errorf("whois: empty query")
	}
	if strings.ContainsAny(query, " \t\r\n\x00") {
		return WhoisResult{}, fmt.Errorf("whois: invalid query %q", query)
	}
	if c == nil {
		return WhoisResult{}, fmt.Errorf("whois %s: no client", query)
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultWhoisTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	server := strings.TrimSpace(c.InitialServer)
	if server == "" {
		server = defaultWhoisServer
	}
	maxBytes := c.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultWhoisMaxBytes
	}
	maxReferrals := c.MaxReferrals
	if maxReferrals <= 0 {
		maxReferrals = defaultWhoisReferrals
	}
	dial := c.Dial
	if dial == nil {
		dialer := &net.Dialer{}
		dial = dialer.DialContext
	}
	visited := make(map[string]struct{})
	var text string
	for step := 0; step <= maxReferrals; step++ {
		if err := ctx.Err(); err != nil {
			return WhoisResult{}, fmt.Errorf("whois %s: %w", query, err)
		}
		visited[strings.ToLower(server)] = struct{}{}
		body, err := queryWhois(runCtx, dial, server, query, maxBytes)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return WhoisResult{}, fmt.Errorf("whois %s: %w", query, ctxErr)
			}
			return WhoisResult{}, fmt.Errorf("whois %s via %s: %w", query, server, err)
		}
		text = body
		referral := parseWhoisReferral(body)
		if referral == "" {
			break
		}
		if _, seen := visited[strings.ToLower(referral)]; seen {
			break
		}
		server = referral
	}
	return WhoisResult{Query: query, Server: server, Text: strings.TrimSpace(text)}, nil
}

// queryWhois sends the query to server and reads at most maxBytes of answer.
func queryWhois(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error),
	server, query string, maxBytes int64) (string, error) {
	addr := net.JoinHostPort(server, whoisPort)
	conn, err := dial(ctx, "tcp", addr)
	if err != nil {
		return "", fmt.Errorf("dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, query+"\r\n"); err != nil {
		return "", fmt.Errorf("write query: %w", err)
	}
	body, err := io.ReadAll(io.LimitReader(conn, maxBytes))
	if err != nil {
		return "", fmt.Errorf("read answer: %w", err)
	}
	return string(body), nil
}

// parseWhoisReferral returns the first refer: or whois: server in body.
func parseWhoisReferral(body string) string {
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		lower := strings.ToLower(line)
		var value string
		switch {
		case strings.HasPrefix(lower, "refer:"):
			value = strings.TrimSpace(line[len("refer:"):])
		case strings.HasPrefix(lower, "whois:"):
			value = strings.TrimSpace(line[len("whois:"):])
		default:
			continue
		}
		value = strings.TrimPrefix(strings.TrimPrefix(value, "whois://"), "rwhois://")
		value = strings.TrimSuffix(value, "/")
		if validWhoisServer(value) {
			return value
		}
	}
	return ""
}

// validWhoisServer accepts plain host names (letters, digits, dots, hyphens).
func validWhoisServer(server string) bool {
	if server == "" || len(server) > 253 || !strings.Contains(server, ".") {
		return false
	}
	for _, r := range server {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '.' || r == '-' {
			continue
		}
		return false
	}
	return !strings.HasPrefix(server, ".") && !strings.HasSuffix(server, ".") &&
		!strings.Contains(server, "..")
}
