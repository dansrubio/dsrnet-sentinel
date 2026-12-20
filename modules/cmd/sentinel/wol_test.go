// modules/cmd/sentinel/wol_test.go
// Tests for the "sentinel wol" command: the magic packet is captured on a real UDP socket.
// Used by go test only; depends on the fixtures of common_test.go and modules/devices.

package main

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/devices"
)

func listenWoL(t *testing.T) (*net.UDPConn, int) {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, conn.LocalAddr().(*net.UDPAddr).Port
}

func TestWolSendsMagicPacket(t *testing.T) {
	env := newTestEnv(t)
	conn, port := listenWoL(t)

	code, out, errText := execCLI(t, env, "wol", "aa:bb:cc:dd:ee:ff",
		"--broadcast", "127.0.0.1", "--port", strconv.Itoa(port), "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	payload := decodeJSON[wolPayload](t, out)
	if !payload.Sent || payload.MAC != "aa:bb:cc:dd:ee:ff" || payload.Port != port {
		t.Errorf("payload = %+v, want sent=true for aa:bb:cc:dd:ee:ff on port %d", payload, port)
	}

	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	buf := make([]byte, 2048)
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("read packet: %v", err)
	}
	mac, err := devices.ParseMAC("aa:bb:cc:dd:ee:ff")
	if err != nil {
		t.Fatal(err)
	}
	want, err := devices.MagicPacket(mac)
	if err != nil {
		t.Fatal(err)
	}
	if n != 102 || string(buf[:n]) != string(want) {
		t.Errorf("packet = %d bytes, want the exact 102-byte magic packet", n)
	}
}

func TestWolRejectsInvalidMAC(t *testing.T) {
	env := newTestEnv(t)
	code, _, errText := execCLI(t, env, "wol", "not-a-mac")
	if code != 1 || !strings.Contains(errText, "invalid MAC") {
		t.Errorf("exit code = %d (stderr: %q), want 1 with an invalid MAC message", code, errText)
	}
}

func TestWolRejectsInvalidPort(t *testing.T) {
	env := newTestEnv(t)
	code, _, errText := execCLI(t, env, "wol", "aa:bb:cc:dd:ee:ff", "--port", "0")
	if code != 1 || !strings.Contains(errText, "invalid --port") {
		t.Errorf("exit code = %d (stderr: %q), want 1 with an invalid --port message", code, errText)
	}
}
