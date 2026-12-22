// modules/diagnostics/whois_test.go
// Fixture tests for the Whois client and referral parser.
// Run by developers and CI; depends on modules/diagnostics and the standard library.

package diagnostics

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// pipeDial returns a Dial function that answers each server with a canned body.
func pipeDial(bodies map[string]string, mu *sync.Mutex, seen *[]string) func(
	context.Context, string, string) (net.Conn, error) {
	return func(_ context.Context, _, address string) (net.Conn, error) {
		mu.Lock()
		*seen = append(*seen, address)
		body := bodies[address]
		mu.Unlock()
		client, server := net.Pipe()
		go func() {
			defer func() { _ = server.Close() }()
			_, _ = bufio.NewReader(server).ReadString('\n')
			_, _ = io.WriteString(server, body)
		}()
		return client, nil
	}
}

func TestWhoisFollowsReferral(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	bodies := map[string]string{
		"whois.iana.org:43": "domain: ORG\r\nrefer: whois.pir.org\r\n",
		"whois.pir.org:43":  "Domain Name: EXAMPLE.ORG\r\nRegistrar: Test\r\n",
	}
	client := NewWhoisClient()
	client.Timeout = time.Second
	client.Dial = pipeDial(bodies, &mu, &seen)
	res, err := client.Lookup(context.Background(), "example.org")
	if err != nil {
		t.Fatal(err)
	}
	if res.Server != "whois.pir.org" {
		t.Errorf("Server = %q, want whois.pir.org", res.Server)
	}
	if !strings.Contains(res.Text, "Domain Name: EXAMPLE.ORG") {
		t.Errorf("Text = %q", res.Text)
	}
	if len(seen) != 2 {
		t.Errorf("queries = %v, want 2", seen)
	}
}

func TestParseWhoisReferral(t *testing.T) {
	tests := []struct {
		body string
		want string
	}{
		{"refer: whois.arin.net\n", "whois.arin.net"},
		{"Whois: whois.verisign-grs.com/\n", "whois.verisign-grs.com"},
		{"whois: whois://whois.ripe.net\n", "whois.ripe.net"},
		{"no referral here\n", ""},
		{"refer: not a host\n", ""},
	}
	for _, tt := range tests {
		if got := parseWhoisReferral(tt.body); got != tt.want {
			t.Errorf("parseWhoisReferral(%q) = %q, want %q", tt.body, got, tt.want)
		}
	}
}

func TestWhoisRejectsInvalidQuery(t *testing.T) {
	if _, err := NewWhoisClient().Lookup(context.Background(), "bad host"); err == nil {
		t.Fatal("expected an error for a query with spaces")
	}
	if _, err := NewWhoisClient().Lookup(context.Background(), ""); err == nil {
		t.Fatal("expected an error for an empty query")
	}
}
