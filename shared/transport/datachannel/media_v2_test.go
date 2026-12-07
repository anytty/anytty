package datachannel

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

func testMediaFrame(frameID uint64, dataLen int, keyframe bool) transport.MediaFrame {
	data := make([]byte, dataLen)
	for index := range data {
		data[index] = byte(index)
	}
	frame := transport.MediaFrame{
		Track:      transport.MediaTrackVideo,
		FrameID:    frameID,
		Codec:      "h264",
		IsKeyframe: keyframe,
		Flags:      0x0a,
		Timestamp:  time.Unix(1_700_000_000, int64(frameID)*1_000_000).UTC(),
		Data:       data,
	}
	if dataLen >= 5 {
		copy(data, []byte{0x00, 0x00, 0x00, 0x01, 0x67})
	}
	return frame
}

func decodeTestFragments(t *testing.T, messages [][]byte) []mediaFragment {
	t.Helper()
	fragments := make([]mediaFragment, 0, len(messages))
	for index, message := range messages {
		envelope, err := decodeMediaMessage(message, mediaMaxFrameBytes)
		if err != nil {
			t.Fatalf("decode fragment %d: %v", index, err)
		}
		if envelope.kind != mediaMessageFragment {
			t.Fatalf("decode fragment %d kind = %d, want fragment", index, envelope.kind)
		}
		fragments = append(fragments, envelope.fragment)
	}
	return fragments
}

func TestMediaV2EncodeDecodeSingleFragment(t *testing.T) {
	frame := testMediaFrame(7, 128, true)
	messages, err := encodeMediaFrameV2Fragments(frame, mediaMaxMessageBytes, mediaMaxFrameBytes, 3)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("single-fragment frame produced %d messages", len(messages))
	}
	if messages[0][4] != mediaVersionV2 {
		t.Fatalf("wire version = %d, want 2", messages[0][4])
	}
	fragments := decodeTestFragments(t, messages)
	if fragments[0].frameID != frame.FrameID || fragments[0].epoch != 3 ||
		fragments[0].fragCount != 1 || fragments[0].fragIndex != 0 || fragments[0].fragOffset != 0 ||
		fragments[0].frameLen != uint32(len(frame.Data)) || fragments[0].codec != frame.Codec {
		t.Fatalf("decoded fragment metadata = %+v", fragments[0])
	}

	var reassembler mediaReassembler
	result := reassembler.push(fragments[0], mediaMaxFrameBytes)
	if !result.complete {
		t.Fatalf("single fragment did not complete the frame: %+v", result)
	}
	assertMediaFrameEqual(t, result.frame, frame)
	if result.droppedFrames != 0 || result.dropErr != nil {
		t.Fatalf("single fragment drops = %d / %v", result.droppedFrames, result.dropErr)
	}
}

func TestMediaV2MultiFragmentOutOfOrder(t *testing.T) {
	frame := testMediaFrame(8, 1000, true)
	messages, err := encodeMediaFrameV2Fragments(frame, 128, mediaMaxFrameBytes, 9)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(messages) < 4 {
		t.Fatalf("expected several fragments, got %d", len(messages))
	}
	fragments := decodeTestFragments(t, messages)

	var reassembler mediaReassembler
	for index := len(fragments) - 1; index >= 0; index-- {
		result := reassembler.push(fragments[index], mediaMaxFrameBytes)
		if index > 0 && result.complete {
			t.Fatalf("frame completed after fragment %d of %d", index, len(fragments))
		}
		if result.droppedFrames != 0 || result.dropErr != nil {
			t.Fatalf("unexpected drop at fragment %d: %+v", index, result)
		}
		if index == 0 {
			if !result.complete {
				t.Fatal("reassembled frame did not complete")
			}
			assertMediaFrameEqual(t, result.frame, frame)
		}
	}
	if got := reassembler.pendingCount(transport.MediaTrackVideo); got != 0 {
		t.Fatalf("pending frames after completion = %d", got)
	}
}

