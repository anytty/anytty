package lan

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func newTestReceiver(t *testing.T, mtu int, configure func(*Config)) (*receiver, *frameQueue, *counters) {
	t.Helper()
	cfg := Config{MTU: mtu}.normalized()
	if configure != nil {
		configure(&cfg)
	}
	queue := newFrameQueue(cfg.MaxQueuedFrames, cfg.MaxQueuedBytes)
	stats := &counters{}
	return newReceiver(cfg, mtu, queue, stats), queue, stats
}

func fragmentsFor(frame []byte, mtu int, frameID uint64, nextSequence *uint64) []dataPacket {
	capacity := payloadCapacity(mtu)
	count := fragmentCount(len(frame), capacity)
	packets := make([]dataPacket, 0, count)
	for index := 0; index < count; index++ {
		start := index * capacity
		end := start + capacity
		if end > len(frame) {
			end = len(frame)
		}
		packets = append(packets, dataPacket{
			Flags:     FlagIntra,
			FrameID:   frameID,
			Sequence:  *nextSequence,
			TotalLen:  uint32(len(frame)),
			FragIndex: uint16(index),
			FragCount: uint16(count),
			FragLen:   uint16(end - start),
			Payload:   frame[start:end],
		})
		*nextSequence++
	}
	return packets
}

func feedPackets(receiver *receiver, packets []dataPacket, now time.Time) {
	for _, packet := range packets {
		receiver.handle(packet, now)
	}
}

func mustPop(t *testing.T, queue *frameQueue) []byte {
	t.Helper()
	frame := queue.pop()
	if frame == nil {
		t.Fatal("expected a complete frame in the queue")
	}
	return frame
}

func TestReceiverReassemblesOutOfOrderFragments(t *testing.T) {
	const mtu = 700
	receiver, queue, stats := newTestReceiver(t, mtu, nil)
	frame := bytes.Repeat([]byte{0x3C}, payloadCapacity(mtu)*2+11)
	var sequence uint64 = 1
	packets := fragmentsFor(frame, mtu, 1, &sequence)
	for left, right := 0, len(packets)-1; left < right; left, right = left+1, right-1 {
		packets[left], packets[right] = packets[right], packets[left]
	}
	feedPackets(receiver, packets, time.Unix(10, 0))
	if got := mustPop(t, queue); !bytes.Equal(got, frame) {
		t.Fatal("reassembled frame mismatch")
	}
	if stats.framesReassembled.Load() != 1 || stats.framesQueued.Load() != 1 {
		t.Fatalf("stats = %#v", stats.snapshot())
	}
	if frames, reserved := receiver.inFlight(); frames != 0 || reserved != 0 {
		t.Fatalf("in-flight after completion = %d frames / %d bytes", frames, reserved)
	}
}

func TestReceiverDropsIncompleteFrameAndDeliversNextIntraFrame(t *testing.T) {
	const mtu = 700
	receiver, queue, stats := newTestReceiver(t, mtu, nil)
	first := bytes.Repeat([]byte{0x11}, payloadCapacity(mtu)*3+5)
	second := bytes.Repeat([]byte{0x22}, payloadCapacity(mtu)*2+9)
	now := time.Unix(20, 0)
	var sequence uint64 = 1
	firstPackets := fragmentsFor(first, mtu, 1, &sequence)
	feedPackets(receiver, firstPackets[:len(firstPackets)-1], now) // lose the last fragment
	secondPackets := fragmentsFor(second, mtu, 2, &sequence)
	feedPackets(receiver, secondPackets, now)

	if got := mustPop(t, queue); !bytes.Equal(got, second) {
		t.Fatal("receiver did not recover with the next intra-only frame")
	}
	if frames, _ := receiver.inFlight(); frames != 1 {
		t.Fatalf("in-flight frames = %d, want 1 incomplete frame", frames)
	}

	// Advancing the clock flushes the incomplete frame without a keyframe wait.
	third := bytes.Repeat([]byte{0x33}, 32)
	later := now.Add(receiver.cfg.FrameTimeout + time.Millisecond)
	thirdPackets := fragmentsFor(third, mtu, 3, &sequence)
	feedPackets(receiver, thirdPackets, later)
	if got := mustPop(t, queue); !bytes.Equal(got, third) {
		t.Fatal("third frame mismatch")
	}
	if stats.framesDroppedIncomplete.Load() != 1 || stats.reassemblyTimeouts.Load() != 1 {
		t.Fatalf("timeout stats = %#v", stats.snapshot())
	}
}

