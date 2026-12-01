package webrtc

import (
	"testing"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

func TestDesktopNACKResponderResendsCachedPacket(t *testing.T) {
	responder := newDesktopNACKResponder()
	var writes [][]byte
	writer := interceptor.RTPWriterFunc(func(
		_ *rtp.Header,
		payload []byte,
		_ interceptor.Attributes,
	) (int, error) {
		writes = append(writes, append([]byte(nil), payload...))
		return len(payload), nil
	})
	const mediaSSRC = 1234
	local := responder.BindLocalStream(
		&interceptor.StreamInfo{SSRC: mediaSSRC},
		writer,
	)
	header := &rtp.Header{
		Version:        2,
		PayloadType:    96,
		SequenceNumber: 10,
		Timestamp:      9000,
		SSRC:           mediaSSRC,
	}
	if _, err := local.Write(header, []byte("frame"), interceptor.Attributes{}); err != nil {
		t.Fatalf("write original: %v", err)
	}

	nack := &rtcp.TransportLayerNack{
		MediaSSRC: mediaSSRC,
		Nacks:     rtcp.NackPairsFromSequenceNumbers([]uint16{10}),
	}
	raw, err := nack.Marshal()
	if err != nil {
		t.Fatalf("marshal nack: %v", err)
	}
	reader := interceptor.RTCPReaderFunc(func(
		in []byte,
		attributes interceptor.Attributes,
	) (int, interceptor.Attributes, error) {
		copy(in, raw)
		return len(raw), attributes, nil
	})
	bound := responder.BindRTCPReader(reader)
	if _, _, err := bound.Read(make([]byte, 1500), nil); err != nil {
		t.Fatalf("read nack: %v", err)
	}

	if len(writes) != 2 {
		t.Fatalf("writes = %d, want original plus retransmission", len(writes))
	}
	if string(writes[1]) != "frame" {
		t.Fatalf("retransmitted payload = %q", writes[1])
	}
}

func TestDesktopNACKResponderIgnoresEvictedPacket(t *testing.T) {
	responder := newDesktopNACKResponder()
	writes := 0
	writer := interceptor.RTPWriterFunc(func(
		_ *rtp.Header,
		payload []byte,
		_ interceptor.Attributes,
	) (int, error) {
		writes++
		return len(payload), nil
	})
	const mediaSSRC = 99
	local := responder.BindLocalStream(
		&interceptor.StreamInfo{SSRC: mediaSSRC},
		writer,
	)
	header := &rtp.Header{Version: 2, SequenceNumber: 1, SSRC: mediaSSRC}
	if _, err := local.Write(header, []byte("old"), interceptor.Attributes{}); err != nil {
		t.Fatalf("write original: %v", err)
	}
	// Push enough packets to evict sequence 1 from the 4096-packet window.
	for sequence := uint16(2); sequence < 4100; sequence++ {
		header.SequenceNumber = sequence
		if _, err := local.Write(header, []byte("next"), interceptor.Attributes{}); err != nil {
			t.Fatalf("write %d: %v", sequence, err)
		}
	}

	nack := &rtcp.TransportLayerNack{
		MediaSSRC: mediaSSRC,
		Nacks:     rtcp.NackPairsFromSequenceNumbers([]uint16{1}),
	}
	raw, err := nack.Marshal()
	if err != nil {
		t.Fatalf("marshal nack: %v", err)
	}
	reads := 0
	reader := interceptor.RTCPReaderFunc(func(
		in []byte,
		attributes interceptor.Attributes,
	) (int, interceptor.Attributes, error) {
		reads++
		if reads > 1 {
			return 0, attributes, nil
		}
		copy(in, raw)
		return len(raw), attributes, nil
	})
	before := writes
	bound := responder.BindRTCPReader(reader)
	if _, _, err := bound.Read(make([]byte, 1500), nil); err != nil {
		t.Fatalf("read nack: %v", err)
	}
	if writes != before {
		t.Fatalf("retransmissions = %d, want none for an evicted packet", writes-before)
	}
}
