// modules/app/diagnostics_test.go
// Unit tests for the diagnostics result formatters and text clipping.
// Used by go test; depends on modules/diagnostics, modules/geo, modules/domain and the standard library.
package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/diagnostics"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
)

func TestDiagPingTrace(t *testing.T) {
	ping := langES.pingResult(domain.PingStats{
		Target: "1.1.1.1", Sent: 4, Received: 4, LossPercent: 0,
		RTTMin: 10 * time.Millisecond, RTTMean: 12 * time.Millisecond,
		RTTMax: 15 * time.Millisecond, Jitter: 2 * time.Millisecond, Method: "icmp-raw",
	})
	for _, want := range []string{"Enviados: 4", "Pérdida: 0,0 %", "Media: 12,0 ms", "icmp-raw"} {
		if !strings.Contains(ping, want) {
			t.Errorf("pingResult missing %q: %q", want, ping)
		}
	}
	trace := langES.traceResult(domain.TraceResult{
		Target: "example.com", Reached: true,
		Hops: []domain.TraceHop{
			{TTL: 1, Address: "192.168.1.1", RTT: 2 * time.Millisecond},
			{TTL: 2, Timeout: true},
			{TTL: 3, Address: "93.184.216.34", Host: "example.com", RTT: 20 * time.Millisecond},
		},
	})
	for _, want := range []string{"Alcanzado: sí", "1. 192.168.1.1 · 2,0 ms", "2. sin respuesta",
		"3. example.com (93.184.216.34) · 20,0 ms"} {
		if !strings.Contains(trace, want) {
			t.Errorf("traceResult missing %q: %q", want, trace)
		}
	}
}

func TestDiagDNSWhois(t *testing.T) {
	dns := langEN.dnsResult(diagnostics.DNSResult{
		Host: "example.com", Duration: 5 * time.Millisecond,
		Records: []diagnostics.DNSRecord{{Type: "A", Value: "93.184.216.34"}},
	})
	for _, want := range []string{"Server: system", "A     93.184.216.34"} {
		if !strings.Contains(dns, want) {
			t.Errorf("dnsResult missing %q: %q", want, dns)
		}
	}
	whois := langES.whoisResult(diagnostics.WhoisResult{
		Query: "example.com", Server: "whois.example", Text: "  Domain: EXAMPLE.COM\n",
	})
	if !strings.Contains(whois, "Consulta: example.com · Servidor: whois.example") ||
		!strings.Contains(whois, "Domain: EXAMPLE.COM") {
		t.Errorf("whoisResult = %q", whois)
	}
}

func TestDiagPortsSpeed(t *testing.T) {
	ports := langES.portsResult(diagnostics.PortScanResult{
		Host: "127.0.0.1", Duration: 20 * time.Millisecond, Open: 1,
		Ports: []diagnostics.PortResult{
			{Port: 22, Open: true, Service: "ssh", Banner: "SSH-2.0-OpenSSH"},
			{Port: 80, Service: "http"},
		},
	})
	for _, want := range []string{"Abiertos: 1", "22/tcp  ssh · SSH-2.0-OpenSSH"} {
		if !strings.Contains(ports, want) {
			t.Errorf("portsResult missing %q: %q", want, ports)
		}
	}
	if strings.Contains(ports, "80/tcp") {
		t.Errorf("portsResult listed closed port: %q", ports)
	}
	none := langEN.portsResult(diagnostics.PortScanResult{Host: "127.0.0.1", Ports: make([]diagnostics.PortResult, 2)})
	if !strings.Contains(none, "No open TCP ports.") {
		t.Errorf("portsResult none = %q", none)
	}
	speed := langES.speedResult(diagnostics.SpeedResult{
		DownloadMbps: 95.5, UploadMbps: 20.25, Latency: 12 * time.Millisecond,
		Jitter: 3 * time.Millisecond, DownloadBytes: 1 << 20, UploadBytes: 1 << 19,
		Duration: 9 * time.Second,
	})
	for _, want := range []string{"Descarga: 95,50 Mbps", "Subida: 20,25 Mbps", "Latencia: 12,0 ms"} {
		if !strings.Contains(speed, want) {
			t.Errorf("speedResult missing %q: %q", want, speed)
		}
	}
}

func TestDiagTLSHTTP(t *testing.T) {
	tls := langEN.tlsResult(diagnostics.TLSResult{
		Host: "example.com", Address: "93.184.216.34:443", Version: "TLS 1.3", Cipher: "AES_128_GCM",
		Verified: true, Duration: 30 * time.Millisecond,
		Certificates: []diagnostics.TLSCertificate{{
			Subject: "CN=example.com", Issuer: "CN=Test CA",
			DNSNames: []string{"example.com"}, SignatureAlgorithm: "SHA256-RSA",
			NotBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			NotAfter:  time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), DaysLeft: 365,
		}},
	})
	for _, want := range []string{"Verified: yes", "Certificate 1: CN=example.com", "Issuer: CN=Test CA",
		"DNS names: example.com", "Signature: SHA256-RSA · CA: no"} {
		if !strings.Contains(tls, want) {
			t.Errorf("tlsResult missing %q: %q", want, tls)
		}
	}
	httpRes := langES.httpResult(diagnostics.HTTPHeaderResult{
		Proto: "HTTP/2.0", Status: 200, StatusText: "OK", FinalURL: "https://example.com/",
		Redirects: []string{"https://example.com/"}, Duration: 40 * time.Millisecond, TLS: true,
		Headers: http.Header{"X-Test": {"a", "b"}, "Content-Type": {"text/html"}},
	})
	for _, want := range []string{"HTTP/2.0 200 · OK", "TLS: sí", "Redirección: https://example.com/",
		"Content-Type: text/html", "X-Test: a", "X-Test: b"} {
		if !strings.Contains(httpRes, want) {
			t.Errorf("httpResult missing %q: %q", want, httpRes)
		}
	}
	if strings.Index(httpRes, "Content-Type") > strings.Index(httpRes, "X-Test") {
		t.Errorf("httpResult headers not sorted: %q", httpRes)
	}
}

func TestDiagGeoAndClip(t *testing.T) {
	info := geo.GeoInfo{
		IP: "8.8.8.8", City: "Mountain View", Region: "California", Country: "United States",
		CountryCode: "US", ASN: "AS15169", Org: "Google LLC", ISP: "Google",
		Latitude: 37.4, Longitude: -122.1, Timezone: geo.Timezone{ID: "America/Los_Angeles"},
	}
	full := langES.geoResult(info, true)
	for _, want := range []string{"Ciudad: Mountain View", "ASN: AS15169", "Coordenadas: 37,4000, -122,1000"} {
		if !strings.Contains(full, want) {
			t.Errorf("geoResult full missing %q: %q", want, full)
		}
	}
	hidden := langES.geoResult(info, false)
	if strings.Contains(hidden, "Mountain View") || !strings.Contains(hidden, "privacy.geo") ||
		!strings.Contains(hidden, "ASN: AS15169") {
		t.Errorf("geoResult hidden = %q", hidden)
	}
	if got := clipText("abcdef", 3); got != "abc\n…" {
		t.Errorf("clipText = %q", got)
	}
	if got := clipText("abc", 5); got != "abc" {
		t.Errorf("clipText short = %q", got)
	}
}
