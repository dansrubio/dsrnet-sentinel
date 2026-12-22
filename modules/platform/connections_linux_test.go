// modules/platform/connections_linux_test.go
// Tests for the socket tables and owner lookup against fixtures and a temporary /proc tree.
// Run by make test on Linux; depends on modules/domain, modules/platform and the standard library.

//go:build linux

package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func readFixtureText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseProcNetTableTCP(t *testing.T) {
	got := parseProcNetTable("tcp", readFixtureText(t, "proc_net_tcp"))
	want := []domain.Connection{
		{Protocol: "tcp", LocalIP: "127.0.0.1", LocalPort: 53, RemoteIP: "0.0.0.0",
			RemotePort: 0, State: "LISTEN", UID: 102, Inode: 20001},
		{Protocol: "tcp", LocalIP: "192.168.1.1", LocalPort: 40000, RemoteIP: "8.8.8.8",
			RemotePort: 443, State: "ESTABLISHED", UID: 1000, Inode: 20002},
		{Protocol: "tcp", LocalIP: "127.0.0.1", LocalPort: 8080, RemoteIP: "127.0.0.1",
			RemotePort: 80, State: "TIME_WAIT", UID: 0, Inode: 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseProcNetTableTCP6(t *testing.T) {
	got := parseProcNetTable("tcp6", readFixtureText(t, "proc_net_tcp6"))
	want := []domain.Connection{
		{Protocol: "tcp6", LocalIP: "::1", LocalPort: 80, RemoteIP: "::",
			RemotePort: 0, State: "LISTEN", UID: 0, Inode: 20003},
		{Protocol: "tcp6", LocalIP: "::1", LocalPort: 41394, RemoteIP: "::1",
			RemotePort: 443, State: "ESTABLISHED", UID: 1000, Inode: 20004},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseProcNetTableUDP(t *testing.T) {
	got := parseProcNetTable("udp", readFixtureText(t, "proc_net_udp"))
	want := []domain.Connection{
		{Protocol: "udp", LocalIP: "0.0.0.0", LocalPort: 5353, RemoteIP: "0.0.0.0",
			RemotePort: 0, State: "UNCONN", UID: 1000, Inode: 20005},
		{Protocol: "udp", LocalIP: "127.0.0.1", LocalPort: 53, RemoteIP: "8.8.8.8",
			RemotePort: 53, State: "ESTABLISHED", UID: 1000, Inode: 20006},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	got6 := parseProcNetTable("udp6", readFixtureText(t, "proc_net_udp6"))
	if len(got6) != 1 || got6[0].LocalIP != "::" || got6[0].LocalPort != 5353 ||
		got6[0].State != "UNCONN" {
		t.Errorf("udp6 = %+v", got6)
	}
}

func TestParseProcNetTableSkipsMalformed(t *testing.T) {
	header := "sl local_address rem_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode\n"
	content := header +
		"0: short line\n" +
		"1: zz:0035 00000000:0000 0A 0:0 0:0 0 102 0 20001\n" +
		"2: 0100007F:zzzz 00000000:0000 0A 0:0 0:0 0 102 0 20001\n" +
		"3: 0100007F:0035 00000000:0000 0A 0:0 0:0 0 abc 0 20001\n" +
		"4: 0100007F:0035 00000000:0000 0A 0:0 0:0 0 102 0 xyz\n" +
		"5: 0100007F:0035 00000000:0000 0A 0:0 0:0 0 102 0 20009\n"
	got := parseProcNetTable("tcp", content)
	if len(got) != 1 || got[0].Inode != 20009 {
		t.Errorf("got %+v, want only inode 20009", got)
	}
}

func TestSocketInode(t *testing.T) {
	if inode, ok := socketInode("socket:[12345]"); !ok || inode != 12345 {
		t.Errorf("socket:[12345] = %d, %v", inode, ok)
	}
	for _, link := range []string{"/dev/null", "socket:[abc]", "socket:[0]", "pipe:[99]"} {
		if _, ok := socketInode(link); ok {
			t.Errorf("%q should be rejected", link)
		}
	}
}

// writeFakeProc builds a minimal /proc tree with the given socket tables and
// one process holding a socket.
func writeFakeProc(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	netDir := filepath.Join(root, "net")
	if err := os.MkdirAll(netDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, fixture := range map[string]string{
		"tcp":  "proc_net_tcp",
		"tcp6": "proc_net_tcp6",
		"udp":  "proc_net_udp",
		"udp6": "proc_net_udp6",
	} {
		if err := os.WriteFile(filepath.Join(netDir, name), []byte(readFixtureText(t, fixture)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fdDir := filepath.Join(root, "4321", "fd")
	if err := os.MkdirAll(fdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "4321", "comm"), []byte("curl\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("socket:[20002]", filepath.Join(fdDir, "3")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", filepath.Join(fdDir, "4")); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestListConnectionsFakeProc(t *testing.T) {
	got, err := listConnections(context.Background(), writeFakeProc(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("got %d connections, want 8: %+v", len(got), got)
	}
	// Order: tcp, tcp6, udp, udp6; within tcp by local port (53 before 8080 before 40000).
	if got[0].Protocol != "tcp" || got[0].LocalPort != 53 {
		t.Errorf("first = %+v, want tcp port 53", got[0])
	}
	if got[1].Protocol != "tcp" || got[1].LocalPort != 8080 || got[2].LocalPort != 40000 {
		t.Errorf("tcp order = %+v, %+v", got[1], got[2])
	}
	est := got[2]
	if est.PID != 4321 || est.Process != "curl" {
		t.Errorf("established owner = PID %d %q, want 4321 curl", est.PID, est.Process)
	}
	if got[0].PID != 0 || got[0].Process != "" {
		t.Errorf("unowned socket = PID %d %q, want 0 empty", got[0].PID, got[0].Process)
	}
}

func TestListConnectionsMissingProc(t *testing.T) {
	_, err := listConnections(context.Background(), filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Fatal("expected an error when no socket table can be read")
	}
}

func TestListConnectionsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ListConnections(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
