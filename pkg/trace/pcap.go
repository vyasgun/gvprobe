package trace

import (
	"encoding/binary"
	"os"
	"time"
)

// pcapWriter records raw Ethernet frames in classic pcap format - the
// file Wireshark, tcpdump, and tshark open natively. Link type is
// Ethernet (DLT_EN10MB) because every frame gvprobe exchanges with
// gvproxy is a full Ethernet frame.
//
// Classic pcap (not pcapng) on purpose: it is the smaller format, and
// nothing in a gvprobe capture needs interfaces or comments.
type pcapWriter struct {
	f *os.File
}

// openPcap creates path and writes the 24-byte global header:
// magic (microsecond resolution, little-endian), format version 2.4,
// snapshot length 65535, linktype Ethernet.
func openPcap(path string) (*pcapWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	var hdr [24]byte
	binary.LittleEndian.PutUint32(hdr[0:], 0xa1b2c3d4) // magic
	binary.LittleEndian.PutUint16(hdr[4:], 2)          // major
	binary.LittleEndian.PutUint16(hdr[6:], 4)          // minor
	binary.LittleEndian.PutUint32(hdr[16:], 65535)     // snaplen
	binary.LittleEndian.PutUint32(hdr[20:], 1)         // DLT_EN10MB
	if _, err := f.Write(hdr[:]); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &pcapWriter{f: f}, nil
}

// writeFrame appends one frame captured at time t as a packet record:
// 16-byte header (seconds, microseconds, captured length, original
// length) followed by the frame bytes. A nil writer is a no-op so call
// sites never need a nil check.
func (p *pcapWriter) writeFrame(frame []byte, t time.Time) error {
	if p == nil {
		return nil
	}
	var rec [16]byte
	binary.LittleEndian.PutUint32(rec[0:], uint32(t.Unix()))
	binary.LittleEndian.PutUint32(rec[4:], uint32(t.Nanosecond()/1000))
	binary.LittleEndian.PutUint32(rec[8:], uint32(len(frame)))
	binary.LittleEndian.PutUint32(rec[12:], uint32(len(frame)))
	if _, err := p.f.Write(rec[:]); err != nil {
		return err
	}
	_, err := p.f.Write(frame)
	return err
}

// Close flushes and closes the underlying file.
func (p *pcapWriter) Close() error {
	if p == nil {
		return nil
	}
	return p.f.Close()
}
