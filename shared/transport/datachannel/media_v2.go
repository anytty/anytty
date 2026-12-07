package datachannel

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

// ATMF v2 fragmentation support.
//
// Phase 1 defined ATMF v1 (media.go): one complete frame per media-channel
// message. Phase 3 keeps the v1 decoder for compatibility with older adapters
// but MediaSession.SendFrame emits ATMF v2 fragments only.
//
// ATMF v2 frame-fragment layout (all integers big-endian):
//
//	[0:4]   magic "ATMF"
//	[4]     version (2)
//	[5]     message type (1=frame fragment, 2=keyframe request, 3=target bitrate)
//	[6]     track
//	[7]     keyframe (0/1)
//	[8:12]  application flags (uint32)
//	[12:20] frame id (uint64)
//	[20:24] epoch (uint32)
//	[24:32] timestamp UnixNano (int64; 0 means zero time)
//	[32:36] frame length (uint32, complete reassembled frame)
//	[36:40] fragment index (uint32)
//	[40:44] fragment offset (uint32, byte offset in the complete frame)
//	[44:46] fragment count (uint16)
//	[46:48] codec length (uint16)
//	[48:..] codec bytes followed by exactly the fragment payload bytes
//
// A single fragment may complete a frame. fragOffset (not fragIndex) is
// authoritative for reassembly because the sender's PMTU/message limit may
// change between fragments. Every fragment repeats codec/metadata so a lost
// first fragment cannot poison the remaining frame.
const (
	mediaVersionV1 = 1
	mediaVersionV2 = 2

	mediaV1HeaderSize = 4 + 1 + 1 + 1 + 1 + 4 + 8 + 8 + 2 + 4
	mediaV2HeaderSize = 4 + 1 + 1 + 1 + 1 + 4 + 8 + 4 + 8 + 4 + 4 + 4 + 2 + 2

	// mediaMaxFrameBytes bounds one complete reassembled media frame. It is
	// independent of the per-message ceiling: larger complete frames are split
	// into fragments, and the total is still hard-bounded here.
	mediaMaxFrameBytes = 4 << 20

	// mediaMaxCodecBytes bounds the repeated codec token carried by every v2
	// fragment. Codec names are short; an unbounded string would let a
	// zero-length frame pin a large allocation per fragment.
	mediaMaxCodecBytes = 64

	// mediaMaxInFlightFramesPerTrack caps partial-frame state per track. Lost
	// fragments must never leave an unbounded map of half frames.
	mediaMaxInFlightFramesPerTrack = 8

	// mediaMaxInFlightBytesPerTrack caps the sum of pending frame buffers per
	// track. A single max-size frame is always admitted; the budget then holds
	// at most two such frames instead of eight.
	mediaMaxInFlightBytesPerTrack = 8 << 20

	// mediaFrameIDWindow bounds how far behind the newest frame id an old
	// unfinished frame may be before it is evicted as out of window.
	mediaFrameIDWindow = 64
)

// mediaFragment is one decoded ATMF v2 frame fragment. data aliases the
// received message; the reassembler copies it into the pending frame buffer.
type mediaFragment struct {
	track      transport.MediaTrack
	keyframe   bool
	flags      uint32
	frameID    uint64
	epoch      uint32
	timestamp  time.Time
	frameLen   uint32
	fragIndex  uint32
	fragOffset uint32
	fragCount  uint16
	codec      string
	data       []byte
}

func mediaTimestampFromNanos(nanos int64) time.Time {
	if nanos == 0 {
		return time.Time{}
	}
	return time.Unix(0, nanos).UTC()
}

