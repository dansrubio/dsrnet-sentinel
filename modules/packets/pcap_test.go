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
			Time: time.Date(2026, 12, 21, 12, 0, 0, 123456000, time.UTC),
			Data: ethernet(mac, mac, etherTypeIPv4,
				ipv4Packet(protoUDP, [4]byte{10, 0, 0, 1}, [4]byte{8, 8, 8, 8}, udp)),
			OriginalLength: 60,
		},
		{
			Time: time.Date(2026, 12, 21, 12, 0, 1, 0, time.UTC),
			Data: ethernet(mac, mac, etherTypeIPv4,
				ipv4Packet(protoICMP, [4]byte{10, 0, 0, 1}, [4]byte{8, 8, 8, 8}, []byte{8, 0})),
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

func TestPCAPTail(t *testing.T) {
	const count = 1200
	frames := make([]Frame, count)
	for i := range frames {
		frames[i] = Frame{
			Time:           time.Unix(int64(i), 0).UTC(),
			Data:           []byte{byte(i), byte(i >> 8)},
			OriginalLength: 60,
		}
	}
	var buf bytes.Buffer
	if err := WritePCAP(&buf, frames); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()

	got, total, err := ReadPCAPTail(bytes.NewReader(data), 500)
	if err != nil {
		t.Fatalf("ReadPCAPTail: %v", err)
	}
	if total != count || len(got) != 500 {
		t.Fatalf("tail = %d frames, total = %d; want 500 of %d", len(got), total, count)
	}
	for i, f := range got {
		want := frames[count-len(got)+i]
		if !f.Time.Equal(want.Time) || !bytes.Equal(f.Data, want.Data) || f.OriginalLength != want.OriginalLength {
			t.Errorf("tail frame %d = %+v, want %+v", i, f, want)
		}
	}

	exact, total, err := ReadPCAPTail(bytes.NewReader(data), count)
	if err != nil || total != count || len(exact) != count {
		t.Fatalf("exact keep = %d frames, total %d, err %v", len(exact), total, err)
	}
	if !bytes.Equal(exact[0].Data, frames[0].Data) {
		t.Errorf("exact keep first frame = %v, want %v", exact[0].Data, frames[0].Data)
	}

	more, total, err := ReadPCAPTail(bytes.NewReader(data), count+10)
	if err != nil || total != count || len(more) != count {
		t.Fatalf("large keep = %d frames, total %d, err %v", len(more), total, err)
	}
	if !bytes.Equal(more[count-1].Data, frames[count-1].Data) {
		t.Errorf("large keep last frame = %v, want %v", more[count-1].Data, frames[count-1].Data)
	}

	one, total, err := ReadPCAPTail(bytes.NewReader(data), 1)
	if err != nil || total != count || len(one) != 1 {
		t.Fatalf("keep one = %d frames, total %d, err %v", len(one), total, err)
	}
	if !bytes.Equal(one[0].Data, frames[count-1].Data) {
		t.Errorf("keep one frame = %v, want %v", one[0].Data, frames[count-1].Data)
	}

	none, total, err := ReadPCAPTail(bytes.NewReader(data), 0)
	if err != nil || total != count || len(none) != 0 {
		t.Fatalf("keep zero = %d frames, total %d, err %v", len(none), total, err)
	}
	if _, total, err := ReadPCAPTail(bytes.NewReader(data), -3); err != nil || total != count {
		t.Fatalf("negative keep: total %d, err %v", total, err)
	}

	var only bytes.Buffer
	if err := WritePCAP(&only, nil); err != nil {
		t.Fatal(err)
	}
	empty, total, err := ReadPCAPTail(&only, 5)
	if err != nil || total != 0 || len(empty) != 0 {
		t.Fatalf("empty pcap: %d frames, total %d, err %v", len(empty), total, err)
	}
}

func TestPCAPTailErrors(t *testing.T) {
	var h [pcapHeaderLen]byte
	binary.LittleEndian.PutUint32(h[0:4], pcapMagicMicro)
	binary.LittleEndian.PutUint32(h[20:24], pcapLinkEther)
	var rec [pcapRecordLen]byte
	binary.LittleEndian.PutUint32(rec[8:12], 4)
	binary.LittleEndian.PutUint32(rec[12:16], 4)

	good := append(append([]byte{}, h[:]...), rec[:]...)
	good = append(good, 1, 2, 3, 4)
	// Second record is truncated in its data after one complete frame.
	bad := append(append([]byte{}, good...), rec[:]...)
	bad = append(bad, 1, 2)
	if _, total, err := ReadPCAPTail(bytes.NewReader(bad), 10); err == nil || total != 1 {
		t.Errorf("truncated payload: total %d, err %v; want total 1 and error", total, err)
	}
	if _, total, err := ReadPCAPTail(bytes.NewReader(bad), 0); err == nil || total != 1 {
		t.Errorf("truncated payload (keep 0): total %d, err %v; want total 1 and error", total, err)
	}
	// Oversized captured length is rejected before allocating.
	binary.LittleEndian.PutUint32(rec[8:12], maxRecordBytes+1)
	over := append(append([]byte{}, h[:]...), rec[:]...)
	if _, _, err := ReadPCAPTail(bytes.NewReader(over), 10); err == nil {
		t.Error("oversized record: expected error")
	}
	// Unsupported link type.
	binary.LittleEndian.PutUint32(h[20:24], 113)
	if _, _, err := ReadPCAPTail(bytes.NewReader(h[:]), 10); !errors.Is(err, ErrUnsupportedLinkType) {
		t.Errorf("link type error = %v", err)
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