func TestReceiverRejectsDuplicatePacketsAndStaleFrames(t *testing.T) {
	const mtu = 700
	receiver, queue, stats := newTestReceiver(t, mtu, nil)
	frame := bytes.Repeat([]byte{0x44}, payloadCapacity(mtu)+3)
	now := time.Unix(30, 0)
	var sequence uint64 = 100
	packets := fragmentsFor(frame, mtu, 1, &sequence)
	receiver.handle(packets[0], now)
	receiver.handle(packets[0], now) // duplicate sequence and fragment
	if stats.packetsDroppedDuplicate.Load() != 1 {
		t.Fatalf("duplicate packets = %d, want 1", stats.packetsDroppedDuplicate.Load())
	}
	receiver.handle(packets[1], now)
	if got := mustPop(t, queue); !bytes.Equal(got, frame) {
		t.Fatal("frame mismatch after duplicate fragment")
	}

	// A late frame with an older ID must never overwrite the delivered picture.
	var lateSequence uint64 = 1
	late := fragmentsFor(bytes.Repeat([]byte{0x55}, 64), mtu, 0, &lateSequence)
	feedPackets(receiver, late, now)
	if queue.pop() != nil {
		t.Fatal("stale frame was queued")
	}
	if stats.framesDroppedStale.Load() == 0 {
		t.Fatal("stale frame was not counted")
	}
}

func TestReceiverBoundedInFlightMemory(t *testing.T) {
	const mtu = 700
	receiver, queue, stats := newTestReceiver(t, mtu, func(cfg *Config) {
		cfg.MaxInFlightFrames = 1
		cfg.MaxInFlightBytes = 4096
		cfg.MaxFrameSize = 4096
	})
	now := time.Unix(40, 0)
	var sequence uint64 = 1
	first := bytes.Repeat([]byte{0x01}, 3000)
	second := bytes.Repeat([]byte{0x02}, 3000)
	firstPackets := fragmentsFor(first, mtu, 1, &sequence)
	secondPackets := fragmentsFor(second, mtu, 2, &sequence)
	feedPackets(receiver, firstPackets[:1], now)
	feedPackets(receiver, secondPackets[:1], now)
	if stats.framesDroppedIncomplete.Load() != 1 {
		t.Fatalf("evicted incomplete frames = %d, want 1", stats.framesDroppedIncomplete.Load())
	}
	feedPackets(receiver, secondPackets[1:], now)
	if got := mustPop(t, queue); !bytes.Equal(got, second) {
		t.Fatal("newest frame was not reassembled after eviction")
	}
}

func TestReceiverBoundedQueueKeepsNewestFrames(t *testing.T) {
	const mtu = 700
	receiver, queue, stats := newTestReceiver(t, mtu, func(cfg *Config) {
		cfg.MaxQueuedFrames = 2
		cfg.MaxQueuedBytes = 1 << 20
	})
	now := time.Unix(50, 0)
	var sequence uint64 = 1
	frames := [][]byte{
		bytes.Repeat([]byte{0xA1}, 100),
		bytes.Repeat([]byte{0xB2}, 100),
		bytes.Repeat([]byte{0xC3}, 100),
	}
	for index, frame := range frames {
		feedPackets(receiver, fragmentsFor(frame, mtu, uint64(index+1), &sequence), now)
	}
	first := mustPop(t, queue)
	second := mustPop(t, queue)
	if !bytes.Equal(first, frames[1]) || !bytes.Equal(second, frames[2]) {
		t.Fatal("queue did not retain the newest frames")
	}
	if queue.pop() != nil {
		t.Fatal("queue exceeded its frame bound")
	}
	if stats.framesDroppedQueue.Load() != 1 {
		t.Fatalf("queue drops = %d, want 1", stats.framesDroppedQueue.Load())
	}
}