func TestMediaV2DuplicateFragmentIsIgnored(t *testing.T) {
	frame := testMediaFrame(9, 400, false)
	messages, err := encodeMediaFrameV2Fragments(frame, 128, mediaMaxFrameBytes, 1)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	fragments := decodeTestFragments(t, messages)

	var reassembler mediaReassembler
	first := reassembler.push(fragments[0], mediaMaxFrameBytes)
	if first.complete || first.dropErr != nil {
		t.Fatalf("first fragment result = %+v", first)
	}
	duplicate := reassembler.push(fragments[0], mediaMaxFrameBytes)
	if duplicate.complete || duplicate.dropErr != nil || duplicate.droppedFrames != 0 {
		t.Fatalf("duplicate fragment result = %+v", duplicate)
	}
	for index := 1; index < len(fragments); index++ {
		result := reassembler.push(fragments[index], mediaMaxFrameBytes)
		if result.dropErr != nil || result.droppedFrames != 0 {
			t.Fatalf("fragment %d after duplicate: %+v", index, result)
		}
		if index == len(fragments)-1 {
			if !result.complete {
				t.Fatal("frame with duplicate fragment did not complete")
			}
			assertMediaFrameEqual(t, result.frame, frame)
		}
	}
}

func TestMediaV2MissingFragmentNeverCompletes(t *testing.T) {
	frame := testMediaFrame(13, 600, true)
	messages, err := encodeMediaFrameV2Fragments(frame, 128, mediaMaxFrameBytes, 5)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	fragments := decodeTestFragments(t, messages)

	var reassembler mediaReassembler
	missing := len(fragments) / 2
	for index, fragment := range fragments {
		if index == missing {
			continue
		}
		result := reassembler.push(fragment, mediaMaxFrameBytes)
		if result.complete {
			t.Fatalf("frame completed with fragment %d missing", missing)
		}
	}
	if got := reassembler.pendingCount(transport.MediaTrackVideo); got != 1 {
		t.Fatalf("pending incomplete frames = %d, want 1", got)
	}

	result := reassembler.push(fragments[missing], mediaMaxFrameBytes)
	if !result.complete {
		t.Fatal("frame did not complete after the missing fragment arrived")
	}
	assertMediaFrameEqual(t, result.frame, frame)
	if got := reassembler.pendingCount(transport.MediaTrackVideo); got != 0 {
		t.Fatalf("pending frames after completion = %d", got)
	}
}

func TestMediaV2ControlMessages(t *testing.T) {
	keyframe := encodeMediaControlV2(mediaMessageKeyframe, nil)
	envelope, err := decodeMediaMessage(keyframe, mediaMaxFrameBytes)
	if err != nil || envelope.kind != mediaMessageKeyframe {
		t.Fatalf("keyframe control = %+v, %v", envelope, err)
	}

	payload := make([]byte, 8)
	binary.BigEndian.PutUint64(payload, 1_500_000)
	bitrate := encodeMediaControlV2(mediaMessageTargetBitrate, payload)
	envelope, err = decodeMediaMessage(bitrate, mediaMaxFrameBytes)
	if err != nil || envelope.kind != mediaMessageTargetBitrate || envelope.bitrateBPS != 1_500_000 {
		t.Fatalf("bitrate control = %+v, %v", envelope, err)
	}

	// Control messages must not smuggle frame metadata or payload.
	bad := append([]byte(nil), keyframe...)
	binary.BigEndian.PutUint16(bad[44:46], 1)
	if _, err := decodeMediaMessage(bad, mediaMaxFrameBytes); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("keyframe with fragment count = %v", err)
	}
	if _, err := decodeMediaMessage(bitrate[:len(bitrate)-1], mediaMaxFrameBytes); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("short bitrate payload = %v", err)
	}
}