// encodeMediaFrameV2Fragments splits one complete frame into ATMF v2 messages
// no larger than maxMessageBytes. Every message carries the frame metadata.
func encodeMediaFrameV2Fragments(frame transport.MediaFrame, maxMessageBytes, maxFrameBytes int, epoch uint32) ([][]byte, error) {
	if !validMediaTrack(frame.Track) {
		return nil, fmt.Errorf("%w: invalid track %d", ErrMalformedMediaFrame, frame.Track)
	}
	if len(frame.Codec) > math.MaxUint16 {
		return nil, fmt.Errorf("%w: codec length %d", ErrMalformedMediaFrame, len(frame.Codec))
	}
	if len(frame.Codec) > mediaMaxCodecBytes {
		return nil, fmt.Errorf("%w: codec length %d > %d", ErrMalformedMediaFrame, len(frame.Codec), mediaMaxCodecBytes)
	}
	if maxFrameBytes <= 0 {
		maxFrameBytes = mediaMaxFrameBytes
	}
	if len(frame.Data) > maxFrameBytes {
		return nil, transport.ErrFrameTooLarge
	}
	if maxMessageBytes <= 0 {
		maxMessageBytes = mediaMaxMessageBytes
	}
	payloadCapacity := maxMessageBytes - mediaV2HeaderSize - len(frame.Codec)
	if payloadCapacity <= 0 {
		return nil, transport.ErrFrameTooLarge
	}
	fragCount := 1
	if len(frame.Data) > 0 {
		fragCount = (len(frame.Data) + payloadCapacity - 1) / payloadCapacity
	}
	if fragCount > math.MaxUint16 {
		return nil, transport.ErrFrameTooLarge
	}

	messages := make([][]byte, 0, fragCount)
	for index := 0; index < fragCount; index++ {
		offset := index * payloadCapacity
		end := offset + payloadCapacity
		if end > len(frame.Data) {
			end = len(frame.Data)
		}
		messages = append(messages, encodeMediaV2Fragment(mediaFragment{
			track:      frame.Track,
			keyframe:   frame.IsKeyframe,
			flags:      frame.Flags,
			frameID:    frame.FrameID,
			epoch:      epoch,
			timestamp:  frame.Timestamp,
			frameLen:   uint32(len(frame.Data)),
			fragIndex:  uint32(index),
			fragOffset: uint32(offset),
			fragCount:  uint16(fragCount),
			codec:      frame.Codec,
			data:       frame.Data[offset:end],
		}))
	}
	return messages, nil
}

func encodeMediaV2Fragment(fragment mediaFragment) []byte {
	total := mediaV2HeaderSize + len(fragment.codec) + len(fragment.data)
	message := make([]byte, mediaV2HeaderSize, total)
	copy(message[0:4], mediaMagic)
	message[4] = mediaVersionV2
	message[5] = mediaMessageFrame
	message[6] = byte(fragment.track)
	if fragment.keyframe {
		message[7] = 1
	}
	binary.BigEndian.PutUint32(message[8:12], fragment.flags)
	binary.BigEndian.PutUint64(message[12:20], fragment.frameID)
	binary.BigEndian.PutUint32(message[20:24], fragment.epoch)
	var timestampNanos int64
	if !fragment.timestamp.IsZero() {
		timestampNanos = fragment.timestamp.UnixNano()
	}
	binary.BigEndian.PutUint64(message[24:32], uint64(timestampNanos))
	binary.BigEndian.PutUint32(message[32:36], fragment.frameLen)
	binary.BigEndian.PutUint32(message[36:40], fragment.fragIndex)
	binary.BigEndian.PutUint32(message[40:44], fragment.fragOffset)
	binary.BigEndian.PutUint16(message[44:46], fragment.fragCount)
	binary.BigEndian.PutUint16(message[46:48], uint16(len(fragment.codec)))
	message = append(message, fragment.codec...)
	message = append(message, fragment.data...)
	return message
}

// encodeMediaControlV2 encodes a v2 keyframe-request or target-bitrate control
// message. Control messages carry fragCount=0 and no frame metadata.
func encodeMediaControlV2(kind uint8, payload []byte) []byte {
	message := make([]byte, mediaV2HeaderSize, mediaV2HeaderSize+len(payload))
	copy(message[0:4], mediaMagic)
	message[4] = mediaVersionV2
	message[5] = kind
	return append(message, payload...)
}

