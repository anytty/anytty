package streammux

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"github.com/anytty/anytty/shared/transport"
)

// HeaderSize is the fixed mux header size: [kind:1B][streamID:4B].
//
// The header is owned by streammux. It is intentionally independent of
// proto/access/wire and of any WebRTC/QUIC framing: the payload of a Data
// frame is 100% opaque to this package.
const HeaderSize = 5

// frameKind is the mux-level frame kind. It never leaks outside streammux.
type frameKind uint8

const (
	frameKindOpen         frameKind = 1
	frameKindData         frameKind = 2
	frameKindCloseWrite   frameKind = 3
	frameKindReset        frameKind = 4
	frameKindSessionClose frameKind = 5
)

const (
	openSpecVersion = 1

	// maxOpenPayloadBytes bounds the self-contained StreamSpec carried by one
	// Open frame. It is independent of the mux data frame limit.
	maxOpenPayloadBytes = 1 << 20

	maxMetadataEntries = 4096
)

// errMalformedFrame marks a mux protocol violation. It is internal: a reader
// that observes it terminates the session rather than guessing at intent.
var errMalformedFrame = errors.New("transport/streammux: malformed frame")

type frameHeader struct {
	kind     frameKind
	streamID uint32
}

// resetCode is the stable, one-byte peer-visible reset reason. Error text is
// intentionally local to the resetting endpoint; only this code crosses the
// wire so a peer never mistakes an abort for a normal EOF.
type resetCode uint8

const (
	resetCodeGeneric  resetCode = 0
	resetCodeCanceled resetCode = 1
	resetCodeOverflow resetCode = 2
	resetCodeProtocol resetCode = 3
)

func (code resetCode) String() string {
	switch code {
	case resetCodeCanceled:
		return "canceled"
	case resetCodeOverflow:
		return "overflow"
	case resetCodeProtocol:
		return "protocol"
	default:
		return "reset"
	}
}

func resetCodeForError(err error) resetCode {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return resetCodeCanceled
	case errors.Is(err, ErrStreamOverflow):
		return resetCodeOverflow
	default:
		return resetCodeGeneric
	}
}

func encodeFrame(kind frameKind, streamID uint32, payload []byte) []byte {
	frame := make([]byte, HeaderSize, HeaderSize+len(payload))
	frame[0] = byte(kind)
	binary.BigEndian.PutUint32(frame[1:HeaderSize], streamID)
	return append(frame, payload...)
}

func encodeDataFrame(streamID uint32, payload []byte) []byte {
	return encodeFrame(frameKindData, streamID, payload)
}

func encodeCloseWriteFrame(streamID uint32) []byte {
	return encodeFrame(frameKindCloseWrite, streamID, nil)
}

func encodeResetFrame(streamID uint32, code resetCode) []byte {
	return encodeFrame(frameKindReset, streamID, []byte{byte(code)})
}

func encodeSessionCloseFrame(reason transport.CloseReason) []byte {
	return encodeFrame(frameKindSessionClose, 0, []byte{byte(reason)})
}

func decodeFrame(frame []byte) (frameHeader, []byte, error) {
	if len(frame) < HeaderSize {
		return frameHeader{}, nil, fmt.Errorf("%w: short frame %d", errMalformedFrame, len(frame))
	}
	header := frameHeader{
		kind:     frameKind(frame[0]),
		streamID: binary.BigEndian.Uint32(frame[1:HeaderSize]),
	}
	switch header.kind {
	case frameKindOpen, frameKindData, frameKindCloseWrite, frameKindReset:
		if header.streamID == 0 {
			return frameHeader{}, nil, fmt.Errorf("%w: kind %d with zero stream id", errMalformedFrame, header.kind)
		}
	case frameKindSessionClose:
		if header.streamID != 0 {
			return frameHeader{}, nil, fmt.Errorf("%w: session close with stream id %d", errMalformedFrame, header.streamID)
		}
	default:
		return frameHeader{}, nil, fmt.Errorf("%w: unknown frame kind %d", errMalformedFrame, header.kind)
	}
	return header, frame[HeaderSize:], nil
}

func decodeResetPayload(payload []byte) (resetCode, error) {
	if len(payload) != 1 {
		return resetCodeGeneric, fmt.Errorf("%w: reset payload length %d", errMalformedFrame, len(payload))
	}
	return resetCode(payload[0]), nil
}

func decodeSessionClosePayload(payload []byte) (transport.CloseReason, error) {
	if len(payload) != 1 {
		return transport.CloseReasonUnspecified, fmt.Errorf("%w: session close payload length %d", errMalformedFrame, len(payload))
	}
	return transport.CloseReason(payload[0]), nil
}