func TestMediaV2ConflictingOverlapDropsFrame(t *testing.T) {
	frame := testMediaFrame(10, 8, false)
	first := encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameID: frame.FrameID, epoch: 1,
		frameLen: 8, fragIndex: 0, fragOffset: 0, fragCount: 2, codec: "h264",
		data: []byte{1, 2, 3, 4},
	})
	conflict := encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameID: frame.FrameID, epoch: 1,
		frameLen: 8, fragIndex: 0, fragOffset: 0, fragCount: 2, codec: "h264",
		data: []byte{9, 9, 9, 9},
	})
	fragments := decodeTestFragments(t, [][]byte{first, conflict})

	var reassembler mediaReassembler
	if result := reassembler.push(fragments[0], mediaMaxFrameBytes); result.dropErr != nil {
		t.Fatalf("first fragment: %+v", result)
	}
	result := reassembler.push(fragments[1], mediaMaxFrameBytes)
	if result.droppedFrames != 1 || !errors.Is(result.dropErr, ErrMalformedMediaFrame) {
		t.Fatalf("overlap result = %+v", result)
	}
	if got := reassembler.pendingCount(transport.MediaTrackVideo); got != 0 {
		t.Fatalf("pending frames after overlap = %d", got)
	}
}

func TestMediaV2InvalidFragmentsAreRejected(t *testing.T) {
	cases := []struct {
		name     string
		fragment mediaFragment
	}{
		{
			name: "zero length abnormal",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 0, fragOffset: 0, fragCount: 2,
			},
		},
		{
			name: "zero fragment count",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 0, fragOffset: 0, fragCount: 0, data: []byte{1},
			},
		},
		{
			name: "index beyond count",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 2, fragOffset: 0, fragCount: 2, data: []byte{1},
			},
		},
		{
			name: "offset beyond frame",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 0, fragOffset: 9, fragCount: 2, data: []byte{1},
			},
		},
		{
			name: "offset plus payload beyond frame",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 1, fragOffset: 6, fragCount: 2, data: []byte{1, 2, 3, 4},
			},
		},
		{
			name: "first fragment nonzero offset",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 0, fragOffset: 2, fragCount: 2, data: []byte{1, 2},
			},
		},
		{
			name: "non-first fragment at offset zero",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 1, fragOffset: 0, fragCount: 3, data: []byte{1, 2},
			},
		},
		{
			name: "last fragment short of frame length",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 8, fragIndex: 1, fragOffset: 4, fragCount: 2, data: []byte{1, 2},
			},
		},
		{
			name: "more fragments than bytes",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 2, fragIndex: 0, fragOffset: 0, fragCount: 3, data: []byte{1},
			},
		},
		{
			name: "invalid track",
			fragment: mediaFragment{
				track: transport.MediaTrack(9), frameLen: 1, fragIndex: 0, fragOffset: 0, fragCount: 1, data: []byte{1},
			},
		},
		{
			name: "codec too long",
			fragment: mediaFragment{
				track: transport.MediaTrackVideo, frameLen: 1, fragIndex: 0, fragOffset: 0, fragCount: 1,
				codec: string(make([]byte, mediaMaxCodecBytes+1)), data: []byte{1},
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			message := encodeMediaV2Fragment(testCase.fragment)
			if _, err := decodeMediaMessage(message, mediaMaxFrameBytes); !errors.Is(err, ErrMalformedMediaFrame) {
				t.Fatalf("decode error = %v, want ErrMalformedMediaFrame", err)
			}
		})
	}

	if _, err := decodeMediaMessage([]byte{0x41}, mediaMaxFrameBytes); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("short message error = %v", err)
	}
	badVersion := append([]byte(nil), encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameLen: 1, fragIndex: 0, fragOffset: 0, fragCount: 1, data: []byte{1},
	})...)
	badVersion[4] = 99
	if _, err := decodeMediaMessage(badVersion, mediaMaxFrameBytes); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("bad version error = %v", err)
	}
}

