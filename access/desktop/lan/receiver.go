package lan

import (
	"sync"
	"time"
)

// assembly is one incomplete PYW1 frame. data is preallocated to the total
// frame length only after the fixed-fragment geometry has been validated, so a
// single authenticated peer cannot force an allocation larger than the frame
// it announced.
type assembly struct {
	frameID   uint64
	totalLen  int
	fragCount uint16
	data      []byte
	seen      []bool
	got       int
	lastSeen  time.Time
}

// receiver reassembles authenticated video datagrams. All methods that touch
// state are serialized by mu; a Conn has exactly one UDP read loop feeding it,
// but tests and future fan-out can call handle concurrently.
type receiver struct {
	cfg      Config
	mtu      int
	capacity int
	queue    *frameQueue
	stats    *counters

	mu           sync.Mutex
	assemblies   map[uint64]*assembly
	reserved     int
	highestFrame uint64
	haveFrame    bool
	highestSeq   uint64
	haveSeq      bool
	seen         map[uint64]struct{}
}

func newReceiver(cfg Config, mtu int, queue *frameQueue, stats *counters) *receiver {
	return &receiver{
		cfg:        cfg,
		mtu:        mtu,
		capacity:   payloadCapacity(mtu),
		queue:      queue,
		stats:      stats,
		assemblies: make(map[uint64]*assembly),
		seen:       make(map[uint64]struct{}),
	}
}

func (receiver *receiver) handle(packet dataPacket, now time.Time) {
	receiver.mu.Lock()
	defer receiver.mu.Unlock()

	receiver.flushExpiredLocked(now)
	if !receiver.acceptSequenceLocked(packet.Sequence) {
		receiver.stats.packetsDroppedDuplicate.Add(1)
		return
	}

	if packet.TotalLen == 0 || int(packet.TotalLen) > receiver.cfg.MaxFrameSize {
		receiver.stats.framesDroppedOversize.Add(1)
		return
	}
	expected := fragmentCount(int(packet.TotalLen), receiver.capacity)
	if expected <= 0 || expected > int(^uint16(0)) {
		receiver.stats.framesDroppedOversize.Add(1)
		return
	}
	if int(packet.FragCount) != expected || int(packet.FragIndex) >= expected {
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	}
	lastLen := int(packet.TotalLen) - (expected-1)*receiver.capacity
	lastIndex := expected - 1
	switch {
	case lastLen <= 0 || lastLen > receiver.capacity:
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	case int(packet.FragIndex) == lastIndex && int(packet.FragLen) != lastLen:
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	case int(packet.FragIndex) != lastIndex && int(packet.FragLen) != receiver.capacity:
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	case len(packet.Payload) != int(packet.FragLen):
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	}

	if receiver.haveFrame && packet.FrameID <= receiver.highestFrame {
		receiver.stats.framesDroppedStale.Add(1)
		return
	}

	current := receiver.assemblies[packet.FrameID]
	if current == nil {
		if !receiver.makeRoomLocked(int(packet.TotalLen), packet.FrameID) {
			receiver.stats.framesDroppedInFlight.Add(1)
			return
		}
		current = &assembly{
			frameID:   packet.FrameID,
			totalLen:  int(packet.TotalLen),
			fragCount: packet.FragCount,
			data:      make([]byte, int(packet.TotalLen)),
			seen:      make([]bool, expected),
			lastSeen:  now,
		}
		receiver.assemblies[packet.FrameID] = current
		receiver.reserved += current.totalLen
	} else if current.totalLen != int(packet.TotalLen) || current.fragCount != packet.FragCount {
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	}

	index := int(packet.FragIndex)
	if current.seen[index] {
		receiver.stats.packetsDroppedDuplicate.Add(1)
		return
	}
	offset := index * receiver.capacity
	if offset+len(packet.Payload) > current.totalLen {
		receiver.stats.packetsDroppedMalformed.Add(1)
		return
	}
	copy(current.data[offset:offset+len(packet.Payload)], packet.Payload)
	current.seen[index] = true
	current.got += len(packet.Payload)
	current.lastSeen = now

	if current.got != current.totalLen {
		return
	}

	delete(receiver.assemblies, current.frameID)
	receiver.reserved -= current.totalLen
	receiver.stats.framesReassembled.Add(1)

	if receiver.haveFrame && current.frameID <= receiver.highestFrame {
		receiver.stats.framesDroppedStale.Add(1)
		return
	}
	receiver.highestFrame = current.frameID
	receiver.haveFrame = true

	evicted, accepted := receiver.queue.push(current.data)
	if evicted > 0 {
		receiver.stats.framesDroppedQueue.Add(uint64(evicted))
	}
	if !accepted {
		receiver.stats.framesDroppedQueue.Add(1)
		return
	}
	receiver.stats.framesQueued.Add(1)
}

// acceptSequenceLocked implements a windowed replay/duplicate filter. The
// window allows normal LAN reordering while rejecting old duplicates.
func (receiver *receiver) acceptSequenceLocked(sequence uint64) bool {
	if !receiver.haveSeq {
		receiver.haveSeq = true
		receiver.highestSeq = sequence
		receiver.seen[sequence] = struct{}{}
		return true
	}
	if sequence > receiver.highestSeq {
		receiver.seen[receiver.highestSeq] = struct{}{}
		receiver.highestSeq = sequence
		if receiver.highestSeq >= SequenceWindow {
			cutoff := receiver.highestSeq - SequenceWindow
			for value := range receiver.seen {
				if value <= cutoff {
					delete(receiver.seen, value)
				}
			}
		}
		receiver.seen[sequence] = struct{}{}
		return true
	}
	if receiver.highestSeq-sequence >= SequenceWindow {
		return false
	}
	if _, duplicate := receiver.seen[sequence]; duplicate {
		return false
	}
	receiver.seen[sequence] = struct{}{}
	return true
}

func (receiver *receiver) makeRoomLocked(totalLen int, frameID uint64) bool {
	for len(receiver.assemblies)+1 > receiver.cfg.MaxInFlightFrames ||
		receiver.reserved+totalLen > receiver.cfg.MaxInFlightBytes {
		oldestID, found := uint64(0), false
		for id := range receiver.assemblies {
			if !found || id < oldestID {
				oldestID, found = id, true
			}
		}
		if !found || oldestID > frameID {
			return false
		}
		oldest := receiver.assemblies[oldestID]
		delete(receiver.assemblies, oldestID)
		receiver.reserved -= oldest.totalLen
		receiver.stats.framesDroppedIncomplete.Add(1)
	}
	return true
}

func (receiver *receiver) flushExpiredLocked(now time.Time) {
	deadline := now.Add(-receiver.cfg.FrameTimeout)
	for id, current := range receiver.assemblies {
		if current.lastSeen.After(deadline) {
			continue
		}
		delete(receiver.assemblies, id)
		receiver.reserved -= current.totalLen
		receiver.stats.framesDroppedIncomplete.Add(1)
		receiver.stats.reassemblyTimeouts.Add(1)
	}
}

// inFlight returns current incomplete frame and reserved byte counts for tests.
func (receiver *receiver) inFlight() (frames, bytes int) {
	receiver.mu.Lock()
	defer receiver.mu.Unlock()
	return len(receiver.assemblies), receiver.reserved
}
