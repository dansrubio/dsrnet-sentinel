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
	// unbounded memory; it covers captures far above the 256 KiB snap length.
	maxRecordBytes = 1 << 20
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

// pcapFileHeader is the parsed global header of a pcap file.
type pcapFileHeader struct {
	order binary.ByteOrder
	nanos bool
}

// readPCAPHeader reads and validates the global header of a pcap file.
func readPCAPHeader(r io.Reader) (pcapFileHeader, error) {
	var header [pcapHeaderLen]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return pcapFileHeader{}, fmt.Errorf("pcap: read header: %w", err)
	}
	var h pcapFileHeader
	switch {
	case header[0] == 0xa1 && header[1] == 0xb2 && header[2] == 0xc3 && header[3] == 0xd4:
		h.order, h.nanos = binary.BigEndian, false
	case header[0] == 0xd4 && header[1] == 0xc3 && header[2] == 0xb2 && header[3] == 0xa1:
		h.order, h.nanos = binary.LittleEndian, false
	case header[0] == 0xa1 && header[1] == 0xb2 && header[2] == 0x3c && header[3] == 0x4d:
		h.order, h.nanos = binary.BigEndian, true
	case header[0] == 0x4d && header[1] == 0x3c && header[2] == 0xb2 && header[3] == 0xa1:
		h.order, h.nanos = binary.LittleEndian, true
	default:
		return pcapFileHeader{}, fmt.Errorf("pcap: unrecognised magic %x", header[0:4])
	}
	link := h.order.Uint32(header[20:24])
	if link != pcapLinkEther {
		return pcapFileHeader{}, fmt.Errorf("%w: %d", ErrUnsupportedLinkType, link)
	}
	return h, nil
}

// pcapRecordHeader is the metadata of one record, before its payload.
type pcapRecordHeader struct {
	sec, frac  int64
	incl, orig int
}

// readPCAPRecordHeader reads and validates one record header. It returns
// io.EOF when the input ends cleanly between records.
func readPCAPRecordHeader(r io.Reader, h pcapFileHeader, n int) (pcapRecordHeader, error) {
	var rec [pcapRecordLen]byte
	if _, err := io.ReadFull(r, rec[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return pcapRecordHeader{}, io.EOF
		}
		return pcapRecordHeader{}, fmt.Errorf("pcap: read record %d header: %w", n, err)
	}
	rawIncl := h.order.Uint32(rec[8:12])
	if rawIncl > maxRecordBytes {
		return pcapRecordHeader{}, fmt.Errorf("pcap: record %d captured length %d is out of range",
			n, rawIncl)
	}
	incl := int(rawIncl)
	orig := int(h.order.Uint32(rec[12:16]))
	if orig < incl {
		orig = incl
	}
	return pcapRecordHeader{
		sec:  int64(h.order.Uint32(rec[0:4])),
		frac: int64(h.order.Uint32(rec[4:8])),
		incl: incl,
		orig: orig,
	}, nil
}

// frame builds a Frame from a record header and its payload.
func (h pcapFileHeader) frame(rec pcapRecordHeader, data []byte) Frame {
	ns := rec.frac
	if !h.nanos {
		ns = rec.frac * 1000
	}
	return Frame{
		Time:           time.Unix(rec.sec, ns).UTC(),
		Data:           data,
		OriginalLength: rec.orig,
	}
}

// ReadPCAP reads a classic pcap file (microsecond or nanosecond timestamps,
// either byte order) and returns its Ethernet frames.
func ReadPCAP(r io.Reader) ([]Frame, error) {
	h, err := readPCAPHeader(r)
	if err != nil {
		return nil, err
	}
	frames := make([]Frame, 0)
	for n := 0; ; n++ {
		rec, err := readPCAPRecordHeader(r, h, n)
		if errors.Is(err, io.EOF) {
			return frames, nil
		}
		if err != nil {
			return nil, err
		}
		data := make([]byte, rec.incl)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, fmt.Errorf("pcap: read record %d data: %w", n, err)
		}
		frames = append(frames, h.frame(rec, data))
	}
}

// ReadPCAPTail reads a classic pcap file like ReadPCAP but keeps only the
// newest keep frames in memory and returns the total number of frames read.
// Old frames are discarded while streaming, so loading a large capture only
// retains its tail instead of the whole file. A keep <= 0 counts the frames
// without keeping any. On error it returns the number of complete frames read
// before the failure.
func ReadPCAPTail(r io.Reader, keep int) ([]Frame, int, error) {
	h, err := readPCAPHeader(r)
	if err != nil {
		return nil, 0, err
	}
	if keep < 0 {
		keep = 0
	}
	var frames []Frame
	if keep > 0 {
		frames = make([]Frame, 0, keep)
	}
	head, total := 0, 0
	for n := 0; ; n++ {
		rec, err := readPCAPRecordHeader(r, h, n)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, total, err
		}
		var data []byte
		if keep == 0 {
			if _, err := io.CopyN(io.Discard, r, int64(rec.incl)); err != nil {
				return nil, total, fmt.Errorf("pcap: read record %d data: %w", n, err)
			}
		} else {
			data = make([]byte, rec.incl)
			if _, err := io.ReadFull(r, data); err != nil {
				return nil, total, fmt.Errorf("pcap: read record %d data: %w", n, err)
			}
		}
		if keep > 0 {
			frame := h.frame(rec, data)
			if len(frames) < keep {
				frames = append(frames, frame)
			} else {
				frames[head] = frame
				head = (head + 1) % keep
			}
		}
		total++
	}
	if keep == 0 {
		return nil, total, nil
	}
	if total > keep && head != 0 {
		ordered := make([]Frame, keep)
		copy(ordered, frames[head:])
		copy(ordered[keep-head:], frames[:head])
		frames = ordered
	}
	return frames, total, nil
}