func TestMediaV2EmptyFrameRoundTrip(t *testing.T) {
	frame := transport.MediaFrame{
		Track:      transport.MediaTrackAudio,
		FrameID:    11,
		Codec:      "h264",
		IsKeyframe: false,
	}
	messages, err := encodeMediaFrameV2Fragments(frame, mediaMaxMessageBytes, mediaMaxFrameBytes, 0)
	if err != nil {
		t.Fatalf("encode empty frame: %v", err)
	}
	fragments := decodeTestFragments(t, messages)
	var reassembler mediaReassembler
	result := reassembler.push(fragments[0], mediaMaxFrameBytes)
	if !result.complete {
		t.Fatalf("empty frame did not complete: %+v", result)
	}
	if len(result.frame.Data) != 0 {
		t.Fatalf("empty frame data length = %d", len(result.frame.Data))
	}
	if result.frame.Track != transport.MediaTrackAudio || result.frame.Codec != "h264" {
		t.Fatalf("empty frame metadata = %+v", result.frame)
	}
}

func TestMediaV2MaxFrameEnforced(t *testing.T) {
	oversize := testMediaFrame(12, mediaMaxFrameBytes+1, false)
	if _, err := encodeMediaFrameV2Fragments(oversize, mediaMaxMessageBytes, mediaMaxFrameBytes, 0); !errors.Is(err, transport.ErrFrameTooLarge) {
		t.Fatalf("oversize encode = %v, want ErrFrameTooLarge", err)
	}
	longCodec := transport.MediaFrame{
		Track: transport.MediaTrackVideo,
		Codec: string(make([]byte, mediaMaxCodecBytes+1)),
		Data:  []byte{1},
	}
	if _, err := encodeMediaFrameV2Fragments(longCodec, mediaMaxMessageBytes, mediaMaxFrameBytes, 0); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("long codec encode = %v, want ErrMalformedMediaFrame", err)
	}

	// A wire frame whose declared frame length exceeds the session ceiling is
	// rejected before it can allocate a reassembly buffer.
	message := encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameLen: mediaMaxFrameBytes + 1,
		fragIndex: 0, fragOffset: 0, fragCount: 1, data: []byte{1},
	})
	if _, err := decodeMediaMessage(message, mediaMaxFrameBytes); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("oversize wire frame = %v, want ErrMalformedMediaFrame", err)
	}
}

func TestMediaV2EpochSwitchDropsIncompleteFrames(t *testing.T) {
	incomplete := testMediaFrame(20, 400, true)
	oldMessages, err := encodeMediaFrameV2Fragments(incomplete, 128, mediaMaxFrameBytes, 1)
	if err != nil {
		t.Fatalf("encode old frame: %v", err)
	}
	oldFragments := decodeTestFragments(t, oldMessages)

	fresh := testMediaFrame(21, 10, false)
	freshMessages, err := encodeMediaFrameV2Fragments(fresh, 128, mediaMaxFrameBytes, 2)
	if err != nil {
		t.Fatalf("encode fresh frame: %v", err)
	}
	freshFragments := decodeTestFragments(t, freshMessages)

	var reassembler mediaReassembler
	if result := reassembler.push(oldFragments[0], mediaMaxFrameBytes); result.dropErr != nil {
		t.Fatalf("old fragment: %+v", result)
	}
	result := reassembler.push(freshFragments[0], mediaMaxFrameBytes)
	if result.droppedFrames != 1 || !errors.Is(result.dropErr, ErrMediaFrameIncomplete) {
		t.Fatalf("epoch switch result = %+v", result)
	}
	if !result.complete {
		t.Fatal("fresh epoch frame did not complete")
	}
	assertMediaFrameEqual(t, result.frame, fresh)
	if got := reassembler.pendingCount(transport.MediaTrackVideo); got != 0 {
		t.Fatalf("pending frames after epoch switch = %d", got)
	}

	// A fragment from the old epoch can no longer seed a new frame.
	stale := reassembler.push(oldFragments[1], mediaMaxFrameBytes)
	if stale.dropErr == nil || !errors.Is(stale.dropErr, ErrMediaFrameIncomplete) {
		t.Fatalf("stale epoch result = %+v", stale)
	}
}

