package webrtc

import (
	"encoding/binary"
	"errors"
	"log"
	"os"
	"strconv"
	"sync/atomic"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

// The desktop transport uses a compact systematic XOR FEC rather than Pion's
// FlexFEC encoder: Pion only ships a FlexFEC sender, not a receiver-side
// decoder/interceptor. This codec keeps the group metadata in the repair
// payload, protects complete serialized RTP packets, and can reconstruct any
// one missing packet per group. It is intentionally independent of the codec
// (H.264/H.265) and of the RTP packetizer.
var fecPrefix = [4]byte{0xA1, 0x46, 0x45, 0x43} // "AFEC"

const (
	fecVersion       = 1
	fecFixedHeader   = 4 + 1 + 2 + 1
	fecMaxGroup      = 32
	fecMaxPacketSize = 64 * 1024
)

// fecGroupSize returns the configured number of media packets protected by one
// repair packet. Zero disables the sender. The receiver always accepts repair
// packets, so only the host process needs the setting.
func fecGroupSize() int {
	value := os.Getenv("ANYTTY_DESKTOP_FEC")
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 2 || parsed > fecMaxGroup {
		return 0
	}
	return parsed
}

type fecFactory struct {
	size int
}

func (factory fecFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return &fecInterceptor{size: factory.size}, nil
}

type fecInterceptor struct {
	interceptor.NoOp
	size    int
	sent    atomic.Uint64
	nextSeq atomic.Uint32
}

type fecSourcePacket struct {
	sequence  uint16
	timestamp uint32
	ssrc      uint32
	payload   uint8
	raw       []byte
}

func (f *fecInterceptor) BindLocalStream(
	info *interceptor.StreamInfo,
	writer interceptor.RTPWriter,
) interceptor.RTPWriter {
	if f.size == 0 || info.MimeType == "" {
		return writer
	}
	group := make([]fecSourcePacket, 0, f.size)
	return interceptor.RTPWriterFunc(func(
		header *rtp.Header,
		payload []byte,
		attributes interceptor.Attributes,
	) (int, error) {
		raw, marshalErr := (&rtp.Packet{Header: *header, Payload: payload}).Marshal()
		n, err := writer.Write(header, payload, attributes)
		if marshalErr != nil {
			return n, errors.Join(err, marshalErr)
		}
		group = append(group, fecSourcePacket{
			sequence:  header.SequenceNumber,
			timestamp: header.Timestamp,
			ssrc:      header.SSRC,
			payload:   header.PayloadType,
			raw:       raw,
		})
		if len(group) < f.size {
			return n, err
		}
		if writeErr := f.writeRepair(writer, group); writeErr != nil {
			err = errors.Join(err, writeErr)
		}
		group = group[:0]
		return n, err
	})
}

func (f *fecInterceptor) writeRepair(writer interceptor.RTPWriter, group []fecSourcePacket) error {
	maxLen := 0
	for _, packet := range group {
		if len(packet.raw) > maxLen {
			maxLen = len(packet.raw)
		}
	}
	if maxLen == 0 || maxLen > fecMaxPacketSize {
		return nil
	}
	parity := make([]byte, maxLen)
	for _, packet := range group {
		for index, value := range packet.raw {
			parity[index] ^= value
		}
	}
	payload := make([]byte, fecFixedHeader+2*len(group)+maxLen)
	copy(payload, fecPrefix[:])
	payload[4] = fecVersion
	binary.BigEndian.PutUint16(payload[5:7], group[0].sequence)
	payload[7] = byte(len(group))
	offset := fecFixedHeader
	for _, packet := range group {
		binary.BigEndian.PutUint16(payload[offset:offset+2], uint16(len(packet.raw))) //nolint:gosec
		offset += 2
	}
	copy(payload[offset:], parity)

	header := rtp.Header{
		Version:        2,
		PayloadType:    group[len(group)-1].payload,
		SequenceNumber: uint16(0x8000 + (f.nextSeq.Add(1) & 0x7fff)),
		Timestamp:      group[len(group)-1].timestamp,
		SSRC:           group[len(group)-1].ssrc,
	}
	if _, err := writer.Write(&header, payload, interceptor.Attributes{}); err != nil {
		return err
	}
	sent := f.sent.Add(1)
	if sent%300 == 0 {
		log.Printf("anytty desktop fec repair packets sent=%d group=%d", sent, f.size)
	}
	return nil
}

// ParseFECPayload validates and decodes the application repair payload. It is
// exported for the client-side receiver.
func ParseFECPayload(payload []byte) (base uint16, lengths []uint16, parity []byte, ok bool) {
	if len(payload) < fecFixedHeader || payload[0] != fecPrefix[0] ||
		payload[1] != fecPrefix[1] || payload[2] != fecPrefix[2] ||
		payload[3] != fecPrefix[3] || payload[4] != fecVersion {
		return 0, nil, nil, false
	}
	base = binary.BigEndian.Uint16(payload[5:7])
	count := int(payload[7])
	if count < 2 || count > fecMaxGroup {
		return 0, nil, nil, false
	}
	headerLen := fecFixedHeader + 2*count
	if len(payload) < headerLen {
		return 0, nil, nil, false
	}
	lengths = make([]uint16, count)
	total := 0
	for index := range lengths {
		lengths[index] = binary.BigEndian.Uint16(payload[fecFixedHeader+2*index:])
		total += int(lengths[index])
	}
	if total == 0 || total > fecMaxPacketSize {
		return 0, nil, nil, false
	}
	parity = payload[headerLen:]
	return base, lengths, parity, len(parity) > 0
}

// RecoverFECPacket reconstructs one missing serialized RTP packet from a
// repair packet and the other packets in the group. known maps sequence number
// to its serialized bytes. It returns false unless exactly one packet is
// missing.
func RecoverFECPacket(
	base uint16,
	lengths []uint16,
	parity []byte,
	known map[uint16][]byte,
) ([]byte, bool) {
	maxLen := 0
	for _, length := range lengths {
		if int(length) > maxLen {
			maxLen = int(length)
		}
	}
	if maxLen == 0 || maxLen > len(parity) {
		return nil, false
	}
	missing := -1
	recovered := append([]byte(nil), parity...)
	for index := range lengths {
		sequence := base + uint16(index)
		raw, present := known[sequence]
		if !present {
			if missing >= 0 {
				return nil, false
			}
			missing = index
			continue
		}
		if len(raw) > len(recovered) {
			return nil, false
		}
		for offset, value := range raw {
			recovered[offset] ^= value
		}
	}
	if missing < 0 || int(lengths[missing]) > len(recovered) {
		return nil, false
	}
	packet := make([]byte, lengths[missing])
	copy(packet, recovered[:lengths[missing]])
	return packet, true
}

// NACK repair packets use a different prefix from FEC parity because they
// carry one complete serialized RTP payload rather than a group parity block.
var nackRepairPrefix = [4]byte{0xA1, 0x4E, 0x41, 0x43} // "ANAC"

// ParseNACKRepairPayload extracts the original sequence number and RTP payload
// from a sequence-remapped NACK retransmission. Retransmitting the original
// sequence directly is rejected by SRTP replay protection, so the repair is
// sent with a fresh sequence and remapped by the receiver.
func ParseNACKRepairPayload(payload []byte) (uint16, []byte, bool) {
	if len(payload) < 6 || payload[0] != nackRepairPrefix[0] ||
		payload[1] != nackRepairPrefix[1] || payload[2] != nackRepairPrefix[2] ||
		payload[3] != nackRepairPrefix[3] {
		return 0, nil, false
	}
	return uint16(payload[4])<<8 | uint16(payload[5]), payload[6:], true
}
