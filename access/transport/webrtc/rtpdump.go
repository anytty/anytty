package webrtc

import (
	"encoding/binary"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

const rtpDumpPathEnv = "ANYTTY_DESKTOP_RTP_PCAP"

// rtpPacketDumpFactory writes the actual paced outgoing RTP packets to a pcap
// file. It is deliberately a development/diagnostic interceptor: the payload is
// the pre-SRTP RTP packet, but sizes and timing are exactly what left the
// pacer. That is sufficient to compare burstiness without a VPN-based capture.
type rtpPacketDumpFactory struct {
	path string
}

func (f rtpPacketDumpFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	file, err := os.OpenFile(f.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	dump := &rtpPacketDump{file: file}
	if err := dump.writeGlobalHeader(); err != nil {
		_ = file.Close()
		return nil, err
	}
	return dump, nil
}

type rtpPacketDump struct {
	interceptor.NoOp

	mu   sync.Mutex
	file *os.File
}

func (d *rtpPacketDump) BindLocalStream(
	_ *interceptor.StreamInfo,
	writer interceptor.RTPWriter,
) interceptor.RTPWriter {
	return interceptor.RTPWriterFunc(func(
		header *rtp.Header,
		payload []byte,
		attributes interceptor.Attributes,
	) (int, error) {
		if raw, err := (&rtp.Packet{Header: *header, Payload: payload}).Marshal(); err == nil {
			d.write(raw, time.Now())
		}
		return writer.Write(header, payload, attributes)
	})
}

func (d *rtpPacketDump) writeGlobalHeader() error {
	// Classic libpcap, little-endian, DLT_RAW (101).
	header := make([]byte, 24)
	binary.LittleEndian.PutUint32(header[0:4], 0xa1b2c3d4)
	binary.LittleEndian.PutUint16(header[4:6], 2)
	binary.LittleEndian.PutUint16(header[6:8], 4)
	binary.LittleEndian.PutUint32(header[16:20], 65535)
	binary.LittleEndian.PutUint32(header[20:24], 101)
	_, err := d.file.Write(header)
	return err
}

func (d *rtpPacketDump) write(rtpRaw []byte, at time.Time) {
	packet := make([]byte, 20+8+len(rtpRaw))
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:4], uint16(len(packet)))
	packet[8] = 64
	packet[9] = 17 // UDP
	copy(packet[12:16], []byte{10, 0, 0, 1})
	copy(packet[16:20], []byte{10, 0, 0, 2})
	binary.BigEndian.PutUint16(packet[20:22], 40000)
	binary.BigEndian.PutUint16(packet[22:24], 40001)
	binary.BigEndian.PutUint16(packet[24:26], uint16(8+len(rtpRaw)))
	copy(packet[28:], rtpRaw)

	record := make([]byte, 16)
	binary.LittleEndian.PutUint32(record[0:4], uint32(at.Unix()))
	binary.LittleEndian.PutUint32(record[4:8], uint32(at.Nanosecond()/1000))
	binary.LittleEndian.PutUint32(record[8:12], uint32(len(packet)))
	binary.LittleEndian.PutUint32(record[12:16], uint32(len(packet)))

	d.mu.Lock()
	defer d.mu.Unlock()
	_, _ = d.file.Write(record)
	_, _ = d.file.Write(packet)
}

func (d *rtpPacketDump) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil {
		return nil
	}
	err := d.file.Close()
	d.file = nil
	return err
}

func newRTPDumpFactoryFromEnv() (*rtpPacketDumpFactory, error) {
	path := os.Getenv(rtpDumpPathEnv)
	if path == "" {
		return nil, nil
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil, fmt.Errorf("rtp dump path is a directory: %s", path)
	}
	return &rtpPacketDumpFactory{path: path}, nil
}