func TestMediaV2OutOfWindowFrameEvicted(t *testing.T) {
	oldFrame := testMediaFrame(30, 400, false)
	oldMessages, err := encodeMediaFrameV2Fragments(oldFrame, 128, mediaMaxFrameBytes, 1)
	if err != nil {
		t.Fatalf("encode old: %v", err)
	}
	oldFragments := decodeTestFragments(t, oldMessages)

	newFrame := testMediaFrame(30+mediaFrameIDWindow+10, 5, false)
	newMessages, err := encodeMediaFrameV2Fragments(newFrame, 128, mediaMaxFrameBytes, 1)
	if err != nil {
		t.Fatalf("encode new: %v", err)
	}
	newFragments := decodeTestFragments(t, newMessages)

	var reassembler mediaReassembler
	if result := reassembler.push(oldFragments[0], mediaMaxFrameBytes); result.dropErr != nil {
		t.Fatalf("old fragment: %+v", result)
	}
	result := reassembler.push(newFragments[0], mediaMaxFrameBytes)
	if result.droppedFrames != 1 || !errors.Is(result.dropErr, ErrMediaFrameIncomplete) {
		t.Fatalf("window eviction result = %+v", result)
	}
	if !result.complete {
		t.Fatal("new frame did not complete")
	}

	// A late fragment that is now outside the window is rejected immediately.
	late := reassembler.push(oldFragments[0], mediaMaxFrameBytes)
	if late.dropErr == nil || !errors.Is(late.dropErr, ErrMediaFrameIncomplete) {
		t.Fatalf("late fragment result = %+v", late)
	}
	if got := reassembler.pendingCount(transport.MediaTrackVideo); got != 0 {
		t.Fatalf("pending frames after window rejection = %d", got)
	}
}

func TestMediaV2InFlightFrameCap(t *testing.T) {
	var reassembler mediaReassembler
	totalDropped := 0
	for index := 0; index < mediaMaxInFlightFramesPerTrack+3; index++ {
		frame := testMediaFrame(uint64(100+index), 400, false)
		messages, err := encodeMediaFrameV2Fragments(frame, 128, mediaMaxFrameBytes, 1)
		if err != nil {
			t.Fatalf("encode frame %d: %v", index, err)
		}
		fragments := decodeTestFragments(t, messages)
		result := reassembler.push(fragments[0], mediaMaxFrameBytes)
		totalDropped += result.droppedFrames
		if got := reassembler.pendingCount(transport.MediaTrackVideo); got > mediaMaxInFlightFramesPerTrack {
			t.Fatalf("pending frames = %d, cap = %d", got, mediaMaxInFlightFramesPerTrack)
		}
	}
	if totalDropped < 3 {
		t.Fatalf("evicted frames = %d, want >= 3", totalDropped)
	}
}

func TestMediaV2InconsistentFragmentMetadataDropsFrame(t *testing.T) {
	frame := testMediaFrame(40, 8, false)
	first := encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameLen: 8, frameID: frame.FrameID, epoch: 1,
		fragIndex: 0, fragOffset: 0, fragCount: 2, codec: "h264", flags: 1,
		data: []byte{1, 2, 3, 4},
	})
	changed := encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameLen: 8, frameID: frame.FrameID, epoch: 1,
		fragIndex: 1, fragOffset: 4, fragCount: 2, codec: "h264", flags: 2,
		data: []byte{5, 6, 7, 8},
	})
	fragments := decodeTestFragments(t, [][]byte{first, changed})

	var reassembler mediaReassembler
	if result := reassembler.push(fragments[0], mediaMaxFrameBytes); result.dropErr != nil {
		t.Fatalf("first fragment: %+v", result)
	}
	result := reassembler.push(fragments[1], mediaMaxFrameBytes)
	if result.droppedFrames != 1 || !errors.Is(result.dropErr, ErrMalformedMediaFrame) {
		t.Fatalf("metadata mismatch result = %+v", result)
	}
}

