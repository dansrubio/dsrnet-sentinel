// modules/packets/pcap_test.go
// Tests for classic pcap reading, writing and protocol statistics.
// Depends only on the standard library; uses in-memory buffers, no files.
package packets

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

func sampleFrames() []Frame {
	mac := [6]byte{1}
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 53)
	binary.BigEndian.PutUint16(udp[2:4], 40000)
	return []Frame{
		{
			Time:           time.Date(2026, 12, 21, 12, 0, 0, 123456000, time.UTC),
			Data:           ethernet(mac, mac, etherTypeIPv4, ipv4Packet(protoUDP, [4]byte{10, 0, 0, 1}, [4]byte{8, 8, 8, 8}, udp)),
			OriginalLength: 60,
		},
		{
			Time: time.Date(2026, 12, 21, 12, 0, 1, 0, time.UTC),
			Data: ethernet(mac, mac, etherTypeIPv4, ipv4Packet(protoICMP, [4]byte{10, 0, 0, 1}, [4]byte{8, 8, 8, 8}, []byte{8, 0})),
		},
	}
}

func TestPCAPRoundTrip(t *testing.T) {
	frames := sampleFrames()
	var buf bytes.Buffer
	if err := WritePCAP(&buf, frames); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPCAP(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(frames) {
		t.Fatalf("got %d frames, want %d", len(got), len(frames))
	}
	for i := range frames {
		if !got[i].Time.Equal(frames[i].Time) {
			t.Errorf("frame %d time = %v, want %v", i, got[i].Time, frames[i].Time)
		}
		if !bytes.Equal(got[i].Data, frames[i].Data) {
			t.Errorf("frame %d data differs", i)
		}
		if got[i].OriginalLength != len(frames[i].Data) && frames[i].OriginalLength == 0 {
			t.Errorf("frame %d original length = %d", i, got[i].OriginalLength)
		}
	}
	if got[0].OriginalLength != 60 {
		t.Errorf("frame 0 original length = %d, want 60", got[0].OriginalLength)
	}
}

func TestPCAPBigEndianNano(t *testing.T) {
	var buf bytes.Buffer
	var h [pcapHeaderLen]byte
	binary.BigEndian.PutUint32(h[0:4], pcapMagicNano)
	binary.BigEndian.PutUint32(h[20:24], pcapLinkEther)
	buf.Write(h[:])
	var rec [pcapRecordLen]byte
	binary.BigEndian.PutUint32(rec[0:4], 100)
	binary.BigEndian.PutUint32(rec[4:8], 500)
	binary.BigEndian.PutUint32(rec[8:12], 4)
	binary.BigEndian.PutUint32(rec[12:16], 4)
	buf.Write(rec[:])
	buf.Write([]byte{1, 2, 3, 4})
	got, err := ReadPCAP(&buf)
	if err != nil || len(got) != 1 {
		t.Fatalf("ReadPCAP = %v, %v", got, err)
	}
	want := time.Unix(100, 500).UTC()
	if !got[0].Time.Equal(want) {
		t.Errorf("time = %v, want %v", got[0].Time, want)
	}
}

func TestPCAPErrors(t *testing.T) {
	if _, err := ReadPCAP(bytes.NewReader([]byte{1, 2, 3})); err == nil {
		t.Error("short header: expected error")
	}
	bad := make([]byte, pcapHeaderLen)
	copy(bad, []byte("not a pcap file at all...."))
	if _, err := ReadPCAP(bytes.NewReader(bad)); err == nil {
		t.Error("bad magic: expected error")
	}
	var h [pcapHeaderLen]byte
	binary.LittleEndian.PutUint32(h[0:4], pcapMagicMicro)
	binary.LittleEndian.PutUint32(h[20:24], 113)
	if _, err := ReadPCAP(bytes.NewReader(h[:])); !errors.Is(err, ErrUnsupportedLinkType) {
		t.Errorf("link type error = %v", err)
	}
	// Record with captured length beyond the limit.
	binary.LittleEndian.PutUint32(h[20:24], pcapLinkEther)
	var rec [pcapRecordLen]byte
	binary.LittleEndian.PutUint32(rec[8:12], maxRecordBytes+1)
	payload := append(h[:], rec[:]...)
	if _, err := ReadPCAP(bytes.NewReader(payload)); err == nil {
		t.Error("oversized record: expected error")
	}
	// Truncated record data.
	binary.LittleEndian.PutUint32(rec[8:12], 10)
	payload = append(h[:], rec[:]...)
	payload = append(payload, 1, 2)
	if _, err := ReadPCAP(bytes.NewReader(payload)); err == nil {
		t.Error("truncated data: expected error")
	}
}

func TestSummarize(t *testing.T) {
	frames := sampleFrames()
	sum := Summarize(frames)
	if sum.TotalPackets != 2 {
		t.Errorf("total packets = %d, want 2", sum.TotalPackets)
	}
	wantBytes := uint64(frames[0].OriginalLength + len(frames[1].Data))
	if sum.TotalBytes != wantBytes {
		t.Errorf("total bytes = %d, want %d", sum.TotalBytes, wantBytes)
	}
	if len(sum.Protocols) != 2 {
		t.Fatalf("protocols = %+v", sum.Protocols)
	}
	if sum.Protocols[0].Protocol != "UDP" || sum.Protocols[0].Bytes != 60 {
		t.Errorf("first protocol = %+v, want UDP 60 bytes", sum.Protocols[0])
	}
	if sum.Protocols[1].Protocol != "ICMP" {
		t.Errorf("second protocol = %+v, want ICMP", sum.Protocols[1])
	}
	empty := Summarize(nil)
	if empty.TotalPackets != 0 || empty.Protocols == nil {
		t.Errorf("empty summary = %+v", empty)
	}
}