// decodeMediaV2 validates and decodes one ATMF v2 message. A frame message is
// returned as mediaMessageFragment; only the reassembler may turn it into a
// MediaFrame.
func decodeMediaV2(message []byte, maxFrameBytes int) (mediaEnvelope, error) {
	if len(message) < mediaV2HeaderSize {
		return mediaEnvelope{}, fmt.Errorf("%w: short v2 message %d < %d", ErrMalformedMediaFrame, len(message), mediaV2HeaderSize)
	}
	kind := message[5]
	frameLen := binary.BigEndian.Uint32(message[32:36])
	fragIndex := binary.BigEndian.Uint32(message[36:40])
	fragOffset := binary.BigEndian.Uint32(message[40:44])
	fragCount := binary.BigEndian.Uint16(message[44:46])
	codecLength := int(binary.BigEndian.Uint16(message[46:48]))
	remaining := len(message) - mediaV2HeaderSize
	if codecLength > remaining {
		return mediaEnvelope{}, fmt.Errorf("%w: codec length %d exceeds message", ErrMalformedMediaFrame, codecLength)
	}
	if codecLength > mediaMaxCodecBytes {
		return mediaEnvelope{}, fmt.Errorf("%w: codec length %d > %d", ErrMalformedMediaFrame, codecLength, mediaMaxCodecBytes)
	}
	payloadLength := remaining - codecLength
	payload := message[mediaV2HeaderSize+codecLength:]

	switch kind {
	case mediaMessageFrame:
		track := transport.MediaTrack(message[6])
		if !validMediaTrack(track) {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid track %d", ErrMalformedMediaFrame, track)
		}
		if message[7] > 1 {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid keyframe flag %d", ErrMalformedMediaFrame, message[7])
		}
		if maxFrameBytes > 0 && uint64(frameLen) > uint64(maxFrameBytes) {
			return mediaEnvelope{}, fmt.Errorf("%w: frame length %d > %d", ErrMalformedMediaFrame, frameLen, maxFrameBytes)
		}
		if fragCount == 0 {
			return mediaEnvelope{}, fmt.Errorf("%w: zero fragment count", ErrMalformedMediaFrame)
		}
		if fragIndex >= uint32(fragCount) {
			return mediaEnvelope{}, fmt.Errorf("%w: fragment index %d >= count %d", ErrMalformedMediaFrame, fragIndex, fragCount)
		}
		if fragOffset > frameLen {
			return mediaEnvelope{}, fmt.Errorf("%w: fragment offset %d > frame length %d", ErrMalformedMediaFrame, fragOffset, frameLen)
		}
		if uint64(fragOffset)+uint64(payloadLength) > uint64(frameLen) {
			return mediaEnvelope{}, fmt.Errorf(
				"%w: fragment [%d,%d) exceeds frame length %d",
				ErrMalformedMediaFrame, fragOffset, uint64(fragOffset)+uint64(payloadLength), frameLen,
			)
		}
		// A non-empty fragment is the only way to cover a non-empty frame; a
		// zero-length fragment is only valid for a one-fragment empty frame.
		if payloadLength == 0 && (frameLen != 0 || fragCount != 1 || fragIndex != 0 || fragOffset != 0) {
			return mediaEnvelope{}, fmt.Errorf("%w: zero-length abnormal fragment", ErrMalformedMediaFrame)
		}
		if frameLen == 0 && (fragCount != 1 || fragIndex != 0 || fragOffset != 0 || payloadLength != 0) {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid empty frame fragment", ErrMalformedMediaFrame)
		}
		// Every non-empty fragment carries at least one byte, so a frame can
		// never need more fragments than bytes.
		if frameLen > 0 && uint32(fragCount) > frameLen {
			return mediaEnvelope{}, fmt.Errorf("%w: fragment count %d > frame length %d", ErrMalformedMediaFrame, fragCount, frameLen)
		}
		// Fragments must be self-consistent: index 0 starts at offset 0 and the
		// last index ends exactly at frameLen. This prevents frames that can
		// never complete from occupying the reassembler.
		if fragIndex == 0 && fragOffset != 0 {
			return mediaEnvelope{}, fmt.Errorf("%w: first fragment offset %d", ErrMalformedMediaFrame, fragOffset)
		}
		if fragIndex > 0 && fragOffset == 0 {
			return mediaEnvelope{}, fmt.Errorf("%w: non-first fragment at offset 0", ErrMalformedMediaFrame)
		}
		if fragIndex == uint32(fragCount)-1 && frameLen > 0 && uint64(fragOffset)+uint64(payloadLength) != uint64(frameLen) {
			return mediaEnvelope{}, fmt.Errorf("%w: last fragment does not end at frame length", ErrMalformedMediaFrame)
		}
		return mediaEnvelope{
			kind: mediaMessageFragment,
			fragment: mediaFragment{
				track:      track,
				keyframe:   message[7] == 1,
				flags:      binary.BigEndian.Uint32(message[8:12]),
				frameID:    binary.BigEndian.Uint64(message[12:20]),
				epoch:      binary.BigEndian.Uint32(message[20:24]),
				timestamp:  mediaTimestampFromNanos(int64(binary.BigEndian.Uint64(message[24:32]))),
				frameLen:   frameLen,
				fragIndex:  fragIndex,
				fragOffset: fragOffset,
				fragCount:  fragCount,
				codec:      string(message[mediaV2HeaderSize : mediaV2HeaderSize+codecLength]),
				data:       payload,
			},
		}, nil
	case mediaMessageKeyframe:
		if codecLength != 0 || payloadLength != 0 || frameLen != 0 || fragIndex != 0 || fragOffset != 0 || fragCount != 0 {
			return mediaEnvelope{}, fmt.Errorf("%w: keyframe request carries frame data", ErrMalformedMediaFrame)
		}
		return mediaEnvelope{kind: kind}, nil
	case mediaMessageTargetBitrate:
		if codecLength != 0 || payloadLength != 8 || frameLen != 0 || fragIndex != 0 || fragOffset != 0 || fragCount != 0 {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid target bitrate payload length %d", ErrMalformedMediaFrame, payloadLength)
		}
		return mediaEnvelope{
			kind:       kind,
			bitrateBPS: int64(binary.BigEndian.Uint64(payload)),
		}, nil
	default:
		return mediaEnvelope{}, fmt.Errorf("%w: unknown message type %d", ErrMalformedMediaFrame, kind)
	}
}