func TestMediaSessionV2MultiFragmentSendStats(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, 128)
	serverMedia := newMediaSession(serverChannel, 128)
	defer clientMedia.Close()
	defer serverMedia.Close()

	frame := testMediaFrame(50, 900, true)
	if err := clientMedia.SendFrame(context.Background(), frame); err != nil {
		t.Fatalf("SendFrame: %v", err)
	}
	if got := clientChannel.sendCalls; got < 2 {
		t.Fatalf("media send calls = %d, want several fragments", got)
	}
	sent := clientMedia.Stats()
	if sent.FramesSent != 1 || sent.KeyframesSent != 1 || sent.LastFrameID != frame.FrameID {
		t.Fatalf("sent stats = %+v", sent)
	}
	got, err := serverMedia.RecvFrame(context.Background())
	if err != nil {
		t.Fatalf("RecvFrame: %v", err)
	}
	assertMediaFrameEqual(t, got, frame)
	received := serverMedia.Stats()
	if received.KeyframesRecv != 1 || received.LastFrameID != frame.FrameID || received.FramesDropped != 0 {
		t.Fatalf("received stats = %+v", received)
	}
}

func TestMediaSessionV2OutOfOrderAndIncomplete(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, 160)
	serverMedia := newMediaSession(serverChannel, 160)
	defer clientMedia.Close()
	defer serverMedia.Close()

	frame := testMediaFrame(55, 900, true)
	messages, err := encodeMediaFrameV2Fragments(frame, clientMedia.maxMessageBytes, clientMedia.maxFrameBytes, 0)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(messages) < 3 {
		t.Fatalf("expected several fragments, got %d", len(messages))
	}
	// Deliver every fragment except the first in order, then the leading
	// fragment last. The frame must not surface until the final fragment.
	for index := 1; index < len(messages); index++ {
		if err := clientChannel.Send(messages[index]); err != nil {
			t.Fatalf("send fragment %d: %v", index, err)
		}
	}
	shortCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if got, err := serverMedia.RecvFrame(shortCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("RecvFrame with missing fragment = %+v, %v; want deadline", got, err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 0 {
		t.Fatalf("FramesDropped while frame is still assembling = %d", got)
	}
	if err := clientChannel.Send(messages[0]); err != nil {
		t.Fatalf("send missing fragment: %v", err)
	}
	got, err := serverMedia.RecvFrame(context.Background())
	if err != nil {
		t.Fatalf("RecvFrame after missing fragment: %v", err)
	}
	assertMediaFrameEqual(t, got, frame)
}

func TestMediaSessionEpochSwitchCountsIncompleteDrops(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	serverMedia := newMediaSession(serverChannel, 160)
	defer serverMedia.Close()

	oldFrame := testMediaFrame(70, 900, true)
	oldMessages, err := encodeMediaFrameV2Fragments(oldFrame, 160, mediaMaxFrameBytes, 1)
	if err != nil {
		t.Fatalf("encode old: %v", err)
	}
	if err := clientChannel.Send(oldMessages[0]); err != nil {
		t.Fatalf("send old fragment: %v", err)
	}

	freshFrame := testMediaFrame(71, 20, false)
	freshMessages, err := encodeMediaFrameV2Fragments(freshFrame, 160, mediaMaxFrameBytes, 2)
	if err != nil {
		t.Fatalf("encode fresh: %v", err)
	}
	if err := clientChannel.Send(freshMessages[0]); err != nil {
		t.Fatalf("send fresh frame: %v", err)
	}

	stats := serverMedia.Stats()
	if stats.FramesDropped != 1 {
		t.Fatalf("FramesDropped after epoch switch = %d, want 1", stats.FramesDropped)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMediaFrameIncomplete) {
		t.Fatalf("LastDropError = %v, want ErrMediaFrameIncomplete", err)
	}
	got, err := serverMedia.RecvFrame(context.Background())
	if err != nil {
		t.Fatalf("RecvFrame: %v", err)
	}
	assertMediaFrameEqual(t, got, freshFrame)
}

func TestMediaSessionSetSendEpochEvictsOldIncomplete(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, 160)
	serverMedia := newMediaSession(serverChannel, 160)
	defer clientMedia.Close()
	defer serverMedia.Close()

	oldFrame := testMediaFrame(72, 900, true)
	oldMessages, err := encodeMediaFrameV2Fragments(oldFrame, 160, mediaMaxFrameBytes, 0)
	if err != nil {
		t.Fatalf("encode old: %v", err)
	}
	if err := clientChannel.Send(oldMessages[0]); err != nil {
		t.Fatalf("send old fragment: %v", err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 0 {
		t.Fatalf("FramesDropped before epoch switch = %d", got)
	}

	clientMedia.SetSendEpoch(1)
	freshFrame := testMediaFrame(73, 20, false)
	if err := clientMedia.SendFrame(context.Background(), freshFrame); err != nil {
		t.Fatalf("SendFrame after epoch switch: %v", err)
	}
	stats := serverMedia.Stats()
	if stats.FramesDropped != 1 {
		t.Fatalf("FramesDropped after epoch switch = %d, want 1", stats.FramesDropped)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMediaFrameIncomplete) {
		t.Fatalf("LastDropError = %v, want ErrMediaFrameIncomplete", err)
	}
	got, err := serverMedia.RecvFrame(context.Background())
	if err != nil {
		t.Fatalf("RecvFrame: %v", err)
	}
	assertMediaFrameEqual(t, got, freshFrame)
}

func TestMediaSessionRejectsV1Frames(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	serverMedia := newMediaSession(serverChannel, mediaMaxMessageBytes)
	defer serverMedia.Close()

	frame := testMediaFrame(60, 4096, true)
	messages, err := encodeMediaFrameV2Fragments(frame, mediaMaxMessageBytes, mediaMaxFrameBytes, 0)
	if err != nil {
		t.Fatalf("encode v2: %v", err)
	}
	v1 := append([]byte(nil), messages[0]...)
	v1[4] = 1
	if err := clientChannel.Send(v1); err != nil {
		t.Fatalf("send v1: %v", err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 1 {
		t.Fatalf("FramesDropped after v1 message = %d, want 1", got)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("LastDropError = %v, want ErrMalformedMediaFrame", err)
	}

	// The next v2 frame is still delivered in full.
	if err := clientChannel.Send(messages[0]); err != nil {
		t.Fatalf("send v2: %v", err)
	}
	got, err := serverMedia.RecvFrame(context.Background())
	if err != nil {
		t.Fatalf("RecvFrame(v2): %v", err)
	}
	assertMediaFrameEqual(t, got, frame)
}

func TestMediaSessionMalformedV2FragmentCountsDrop(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	serverMedia := newMediaSession(serverChannel, mediaMaxMessageBytes)
	defer serverMedia.Close()

	// The last fragment declares an end short of the frame length; validation
	// rejects it instead of leaving a frame that can never complete.
	bad := encodeMediaV2Fragment(mediaFragment{
		track: transport.MediaTrackVideo, frameLen: 8,
		fragIndex: 1, fragOffset: 4, fragCount: 2, data: []byte{1, 2},
	})
	if err := clientChannel.Send(bad); err != nil {
		t.Fatalf("send malformed fragment: %v", err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 1 {
		t.Fatalf("FramesDropped = %d, want 1", got)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("LastDropError = %v", err)
	}

	// A valid v2 single-fragment frame still arrives afterwards.
	frame := testMediaFrame(61, 32, false)
	messages, err := encodeMediaFrameV2Fragments(frame, mediaMaxMessageBytes, mediaMaxFrameBytes, 0)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := clientChannel.Send(messages[0]); err != nil {
		t.Fatalf("send valid fragment: %v", err)
	}
	got, err := serverMedia.RecvFrame(context.Background())
	if err != nil || !bytes.Equal(got.Data, frame.Data) {
		t.Fatalf("RecvFrame after malformed = %+v, %v", got, err)
	}
}
