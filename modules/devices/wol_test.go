// modules/devices/wol_test.go
// Tests for MAC parsing and the Wake-on-LAN magic packet.
// Run by developers and CI; depends on modules/devices only.

package devices

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"
)

func TestParseMAC(t *testing.T) {
	cases := map[string]string{
		"aa:bb:cc:dd:ee:ff":     "aa:bb:cc:dd:ee:ff",
		"AA:BB:CC:DD:EE:FF":     "aa:bb:cc:dd:ee:ff",
		"aa-bb-cc-dd-ee-ff":     "aa:bb:cc:dd:ee:ff",
		"aabbccddeeff":          "aa:bb:cc:dd:ee:ff",
		"AABBCCDDEEFF":          "aa:bb:cc:dd:ee:ff",
		"  aa:bb:cc:dd:ee:ff  ": "aa:bb:cc:dd:ee:ff",
	}
	for in, want := range cases {
		hw, err := ParseMAC(in)
		if err != nil {
			t.Errorf("ParseMAC(%q): %v", in, err)
			continue
		}
		if hw.String() != want {
			t.Errorf("ParseMAC(%q) = %s, want %s", in, hw, want)
		}
	}
	for _, in := range []string{"", "aa:bb:cc", "zz:bb:cc:dd:ee:ff", "aabbcc"} {
		if _, err := ParseMAC(in); err == nil {
			t.Errorf("ParseMAC(%q) err = nil, want invalid MAC", in)
		}
	}
}

func TestMagicPacket(t *testing.T) {
	mac, _ := ParseMAC("aa:bb:cc:dd:ee:ff")
	packet, err := MagicPacket(mac)
	if err != nil {
		t.Fatal(err)
	}
	if len(packet) != 102 {
		t.Fatalf("len = %d, want 102", len(packet))
	}
	for i := 0; i < 6; i++ {
		if packet[i] != 0xFF {
			t.Errorf("byte %d = %#x, want 0xff", i, packet[i])
		}
	}
	want := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	for i := 0; i < 16; i++ {
		want = append(want, mac...)
	}
	if !bytes.Equal(packet, want) {
		t.Error("packet does not match 6xFF + 16xMAC")
	}
	if _, err := MagicPacket(net.HardwareAddr{1, 2, 3}); err == nil {
		t.Error("MagicPacket(short) err = nil, want error")
	}
}

func TestSendWoLToLoopbackListener(t *testing.T) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	port := conn.LocalAddr().(*net.UDPAddr).Port

	mac, _ := ParseMAC("aa:bb:cc:dd:ee:ff")
	if err := SendWoL(context.Background(), mac, "127.0.0.1", port); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	n, _, err := conn.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := MagicPacket(mac)
	if n != 102 || !bytes.Equal(buf[:n], want) {
		t.Errorf("received %d bytes, want the exact 102-byte magic packet", n)
	}
}

func TestSendWoLRejectsBadBroadcast(t *testing.T) {
	mac, _ := ParseMAC("aa:bb:cc:dd:ee:ff")
	if err := SendWoL(context.Background(), mac, "not-an-ip", 9); err == nil {
		t.Error("err = nil, want invalid broadcast address")
	}
}
