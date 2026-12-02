package webrtc

import (
	"log"
	"sync"
	"sync/atomic"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

// desktopNACKResponder is a NACK responder with an explicit large packet
// history. Pion's default responder is also registered; this one exists
// because the desktop keyframe bursts can be hundreds of packets long, and the
// default's 1024-packet window plus interceptor ordering has proven unable to
// repair every lost keyframe fragment. Duplicate retransmissions are harmless
// (the receiver drops the second copy) while a missing fragment wedges the
// whole samplebuilder.
type desktopNACKResponder struct {
	interceptor.NoOp

	mu      sync.Mutex
	streams map[uint32]*desktopNACKStream
}

type desktopNACKStream struct {
	mu      sync.Mutex
	writer  interceptor.RTPWriter
	nextSeq atomic.Uint32
	// packets is indexed by RTP sequence number; the sliding window is
	// enforced by deleting seq-windowSize on every insert.
	packets map[uint16]*desktopNACKPacket
}

type desktopNACKPacket struct {
	header  *rtp.Header
	payload []byte
}

const desktopNACKWindow = 4096

func newDesktopNACKResponder() *desktopNACKResponder {
	return &desktopNACKResponder{streams: make(map[uint32]*desktopNACKStream)}
}

// desktopNACKResponderFactory creates one responder per peer connection.
type desktopNACKResponderFactory struct{}

func (desktopNACKResponderFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return newDesktopNACKResponder(), nil
}

func (r *desktopNACKResponder) BindLocalStream(
	info *interceptor.StreamInfo,
	writer interceptor.RTPWriter,
) interceptor.RTPWriter {
	stream := &desktopNACKStream{
		writer:  writer,
		packets: make(map[uint16]*desktopNACKPacket, desktopNACKWindow),
	}
	r.mu.Lock()
	r.streams[info.SSRC] = stream
	r.mu.Unlock()
	return interceptor.RTPWriterFunc(func(
		header *rtp.Header,
		payload []byte,
		attributes interceptor.Attributes,
	) (int, error) {
		stream.mu.Lock()
		cloned := header.Clone()
		stream.packets[header.SequenceNumber] = &desktopNACKPacket{
			header:  &cloned,
			payload: append([]byte(nil), payload...),
		}
		delete(stream.packets, header.SequenceNumber-desktopNACKWindow)
		stream.mu.Unlock()
		return writer.Write(header, payload, attributes)
	})
}

func (r *desktopNACKResponder) BindRTCPReader(reader interceptor.RTCPReader) interceptor.RTCPReader {
	return interceptor.RTCPReaderFunc(func(
		in []byte,
		attributes interceptor.Attributes,
	) (int, interceptor.Attributes, error) {
		n, attr, err := reader.Read(in, attributes)
		if err != nil {
			return n, attr, err
		}
		packets, parseErr := rtcp.Unmarshal(in[:n])
		if parseErr != nil {
			return n, attr, nil
		}
		for _, packet := range packets {
			nack, ok := packet.(*rtcp.TransportLayerNack)
			if !ok {
				continue
			}
			r.resend(nack)
		}
		return n, attr, nil
	})
}

func (r *desktopNACKResponder) UnbindLocalStream(info *interceptor.StreamInfo) {
	r.mu.Lock()
	delete(r.streams, info.SSRC)
	r.mu.Unlock()
}

func (r *desktopNACKResponder) resend(nack *rtcp.TransportLayerNack) {
	r.mu.Lock()
	stream := r.streams[nack.MediaSSRC]
	r.mu.Unlock()
	if stream == nil {
		log.Printf("anytty webrtc nack responder unknown media_ssrc=%d", nack.MediaSSRC)
		return
	}
	for index := range nack.Nacks {
		nack.Nacks[index].Range(func(sequence uint16) bool {
			stream.mu.Lock()
			packet := stream.packets[sequence]
			stream.mu.Unlock()
			if packet == nil {
				return true
			}
			repair := make([]byte, 6+len(packet.payload))
			copy(repair, nackRepairPrefix[:])
			repair[4] = byte(packet.header.SequenceNumber >> 8)
			repair[5] = byte(packet.header.SequenceNumber)
			copy(repair[6:], packet.payload)
			header := packet.header.Clone()
			header.SequenceNumber = uint16(0x4000 + (stream.nextSeq.Add(1) & 0x3fff))
			if _, err := stream.writer.Write(&header, repair, interceptor.Attributes{}); err != nil {
				log.Printf("anytty webrtc nack responder resend failed: %v", err)
			}
			return true
		})
	}
}