// encodeOpenPayload serializes the opener's immutable StreamSpec. The layout is
// self-contained so an acceptor never needs a side channel to recover the
// resource kind, opaque token, priority or metadata:
//
//	[version:1B]
//	[u32 len][streamID]
//	[u32 len][resourceKind]
//	[u32 len][opaqueToken]
//	[i64 priority]
//	[u32 count][ [u32 keyLen][key][u32 valueLen][value] ... ]
func encodeOpenPayload(spec transport.StreamSpec) ([]byte, error) {
	if len(spec.Metadata) > maxMetadataEntries {
		return nil, fmt.Errorf("transport/streammux: metadata entries %d > %d", len(spec.Metadata), maxMetadataEntries)
	}

	total := int64(1 + 4 + 4 + 4 + 8 + 4)
	fields := []struct {
		name string
		size int
	}{
		{"stream id", len(spec.StreamID)},
		{"resource kind", len(spec.ResourceKind)},
		{"opaque token", len(spec.OpaqueToken)},
	}
	for _, field := range fields {
		if field.size > maxOpenPayloadBytes {
			return nil, fmt.Errorf("transport/streammux: open %s length %d > %d", field.name, field.size, maxOpenPayloadBytes)
		}
		total += int64(field.size)
	}

	keys := make([]string, 0, len(spec.Metadata))
	for key := range spec.Metadata {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := spec.Metadata[key]
		if len(key) > maxOpenPayloadBytes || len(value) > maxOpenPayloadBytes {
			return nil, fmt.Errorf("transport/streammux: metadata entry too large")
		}
		total += int64(8 + len(key) + len(value))
	}
	if total > maxOpenPayloadBytes {
		return nil, fmt.Errorf("transport/streammux: open payload %d > %d", total, maxOpenPayloadBytes)
	}

	payload := make([]byte, 0, int(total))
	payload = append(payload, openSpecVersion)
	payload = appendString(payload, spec.StreamID)
	payload = appendString(payload, spec.ResourceKind)
	payload = appendBytes(payload, spec.OpaqueToken)
	payload = binary.BigEndian.AppendUint64(payload, uint64(int64(spec.Priority)))
	payload = binary.BigEndian.AppendUint32(payload, uint32(len(keys)))
	for _, key := range keys {
		payload = appendString(payload, key)
		payload = appendString(payload, spec.Metadata[key])
	}
	return payload, nil
}

func decodeOpenPayload(payload []byte) (transport.StreamSpec, error) {
	if len(payload) > maxOpenPayloadBytes {
		return transport.StreamSpec{}, fmt.Errorf("%w: open payload %d > %d", errMalformedFrame, len(payload), maxOpenPayloadBytes)
	}
	offset := 0
	version, err := readByte(payload, &offset)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	if version != openSpecVersion {
		return transport.StreamSpec{}, fmt.Errorf("%w: open version %d", errMalformedFrame, version)
	}

	var spec transport.StreamSpec
	if spec.StreamID, err = readString(payload, &offset); err != nil {
		return transport.StreamSpec{}, err
	}
	if spec.ResourceKind, err = readString(payload, &offset); err != nil {
		return transport.StreamSpec{}, err
	}
	token, err := readBytes(payload, &offset)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	spec.OpaqueToken = append([]byte(nil), token...)
	priority, err := readUint64(payload, &offset)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	spec.Priority = int(int64(priority))
	count, err := readUint32(payload, &offset)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	if count > maxMetadataEntries {
		return transport.StreamSpec{}, fmt.Errorf("%w: metadata entries %d > %d", errMalformedFrame, count, maxMetadataEntries)
	}
	if count > 0 {
		spec.Metadata = make(map[string]string, count)
	}
	for index := uint32(0); index < count; index++ {
		key, err := readString(payload, &offset)
		if err != nil {
			return transport.StreamSpec{}, err
		}
		value, err := readString(payload, &offset)
		if err != nil {
			return transport.StreamSpec{}, err
		}
		spec.Metadata[key] = value
	}
	if offset != len(payload) {
		return transport.StreamSpec{}, fmt.Errorf("%w: %d trailing open bytes", errMalformedFrame, len(payload)-offset)
	}
	return spec, nil
}

func appendBytes(dst, value []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(value)))
	return append(dst, value...)
}

func appendString(dst []byte, value string) []byte {
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(value)))
	return append(dst, value...)
}

func readByte(payload []byte, offset *int) (byte, error) {
	if *offset >= len(payload) {
		return 0, fmt.Errorf("%w: truncated byte", errMalformedFrame)
	}
	value := payload[*offset]
	(*offset)++
	return value, nil
}

func readUint32(payload []byte, offset *int) (uint32, error) {
	if len(payload)-*offset < 4 {
		return 0, fmt.Errorf("%w: truncated uint32", errMalformedFrame)
	}
	value := binary.BigEndian.Uint32(payload[*offset:])
	*offset += 4
	return value, nil
}

func readUint64(payload []byte, offset *int) (uint64, error) {
	if len(payload)-*offset < 8 {
		return 0, fmt.Errorf("%w: truncated uint64", errMalformedFrame)
	}
	value := binary.BigEndian.Uint64(payload[*offset:])
	*offset += 8
	return value, nil
}

func readBytes(payload []byte, offset *int) ([]byte, error) {
	length, err := readUint32(payload, offset)
	if err != nil {
		return nil, err
	}
	if uint64(length) > uint64(len(payload)-*offset) {
		return nil, fmt.Errorf("%w: truncated bytes length %d", errMalformedFrame, length)
	}
	value := payload[*offset : *offset+int(length)]
	*offset += int(length)
	return value, nil
}

func readString(payload []byte, offset *int) (string, error) {
	value, err := readBytes(payload, offset)
	if err != nil {
		return "", err
	}
	return string(value), nil
}