func TestReceiverRejectsOversizeAndMalformedGeometry(t *testing.T) {
	const mtu = 700
	receiver, _, stats := newTestReceiver(t, mtu, func(cfg *Config) {
		cfg.MaxFrameSize = 512
	})
	now := time.Unix(60, 0)
	oversize := dataPacket{FrameID: 1, Sequence: 1, TotalLen: 513, FragIndex: 0, FragCount: 1, FragLen: 513}
	receiver.handle(oversize, now)
	if stats.framesDroppedOversize.Load() != 1 {
		t.Fatalf("oversize drops = %d", stats.framesDroppedOversize.Load())
	}

	badGeometry := dataPacket{FrameID: 2, Sequence: 2, TotalLen: 100, FragIndex: 0, FragCount: 9, FragLen: 100}
	receiver.handle(badGeometry, now)
	if stats.packetsDroppedMalformed.Load() != 1 {
		t.Fatalf("malformed drops = %d", stats.packetsDroppedMalformed.Load())
	}

	badLastLength := dataPacket{FrameID: 3, Sequence: 3, TotalLen: 100, FragIndex: 0, FragCount: 1, FragLen: 99}
	receiver.handle(badLastLength, now)
	if stats.packetsDroppedMalformed.Load() != 2 {
		t.Fatalf("malformed drops after last-length mismatch = %d", stats.packetsDroppedMalformed.Load())
	}
}

func TestPayloadCapacityAndFragmentGeometry(t *testing.T) {
	for _, mtu := range []int{576, 1200, 1400} {
		capacity := payloadCapacity(mtu)
		if capacity <= 0 {
			t.Fatalf("MTU %d has non-positive capacity", mtu)
		}
		for _, size := range []int{1, capacity - 1, capacity, capacity + 1, capacity*3 + 7} {
			count := fragmentCount(size, capacity)
			if count != (size+capacity-1)/capacity {
				t.Fatalf("size %d count = %d", size, count)
			}
			last := size - (count-1)*capacity
			if last <= 0 || last > capacity {
				t.Fatalf("size %d last fragment = %d", size, last)
			}
		}
	}
}

func TestSequenceWindowAcceptsReorderingAndRejectsReplay(t *testing.T) {
	receiver, _, _ := newTestReceiver(t, 1200, nil)
	for sequence := uint64(1); sequence <= SequenceWindow; sequence++ {
		if !receiver.acceptSequenceLocked(sequence) {
			t.Fatalf("sequence %d rejected", sequence)
		}
	}
	if receiver.acceptSequenceLocked(SequenceWindow - 10) {
		t.Fatal("old duplicate accepted")
	}
	if !receiver.acceptSequenceLocked(SequenceWindow + 10) {
		t.Fatal("new sequence rejected")
	}
	if receiver.acceptSequenceLocked(SequenceWindow + 10) {
		t.Fatal("current duplicate accepted")
	}
	if receiver.acceptSequenceLocked(1) {
		t.Fatal("expired sequence accepted")
	}
}

func TestReceiverFrameIDProgressIsMonotonic(t *testing.T) {
	receiver, queue, _ := newTestReceiver(t, 1200, func(cfg *Config) {
		cfg.MaxQueuedFrames = 8
	})
	now := time.Unix(70, 0)
	var sequence uint64 = 1
	for frameID := uint64(1); frameID <= 5; frameID++ {
		frame := []byte(fmt.Sprintf("frame-%d", frameID))
		feedPackets(receiver, fragmentsFor(frame, 1200, frameID, &sequence), now)
	}
	for frameID := uint64(1); frameID <= 5; frameID++ {
		got := mustPop(t, queue)
		want := fmt.Sprintf("frame-%d", frameID)
		if string(got) != want {
			t.Fatalf("frame = %q, want %q", got, want)
		}
	}
}
