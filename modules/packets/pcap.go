// modules/packets/pcap.go
// Classic libpcap file reading and writing for captured Ethernet frames.
// Used by modules/app (PCAP Manager) and tests; depends only on the standard library.
package packets

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// PCAP format constants.
const (
	pcapMagicMicro = 0xa1b2c3d4
	pcapMagicNano  = 0xa1b23c4d
	pcapHeaderLen  = 24
	pcapRecordLen  = 16
	pcapLinkEther  = 1
	pcapSnapLen    = 262144
	pcapVersionMaj = 2
	pcapVersionMin = 4
	// maxRecordBytes bounds one record so a corrupt header cannot allocate
	// unbounded memory.
	maxRecordBytes = 16 << 20
)

// ErrUnsupportedLinkType reports a pcap file that is not Ethernet.
var ErrUnsupportedLinkType = errors.New("pcap: unsupported link type")

// WritePCAP writes frames as a classic little-endian microsecond pcap file
// with Ethernet link type.
func WritePCAP(w io.Writer, frames []Frame) error {
	var header [pcapHeaderLen]byte
	binary.LittleEndian.PutUint32(header[0:4], pcapMagicMicro)
	binary.LittleEndian.PutUint16(header[4:6], pcapVersionMaj)
	binary.LittleEndian.PutUint16(header[6:8], pcapVersionMin)
	binary.LittleEndian.PutUint32(header[16:20], pcapSnapLen)
	binary.LittleEndian.PutUint32(header[20:24], pcapLinkEther)
	if _, err := w.Write(header[:]); err != nil {
		return fmt.Errorf("pcap: write header: %w", err)
	}
	var rec [pcapRecordLen]byte
	for i, f := range frames {
		at := f.Time
		if at.IsZero() {
			at = time.Unix(0, 0).UTC()
		}
		sec := at.Unix()
		if sec < 0 {
			sec = 0
		}
		usec := at.Nanosecond() / 1000
		orig := f.OriginalLength
		if orig < len(f.Data) {
			orig = len(f.Data)
		}
		binary.LittleEndian.PutUint32(rec[0:4], uint32(sec))
		binary.LittleEndian.PutUint32(rec[4:8], uint32(usec))
		binary.LittleEndian.PutUint32(rec[8:12], uint32(len(f.Data)))
		binary.LittleEndian.PutUint32(rec[12:16], uint32(orig))
		if _, err := w.Write(rec[:]); err != nil {
			return fmt.Errorf("pcap: write record %d: %w", i, err)
		}
		if _, err := w.Write(f.Data); err != nil {
			return fmt.Errorf("pcap: write record %d data: %w", i, err)
		}
	}
	return nil
}

// ReadPCAP reads a classic pcap file (microsecond or nanosecond timestamps,
// either byte order) and returns its Ethernet frames.
func ReadPCAP(r io.Reader) ([]Frame, error) {
	var header [pcapHeaderLen]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, fmt.Errorf("pcap: read header: %w", err)
	}
	var order binary.ByteOrder
	var nanos bool
	switch {
	case header[0] == 0xa1 && header[1] == 0xb2 && header[2] == 0xc3 && header[3] == 0xd4:
		order, nanos = binary.BigEndian, false
	case header[0] == 0xd4 && header[1] == 0xc3 && header[2] == 0xb2 && header[3] == 0xa1:
		order, nanos = binary.LittleEndian, false
	case header[0] == 0xa1 && header[1] == 0xb2 && header[2] == 0x3c && header[3] == 0x4d:
		order, nanos = binary.BigEndian, true
	case header[0] == 0x4d && header[1] == 0x3c && header[2] == 0xb2 && header[3] == 0xa1:
		order, nanos = binary.LittleEndian, true
	default:
		return nil, fmt.Errorf("pcap: unrecognised magic %x", header[0:4])
	}
	link := order.Uint32(header[20:24])
	if link != pcapLinkEther {
		return nil, fmt.Errorf("%w: %d", ErrUnsupportedLinkType, link)
	}
	frames := make([]Frame, 0)
	var rec [pcapRecordLen]byte
	for n := 0; ; n++ {
		if _, err := io.ReadFull(r, rec[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return frames, nil
			}
			return nil, fmt.Errorf("pcap: read record %d header: %w", n, err)
		}
		sec := int64(order.Uint32(rec[0:4]))
		frac := int64(order.Uint32(rec[4:8]))
		incl := int(order.Uint32(rec[8:12]))
		orig := int(order.Uint32(rec[12:16]))
		if incl < 0 || incl > maxRecordBytes {
			return nil, fmt.Errorf("pcap: record %d captured length %d is out of range", n, incl)
		}
		if orig < incl {
			orig = incl
		}
		data := make([]byte, incl)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, fmt.Errorf("pcap: read record %d data: %w", n, err)
		}
		ns := frac
		if !nanos {
			ns = frac * 1000
		}
		frames = append(frames, Frame{
			Time:           time.Unix(sec, ns).UTC(),
			Data:           data,
			OriginalLength: orig,
		})
	}
}
