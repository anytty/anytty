package webrtc

import (
	"bytes"
	"testing"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

func TestRecoverFECPacketSingleLoss(t *testing.T) {
	rawPackets := [][]byte{}
	for sequence := uint16(100); sequence < 104; sequence++ {
		packet := rtp.Packet{
			Header:  rtp.Header{Version: 2, SequenceNumber: sequence, Timestamp: 90000, SSRC: 7},
			Payload: []byte{byte(sequence), 1, 2, 3, 4, 5},
		}
		raw, err := packet.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		rawPackets = append(rawPackets, raw)
	}
	lengths := make([]uint16, len(rawPackets))
	maxLen := 0
	for index, raw := range rawPackets {
		lengths[index] = uint16(len(raw))
		if len(raw) > maxLen {
			maxLen = len(raw)
		}
	}
	parity := make([]byte, maxLen)
	for _, raw := range rawPackets {
		for index, value := range raw {
			parity[index] ^= value
		}
	}
	known := map[uint16][]byte{}
	for index, raw := range rawPackets {
		if index == 2 {
			continue
		}
		known[uint16(100+index)] = raw
	}
	recovered, ok := RecoverFECPacket(100, lengths, parity, known)
	if !ok {
		t.Fatal("expected to recover one missing packet")
	}
	if !bytes.Equal(recovered, rawPackets[2]) {
		t.Fatalf("recovered packet mismatch\n got %x\nwant %x", recovered, rawPackets[2])
	}
}

func TestRecoverFECPacketTwoLossesFails(t *testing.T) {
	rawPackets := [][]byte{[]byte("one"), []byte("two"), []byte("three")}
	lengths := []uint16{3, 3, 5}
	parity := []byte{0, 0, 0, 0, 0}
	for _, raw := range rawPackets {
		for index, value := range raw {
			parity[index] ^= value
		}
	}
	known := map[uint16][]byte{10: rawPackets[0]}
	if _, ok := RecoverFECPacket(10, lengths, parity, known); ok {
		t.Fatal("two missing packets must not be reported as recovered")
	}
}

func TestFECInterceptorEmitsRecoverableRepair(t *testing.T) {
	var writes [][]byte
	writer := interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
		packet := rtp.Packet{Header: *header, Payload: append([]byte(nil), payload...)}
		raw, err := packet.Marshal()
		if err != nil {
			return 0, err
		}
		writes = append(writes, raw)
		return len(payload), nil
	})
	interceptor := &fecInterceptor{size: 2}
	streamWriter := interceptor.BindLocalStream(&interceptorStreamInfo, writer)
	for sequence := uint16(1); sequence <= 2; sequence++ {
		header := rtp.Header{Version: 2, SequenceNumber: sequence, Timestamp: uint32(sequence), SSRC: 1, PayloadType: 96}
		if _, err := streamWriter.Write(&header, []byte{1, 2, 3, byte(sequence)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(writes) != 3 {
		t.Fatalf("got %d packets, want 2 media plus 1 repair", len(writes))
	}
	var repair rtp.Packet
	if err := repair.Unmarshal(writes[2]); err != nil {
		t.Fatal(err)
	}
	base, lengths, parity, ok := ParseFECPayload(repair.Payload)
	if !ok {
		t.Fatal("repair payload did not parse")
	}
	if base != 1 || len(lengths) != 2 {
		t.Fatalf("unexpected repair metadata base=%d lengths=%d", base, len(lengths))
	}
	known := map[uint16][]byte{}
	for index, raw := range writes[:2] {
		var packet rtp.Packet
		if err := packet.Unmarshal(raw); err != nil {
			t.Fatal(err)
		}
		if index == 1 {
			continue
		}
		known[packet.SequenceNumber] = raw
	}
	recovered, ok := RecoverFECPacket(base, lengths, parity, known)
	if !ok {
		t.Fatal("repair packet did not recover the missing media packet")
	}
	var recoveredPacket rtp.Packet
	if err := recoveredPacket.Unmarshal(recovered); err != nil {
		t.Fatal(err)
	}
	if recoveredPacket.SequenceNumber != 2 || !bytes.Equal(recoveredPacket.Payload, []byte{1, 2, 3, 2}) {
		t.Fatalf("unexpected recovered packet: %+v", recoveredPacket)
	}
}

var interceptorStreamInfo = interceptor.StreamInfo{MimeType: "video/H265", PayloadType: 96}