// mediaReassemblyKey identifies one in-flight frame within a track. Epoch is
// part of the key so a reconnect/encoder switch can never merge two frames.
type mediaReassemblyKey struct {
	frameID uint64
	epoch   uint32
}

type mediaPendingFrame struct {
	key       mediaReassemblyKey
	track     transport.MediaTrack
	keyframe  bool
	flags     uint32
	timestamp time.Time
	codec     string
	frameLen  uint32
	fragCount uint16

	data     []byte
	received []uint64
	bytes    int
	sequence uint64
}

type mediaReassemblyTrack struct {
	initialized   bool
	epoch         uint32
	haveFrame     bool
	latestFrameID uint64
	sequence      uint64
	pending       map[mediaReassemblyKey]*mediaPendingFrame
	bytes         int
}

type mediaReassemblyResult struct {
	frame         transport.MediaFrame
	complete      bool
	droppedFrames int
	dropErr       error
}

func (result *mediaReassemblyResult) noteDrop(count int, err error) {
	if count <= 0 {
		return
	}
	result.droppedFrames += count
	if result.dropErr == nil {
		result.dropErr = err
	}
}

// mediaReassembler bounds all partial-frame state: at most
// mediaMaxInFlightFramesPerTrack pending frames and
// mediaMaxInFlightBytesPerTrack bytes per track, with old/out-of-window frames
// evicted and counted.
type mediaReassembler struct {
	tracks [4]mediaReassemblyTrack
}

