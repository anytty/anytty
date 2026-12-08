package lan

import "sync/atomic"

// Stats is a point-in-time snapshot. Counters are monotonic for the lifetime of
// a Conn or Server.
type Stats struct {
	PacketsSent       uint64
	PacketsReceived   uint64
	BytesSent         uint64
	BytesReceived     uint64
	FramesSent        uint64
	FramesReassembled uint64
	FramesQueued      uint64
	FramesReceived    uint64

	FramesDroppedIncomplete uint64
	FramesDroppedStale      uint64
	FramesDroppedQueue      uint64
	FramesDroppedOversize   uint64
	FramesDroppedInFlight   uint64

	PacketsDroppedMalformed  uint64
	PacketsDroppedAuth       uint64
	PacketsDroppedDuplicate  uint64
	PacketsDroppedUnknownTag uint64
	PacketsDroppedAddress    uint64
	ReassemblyTimeouts       uint64
}

type counters struct {
	packetsSent     atomic.Uint64
	packetsReceived atomic.Uint64
	bytesSent       atomic.Uint64
	bytesReceived   atomic.Uint64

	framesSent              atomic.Uint64
	framesReassembled       atomic.Uint64
	framesQueued            atomic.Uint64
	framesReceived          atomic.Uint64
	framesDroppedIncomplete atomic.Uint64
	framesDroppedStale      atomic.Uint64
	framesDroppedQueue      atomic.Uint64
	framesDroppedOversize   atomic.Uint64
	framesDroppedInFlight   atomic.Uint64

	packetsDroppedMalformed  atomic.Uint64
	packetsDroppedAuth       atomic.Uint64
	packetsDroppedDuplicate  atomic.Uint64
	packetsDroppedUnknownTag atomic.Uint64
	packetsDroppedAddress    atomic.Uint64
	reassemblyTimeouts       atomic.Uint64
}

func (counters *counters) snapshot() Stats {
	if counters == nil {
		return Stats{}
	}
	return Stats{
		PacketsSent:              counters.packetsSent.Load(),
		PacketsReceived:          counters.packetsReceived.Load(),
		BytesSent:                counters.bytesSent.Load(),
		BytesReceived:            counters.bytesReceived.Load(),
		FramesSent:               counters.framesSent.Load(),
		FramesReassembled:        counters.framesReassembled.Load(),
		FramesQueued:             counters.framesQueued.Load(),
		FramesReceived:           counters.framesReceived.Load(),
		FramesDroppedIncomplete:  counters.framesDroppedIncomplete.Load(),
		FramesDroppedStale:       counters.framesDroppedStale.Load(),
		FramesDroppedQueue:       counters.framesDroppedQueue.Load(),
		FramesDroppedOversize:    counters.framesDroppedOversize.Load(),
		FramesDroppedInFlight:    counters.framesDroppedInFlight.Load(),
		PacketsDroppedMalformed:  counters.packetsDroppedMalformed.Load(),
		PacketsDroppedAuth:       counters.packetsDroppedAuth.Load(),
		PacketsDroppedDuplicate:  counters.packetsDroppedDuplicate.Load(),
		PacketsDroppedUnknownTag: counters.packetsDroppedUnknownTag.Load(),
		PacketsDroppedAddress:    counters.packetsDroppedAddress.Load(),
		ReassemblyTimeouts:       counters.reassemblyTimeouts.Load(),
	}
}

func (counters *counters) recordMalformed(err error) {
	if err == nil {
		return
	}
	switch {
	case err == ErrAuthentication:
		counters.packetsDroppedAuth.Add(1)
	default:
		counters.packetsDroppedMalformed.Add(1)
	}
}
