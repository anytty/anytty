package webrtc

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

func TestRTPPacketDumpWritesPcap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.pcap")
	factory := rtpPacketDumpFactory{path: path}
	instance, err := factory.NewInterceptor("synthetic-dump")
	if err != nil {
		t.Fatal(err)
	}
	writer := instance.BindLocalStream(&interceptor.StreamInfo{SSRC: 7}, interceptor.RTPWriterFunc(
		func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil },
	))
	for index := 0; index < 3; index++ {
		header := &rtp.Header{Version: 2, SequenceNumber: uint16(index), SSRC: 7}
		if _, err := writer.Write(header, make([]byte, 100+index), nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := instance.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 24 {
		t.Fatalf("pcap length = %d", len(raw))
	}
	if binary.LittleEndian.Uint32(raw[0:4]) != 0xa1b2c3d4 {
		t.Fatalf("pcap magic = %x", raw[0:4])
	}
	if binary.LittleEndian.Uint32(raw[20:24]) != 101 {
		t.Fatalf("pcap link type = %d, want 101", binary.LittleEndian.Uint32(raw[20:24]))
	}
	records := 0
	for offset := 24; offset+16 <= len(raw); {
		length := int(binary.LittleEndian.Uint32(raw[offset+8 : offset+12]))
		offset += 16 + length
		records++
	}
	if records != 3 {
		t.Fatalf("pcap records = %d, want 3", records)
	}
}