func (reassembler *mediaReassembler) push(fragment mediaFragment, maxFrameBytes int) mediaReassemblyResult {
	var result mediaReassemblyResult
	if !validMediaTrack(fragment.track) {
		result.dropErr = fmt.Errorf("%w: invalid track %d", ErrMalformedMediaFrame, fragment.track)
		return result
	}
	if len(fragment.codec) > mediaMaxCodecBytes {
		result.dropErr = fmt.Errorf("%w: codec length %d > %d", ErrMalformedMediaFrame, len(fragment.codec), mediaMaxCodecBytes)
		return result
	}
	if maxFrameBytes <= 0 {
		maxFrameBytes = mediaMaxFrameBytes
	}
	if uint64(fragment.frameLen) > uint64(maxFrameBytes) {
		result.dropErr = fmt.Errorf("%w: frame length %d > %d", ErrMalformedMediaFrame, fragment.frameLen, maxFrameBytes)
		return result
	}
	if len(fragment.data) == 0 && fragment.frameLen != 0 {
		result.dropErr = fmt.Errorf("%w: zero-length abnormal fragment", ErrMalformedMediaFrame)
		return result
	}
	if fragment.fragCount == 0 || fragment.fragIndex >= uint32(fragment.fragCount) {
		result.dropErr = fmt.Errorf("%w: invalid fragment index/count", ErrMalformedMediaFrame)
		return result
	}
	if uint64(fragment.fragOffset)+uint64(len(fragment.data)) > uint64(fragment.frameLen) {
		result.dropErr = fmt.Errorf("%w: fragment exceeds frame length", ErrMalformedMediaFrame)
		return result
	}

	track := &reassembler.tracks[int(fragment.track)]
	if !track.initialized {
		track.initialized = true
		track.epoch = fragment.epoch
	} else if fragment.epoch != track.epoch {
		if int32(fragment.epoch-track.epoch) > 0 {
			result.noteDrop(track.evictAll(), ErrMediaFrameIncomplete)
			track.epoch = fragment.epoch
			track.haveFrame = false
			track.latestFrameID = 0
		} else {
			result.dropErr = fmt.Errorf("%w: stale epoch %d < %d", ErrMediaFrameIncomplete, fragment.epoch, track.epoch)
			return result
		}
	}

	key := mediaReassemblyKey{frameID: fragment.frameID, epoch: fragment.epoch}
	var pending *mediaPendingFrame
	if existing, ok := track.pending[key]; ok {
		pending = existing
		if !pending.matches(fragment) {
			track.dropPending(key)
			result.noteDrop(1, fmt.Errorf("%w: inconsistent fragment metadata", ErrMalformedMediaFrame))
			return result
		}
	} else {
		if track.haveFrame {
			diff := int64(fragment.frameID - track.latestFrameID)
			if diff < 0 && diff < -mediaFrameIDWindow {
				result.dropErr = fmt.Errorf("%w: frame %d outside window (latest %d)", ErrMediaFrameIncomplete, fragment.frameID, track.latestFrameID)
				return result
			}
			if diff > 0 {
				track.latestFrameID = fragment.frameID
			}
		} else {
			track.haveFrame = true
			track.latestFrameID = fragment.frameID
		}
		result.noteDrop(track.evictOutOfWindow(), ErrMediaFrameIncomplete)
		for len(track.pending) >= mediaMaxInFlightFramesPerTrack {
			result.noteDrop(track.evictOldest(), ErrMediaFrameIncomplete)
		}
		budget := mediaMaxInFlightBytesPerTrack
		if maxFrameBytes > budget {
			budget = maxFrameBytes
		}
		for track.bytes+int(fragment.frameLen) > budget && len(track.pending) > 0 {
			result.noteDrop(track.evictOldest(), ErrMediaFrameIncomplete)
		}
		if track.bytes+int(fragment.frameLen) > budget {
			result.dropErr = fmt.Errorf("%w: reassembly byte budget %d exceeded", ErrMediaFrameIncomplete, budget)
			return result
		}
		if track.pending == nil {
			track.pending = make(map[mediaReassemblyKey]*mediaPendingFrame)
		}
		track.sequence++
		pending = &mediaPendingFrame{
			key:       key,
			track:     fragment.track,
			keyframe:  fragment.keyframe,
			flags:     fragment.flags,
			timestamp: fragment.timestamp,
			codec:     fragment.codec,
			frameLen:  fragment.frameLen,
			fragCount: fragment.fragCount,
			data:      make([]byte, fragment.frameLen),
			received:  make([]uint64, (int(fragment.frameLen)+63)/64),
			sequence:  track.sequence,
		}
		track.pending[key] = pending
		track.bytes += int(fragment.frameLen)
	}

	_, differs, added := pending.addFragment(fragment.fragOffset, fragment.data)
	if differs {
		track.dropPending(key)
		result.noteDrop(1, fmt.Errorf("%w: overlapping fragment data", ErrMalformedMediaFrame))
		return result
	}
	pending.bytes += added
	if pending.bytes != int(pending.frameLen) {
		return result
	}

	result.frame = transport.MediaFrame{
		Track:      pending.track,
		FrameID:    pending.key.frameID,
		Codec:      pending.codec,
		IsKeyframe: pending.keyframe,
		Flags:      pending.flags,
		Timestamp:  pending.timestamp,
		Data:       pending.data,
	}
	result.complete = true
	track.dropPending(key)
	return result
}

