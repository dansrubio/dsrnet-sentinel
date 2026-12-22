// modules/diagnostics/tls.go
// TLS certificate checker: handshake, certificate chain, expiry and manual verification.
// Used by the GUI diagnostics page; depends on the standard library only.

package diagnostics

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTLSTimeout = 10 * time.Second
	defaultTLSPort    = "443"
	maxReportedCerts  = 5
)

// TLSCertificate summarizes one certificate of the presented chain.
type TLSCertificate struct {
	Subject            string
	Issuer             string
	DNSNames           []string
	NotBefore          time.Time
	NotAfter           time.Time
	DaysLeft           int
	Serial             string
	SignatureAlgorithm string
	IsCA               bool
}

// TLSResult describes the TLS session and certificate chain of a target.
type TLSResult struct {
	Target       string
	Host         string
	Address      string
	Version      string
	Cipher       string
	Verified     bool
	VerifyError  string
	Certificates []TLSCertificate
	Duration     time.Duration
}

// TLSChecker inspects the TLS configuration of a host.
type TLSChecker struct {
	Timeout time.Duration
	RootCAs *x509.CertPool
}

// NewTLSChecker returns a checker with a 10s timeout and system roots.
func NewTLSChecker() *TLSChecker { return &TLSChecker{Timeout: defaultTLSTimeout} }

// Check connects to target (host, host:port or URL), performs a TLS
// handshake and manually verifies the chain against the host name.
func (c *TLSChecker) Check(ctx context.Context, target string) (TLSResult, error) {
	host, addr, err := splitTLSTarget(target)
	if err != nil {
		return TLSResult{}, err
	}
	if c == nil {
		return TLSResult{}, fmt.Errorf("tls %s: no checker", target)
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTLSTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: timeout},
		Config: &tls.Config{
			ServerName: host,
			// Verification is done below so invalid/expired certificates can
			// still be displayed with their details.
			InsecureSkipVerify: true, //nolint:gosec
		},
	}
	conn, err := dialer.DialContext(runCtx, "tcp", addr)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return TLSResult{}, fmt.Errorf("tls %s: %w", target, ctxErr)
		}
		return TLSResult{}, fmt.Errorf("tls %s: %w", target, err)
	}
	defer func() { _ = conn.Close() }()
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return TLSResult{}, fmt.Errorf("tls %s: unexpected connection type", target)
	}
	state := tlsConn.ConnectionState()
	res := TLSResult{
		Target:   target,
		Host:     host,
		Address:  addr,
		Version:  tls.VersionName(state.Version),
		Cipher:   tls.CipherSuiteName(state.CipherSuite),
		Duration: time.Since(start),
	}
	if res.Version == "" {
		res.Version = fmt.Sprintf("0x%04x", state.Version)
	}
	roots := c.RootCAs
	if roots == nil {
		roots, err = x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
	}
	if len(state.PeerCertificates) > 0 {
		leaf := state.PeerCertificates[0]
		intermediates := x509.NewCertPool()
		for _, cert := range state.PeerCertificates[1:] {
			intermediates.AddCert(cert)
		}
		_, verifyErr := leaf.Verify(x509.VerifyOptions{
			DNSName:       host,
			Roots:         roots,
			Intermediates: intermediates,
		})
		res.Verified = verifyErr == nil
		if verifyErr != nil {
			res.VerifyError = verifyErr.Error()
		}
	}
	now := time.Now()
	for i, cert := range state.PeerCertificates {
		if i >= maxReportedCerts {
			break
		}
		res.Certificates = append(res.Certificates, TLSCertificate{
			Subject:            cert.Subject.String(),
			Issuer:             cert.Issuer.String(),
			DNSNames:           append([]string(nil), cert.DNSNames...),
			NotBefore:          cert.NotBefore,
			NotAfter:           cert.NotAfter,
			DaysLeft:           int(cert.NotAfter.Sub(now).Hours() / 24),
			Serial:             cert.SerialNumber.String(),
			SignatureAlgorithm: cert.SignatureAlgorithm.String(),
			IsCA:               cert.IsCA,
		})
	}
	return res, nil
}

// splitTLSTarget normalizes host, host:port or URL inputs.
func splitTLSTarget(target string) (host, addr string, err error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", "", fmt.Errorf("tls: empty target")
	}
	if strings.ContainsAny(target, " \t\r\n") {
		return "", "", fmt.Errorf("tls: invalid target %q", target)
	}
	if strings.Contains(target, "://") {
		u, parseErr := url.Parse(target)
		if parseErr != nil || u.Hostname() == "" {
			return "", "", fmt.Errorf("tls: invalid URL %q", target)
		}
		host = u.Hostname()
		port := u.Port()
		if port == "" {
			port = defaultTLSPort
		}
		return host, net.JoinHostPort(host, port), nil
	}
	if h, port, splitErr := net.SplitHostPort(target); splitErr == nil {
		if h == "" || port == "" {
			return "", "", fmt.Errorf("tls: invalid target %q", target)
		}
		return h, net.JoinHostPort(h, port), nil
	}
	host = strings.Trim(target, "[]")
	if host == "" {
		return "", "", fmt.Errorf("tls: invalid target %q", target)
	}
	return host, net.JoinHostPort(host, defaultTLSPort), nil
}