func (pending *mediaPendingFrame) matches(fragment mediaFragment) bool {
	return pending.track == fragment.track &&
		pending.keyframe == fragment.keyframe &&
		pending.flags == fragment.flags &&
		pending.codec == fragment.codec &&
		pending.frameLen == fragment.frameLen &&
		pending.fragCount == fragment.fragCount &&
		pending.timestamp.Equal(fragment.timestamp)
}

// addFragment copies payload into the pending buffer and reports whether the
// range was already covered (duplicate) and whether a duplicate carried
// different bytes (a conflicting overlap).
func (pending *mediaPendingFrame) addFragment(offset uint32, payload []byte) (overlap, differs bool, added int) {
	for index := range payload {
		position := int(offset) + index
		word := position >> 6
		mask := uint64(1) << uint(position&63)
		if pending.received[word]&mask != 0 {
			overlap = true
			if pending.data[position] != payload[index] {
				return true, true, added
			}
			continue
		}
		pending.received[word] |= mask
		pending.data[position] = payload[index]
		added++
	}
	return overlap, false, added
}

func (track *mediaReassemblyTrack) dropPending(key mediaReassemblyKey) bool {
	pending, ok := track.pending[key]
	if !ok {
		return false
	}
	delete(track.pending, key)
	track.bytes -= len(pending.data)
	if track.bytes < 0 {
		track.bytes = 0
	}
	return true
}

func (track *mediaReassemblyTrack) evictOldest() int {
	var oldestKey mediaReassemblyKey
	var oldest *mediaPendingFrame
	for key, pending := range track.pending {
		if oldest == nil || pending.sequence < oldest.sequence {
			oldest = pending
			oldestKey = key
		}
	}
	if oldest == nil {
		return 0
	}
	track.dropPending(oldestKey)
	return 1
}

func (track *mediaReassemblyTrack) evictOutOfWindow() int {
	dropped := 0
	for key := range track.pending {
		diff := int64(key.frameID - track.latestFrameID)
		if diff < 0 && diff < -mediaFrameIDWindow {
			track.dropPending(key)
			dropped++
		}
	}
	return dropped
}

func (track *mediaReassemblyTrack) evictAll() int {
	dropped := len(track.pending)
	for key := range track.pending {
		delete(track.pending, key)
	}
	track.bytes = 0
	return dropped
}

func (reassembler *mediaReassembler) reset() {
	for index := range reassembler.tracks {
		reassembler.tracks[index] = mediaReassemblyTrack{}
	}
}

func (reassembler *mediaReassembler) pendingCount(track transport.MediaTrack) int {
	if track == 0 || int(track) >= len(reassembler.tracks) {
		return 0
	}
	return len(reassembler.tracks[int(track)].pending)
}
