package desktop

import (
	"sort"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4/pkg/media"
)

type syntheticFrame struct {
	at      time.Duration
	packets []*rtp.Packet
	key     bool
}

func syntheticH264Frames(frameCount int) []syntheticFrame {
	payloader := &codecs.H264Payloader{}
	sequence := uint16(1000)
	timestamp := uint32(0)
	frames := make([]syntheticFrame, 0, frameCount)
	for index := 0; index < frameCount; index++ {
		key := index == 0 || index%30 == 0
		nalType := byte(0x41)
		size := 300
		if key {
			nalType = 0x65
			size = 5000
		}
		nal := make([]byte, size)
		nal[0] = nalType
		for offset := 1; offset < len(nal); offset++ {
			nal[offset] = byte(index + offset)
		}
		payloads := payloader.Payload(1000, nal)
		packets := make([]*rtp.Packet, 0, len(payloads))
		for payloadIndex, payload := range payloads {
			packets = append(packets, &rtp.Packet{
				Header: rtp.Header{
					Version:        2,
					PayloadType:    96,
					SequenceNumber: sequence,
					Timestamp:      timestamp,
					SSRC:           77,
					Marker:         payloadIndex == len(payloads)-1,
				},
				Payload: append([]byte(nil), payload...),
			})
			sequence++
		}
		frames = append(frames, syntheticFrame{
			at:      time.Duration(index) * 33 * time.Millisecond,
			packets: packets,
			key:     key,
		})
		timestamp += 3000
	}
	return frames
}

type simWindow struct {
	start time.Duration
	end   time.Duration
}

type simPacket struct {
	at     time.Duration
	packet *rtp.Packet
}

type receiverSim struct {
	receiver    *videoReceiver
	now         time.Time
	frames      []syntheticFrame
	loss        map[uint16]bool
	delay       map[uint16]time.Duration
	duplicate   map[uint16]int
	dropWindows []simWindow

	samples      []time.Duration
	nacks        []simNACK
	keyframes    int
	flushes      int
	flushAt      []time.Duration
	fecRecovered int
	lastNACK     time.Duration

	repairDelay time.Duration
	dropRepairs int
	nextRepair  uint16
}

type simNACK struct {
	at    time.Duration
	start uint16
	count uint16
}

func newReceiverSim(flush time.Duration, loss map[uint16]bool) *receiverSim {
	sim := &receiverSim{
		loss:       loss,
		nextRepair: 0x4000,
		now:        time.Unix(0, 0),
	}
	sim.receiver = newVideoReceiver(videoReceiverConfig{
		mimeType:       "video/H264",
		FlushAfter:     flush,
		NACKRetryAfter: 30 * time.Millisecond,
		MaxNACKRetries: 2,
		Now:            func() time.Time { return sim.now },
		OnSample: func(sample media.Sample) {
			sim.samples = append(sim.samples, time.Duration(sim.now.UnixNano()))
		},
		OnNACK: func(start, count uint16) {
			sim.nacks = append(sim.nacks, simNACK{
				at:    time.Duration(sim.now.UnixNano()),
				start: start,
				count: count,
			})
		},
		OnKeyframeRequest: func() { sim.keyframes++ },
		OnFECRecovered:    func() { sim.fecRecovered++ },
		OnFlush: func(stalled time.Duration, buffered int) {
			sim.flushes++
			sim.flushAt = append(sim.flushAt, sim.now.Sub(time.Unix(0, 0)))
		},
	})
	return sim
}

func (s *receiverSim) run(frames []syntheticFrame, until time.Duration) {
	schedule := s.schedule(frames)
	packetIndex := 0
	for elapsed := time.Duration(0); elapsed <= until; elapsed += time.Millisecond {
		s.now = time.Unix(0, int64(elapsed))
		for packetIndex < len(schedule) && schedule[packetIndex].at <= elapsed {
			s.receiver.Push(schedule[packetIndex].packet)
			packetIndex++
		}
		s.receiver.Tick(s.now)
		// Deliver any NACK repair after a synthetic one-way delay.
		if s.repairDelay > 0 && len(s.nacks) > 0 {
			last := s.nacks[len(s.nacks)-1]
			if last.at != s.lastNACK && elapsed >= last.at+s.repairDelay {
				s.lastNACK = last.at
				if s.dropRepairs > 0 {
					s.dropRepairs--
				} else {
					for offset := uint16(0); offset < last.count; offset++ {
						sequence := last.start + offset
						if original := findSyntheticPacket(frames, sequence); original != nil {
							s.receiver.Push(syntheticNACKRepair(original, s.nextRepair))
							s.nextRepair++
						}
					}
				}
			}
		}
	}
}

func syntheticFECRepair(packets []*rtp.Packet, sequence uint16) *rtp.Packet {
	lengths := make([]uint16, len(packets))
	maxLength := 0
	for index, packet := range packets {
		raw, err := packet.Marshal()
		if err != nil {
			panic(err)
		}
		lengths[index] = uint16(len(raw))
		if len(raw) > maxLength {
			maxLength = len(raw)
		}
	}
	parity := make([]byte, maxLength)
	for _, packet := range packets {
		raw, _ := packet.Marshal()
		for index, value := range raw {
			parity[index] ^= value
		}
	}
	payload := make([]byte, 8+2*len(packets)+len(parity))
	copy(payload, []byte{0xA1, 0x46, 0x45, 0x43})
	payload[4] = 1
	payload[5] = byte(packets[0].SequenceNumber >> 8)
	payload[6] = byte(packets[0].SequenceNumber)
	payload[7] = byte(len(packets))
	offset := 8
	for _, length := range lengths {
		payload[offset] = byte(length >> 8)
		payload[offset+1] = byte(length)
		offset += 2
	}
	copy(payload[offset:], parity)
	header := packets[len(packets)-1].Header
	header.SequenceNumber = sequence
	return &rtp.Packet{Header: header, Payload: payload}
}

func (s *receiverSim) schedule(frames []syntheticFrame) []simPacket {
	var schedule []simPacket
	for _, frame := range frames {
		for _, packet := range frame.packets {
			if s.loss[packet.SequenceNumber] {
				continue
			}
			dropped := false
			for _, window := range s.dropWindows {
				if frame.at >= window.start && frame.at < window.end {
					dropped = true
					break
				}
			}
			if dropped {
				continue
			}
			at := frame.at + s.delay[packet.SequenceNumber]
			schedule = append(schedule, simPacket{at: at, packet: packet})
			for count := 0; count < s.duplicate[packet.SequenceNumber]; count++ {
				schedule = append(schedule, simPacket{at: at + 3*time.Millisecond, packet: packet})
			}
		}
	}
	sort.SliceStable(schedule, func(left, right int) bool {
		return schedule[left].at < schedule[right].at
	})
	return schedule
}

func (s *receiverSim) gapStats() (p95, maximum time.Duration, stalls int) {
	gaps := make([]time.Duration, 0, len(s.samples))
	for index := 1; index < len(s.samples); index++ {
		gap := s.samples[index] - s.samples[index-1]
		gaps = append(gaps, gap)
		if gap > maximum {
			maximum = gap
		}
		if gap >= 120*time.Millisecond {
			stalls++
		}
	}
	if len(gaps) == 0 {
		return 0, 0, 0
	}
	sort.Slice(gaps, func(left, right int) bool { return gaps[left] < gaps[right] })
	index := (len(gaps) * 95) / 100
	if index >= len(gaps) {
		index = len(gaps) - 1
	}
	return gaps[index], maximum, stalls
}

func (s *receiverSim) maxGap() time.Duration {
	_, maximum, _ := s.gapStats()
	return maximum
}

func findSyntheticPacket(frames []syntheticFrame, sequence uint16) *rtp.Packet {
	for _, frame := range frames {
		for _, packet := range frame.packets {
			if packet.SequenceNumber == sequence {
				return packet
			}
		}
	}
	return nil
}

func syntheticNACKRepair(original *rtp.Packet, sequence uint16) *rtp.Packet {
	payload := make([]byte, 6+len(original.Payload))
	copy(payload, []byte{0xA1, 0x4E, 0x41, 0x43})
	payload[4] = byte(original.SequenceNumber >> 8)
	payload[5] = byte(original.SequenceNumber)
	copy(payload[6:], original.Payload)
	header := original.Header
	header.SequenceNumber = sequence
	return &rtp.Packet{Header: header, Payload: payload}
}

func TestReceiverPFragmentLossFlushBound(t *testing.T) {
	frames := syntheticH264Frames(45)
	// Lose one P-frame packet and supply no repair. This is the worst case that
	// used to wait for the samplebuilder stall before the next complete frame.
	loss := map[uint16]bool{frames[3].packets[0].SequenceNumber: true}

	for _, flush := range []time.Duration{100 * time.Millisecond, 120 * time.Millisecond, 150 * time.Millisecond, 250 * time.Millisecond} {
		t.Run(flush.String(), func(t *testing.T) {
			sim := newReceiverSim(flush, loss)
			sim.run(frames, 1500*time.Millisecond)
			if len(sim.samples) == 0 {
				t.Fatal("no synthetic samples were delivered")
			}
			if flush == 250*time.Millisecond && sim.maxGap() < 200*time.Millisecond {
				t.Fatalf("250ms flush did not reproduce the long gap: %s", sim.maxGap())
			}
			if flush <= 150*time.Millisecond && sim.maxGap() > 180*time.Millisecond {
				t.Fatalf("flush=%s produced too large a synthetic gap: %s", flush, sim.maxGap())
			}
			t.Logf("flush=%s max_gap=%s samples=%d flushes=%v", flush, sim.maxGap(), len(sim.samples), sim.flushAt)
		})
	}
}

func TestReceiverKeyframeFragmentLossRequestsIDR(t *testing.T) {
	frames := syntheticH264Frames(45)
	loss := map[uint16]bool{frames[0].packets[1].SequenceNumber: true}
	sim := newReceiverSim(120*time.Millisecond, loss)
	sim.run(frames, 600*time.Millisecond)
	if sim.keyframes == 0 {
		t.Fatal("a keyframe fragment loss did not request an IDR")
	}
	t.Logf("keyframe requests=%d flushes=%v max_gap=%s", sim.keyframes, sim.flushAt, sim.maxGap())
}

func TestReceiverSourceGapDoesNotRequestKeyframe(t *testing.T) {
	frames := syntheticH264Frames(45)
	// Model the observed 80-125 ms native source gap by delaying the frames
	// after the sixth by 120 ms. This is an idle source, not a decoder loss;
	// asking for an IDR here creates the static-screen keyframe storm.
	for index := 6; index < len(frames); index++ {
		frames[index].at += 120 * time.Millisecond
	}
	sim := newReceiverSim(120*time.Millisecond, nil)
	sim.run(frames, 1200*time.Millisecond)
	if sim.keyframes != 0 {
		t.Fatalf("normal source gap requested %d unnecessary keyframes", sim.keyframes)
	}
	if sim.maxGap() >= 250*time.Millisecond {
		t.Fatalf("source gap exceeded the synthetic bound: %s", sim.maxGap())
	}
	t.Logf("keyframe requests=%d max_gap=%s flushes=%v", sim.keyframes, sim.maxGap(), sim.flushAt)
}

func TestReceiverNACKRepairAvoidsFlush(t *testing.T) {
	frames := syntheticH264Frames(45)
	// Lose one P-frame packet after the first keyframe.
	loss := map[uint16]bool{frames[3].packets[0].SequenceNumber: true}
	sim := newReceiverSim(120*time.Millisecond, loss)
	sim.repairDelay = 10 * time.Millisecond
	sim.run(frames, 1500*time.Millisecond)
	if len(sim.nacks) == 0 {
		t.Fatal("receiver did not request NACK repair")
	}
	t.Logf("nacks=%v samples=%v flushes=%d flushAt=%v", sim.nacks, sim.samples, sim.flushes, sim.flushAt)
	if sim.flushes != 0 {
		t.Fatalf("NACK repair should avoid a samplebuilder flush, got %d", sim.flushes)
	}
	if sim.maxGap() >= 180*time.Millisecond {
		t.Fatalf("NACK repair did not recover promptly: %s", sim.maxGap())
	}
	t.Logf("nacks=%d max_gap=%s samples=%d", len(sim.nacks), sim.maxGap(), len(sim.samples))
}

func TestReceiverNACKRetrySurvivesLostRepair(t *testing.T) {
	frames := syntheticH264Frames(45)
	loss := map[uint16]bool{frames[3].packets[0].SequenceNumber: true}
	sim := newReceiverSim(120*time.Millisecond, loss)
	sim.repairDelay = 10 * time.Millisecond
	sim.dropRepairs = 1
	sim.run(frames, 1500*time.Millisecond)
	if len(sim.nacks) < 2 {
		t.Fatalf("expected a NACK retry, got %d requests", len(sim.nacks))
	}
	if sim.maxGap() >= 200*time.Millisecond {
		t.Fatalf("NACK retry did not recover promptly: %s", sim.maxGap())
	}
	if sim.flushes != 0 {
		t.Fatalf("NACK retry should avoid a samplebuilder flush, got %d", sim.flushes)
	}
	t.Logf("nacks=%d max_gap=%s flushes=%d", len(sim.nacks), sim.maxGap(), sim.flushes)
}

func TestReceiverStartupRequestsKeyframeOnce(t *testing.T) {
	sim := newReceiverSim(100*time.Millisecond, nil)
	sim.run(nil, 3500*time.Millisecond)
	if sim.keyframes != 1 {
		t.Fatalf("startup keyframe requests = %d, want exactly 1", sim.keyframes)
	}
	t.Logf("startup keyframe requests=%d flushes=%d samples=%d", sim.keyframes, sim.flushes, len(sim.samples))
}

func TestReceiverDeterministicLossBursts(t *testing.T) {
	frames := syntheticH264Frames(300) // 10 seconds at 30 fps
	loss := make(map[uint16]bool)
	delay := make(map[uint16]time.Duration)
	duplicate := make(map[uint16]int)
	packetIndex := 0
	for _, frame := range frames {
		for _, packet := range frame.packets {
			if packetIndex%67 == 0 {
				loss[packet.SequenceNumber] = true
			}
			if packetIndex%19 == 0 {
				delay[packet.SequenceNumber] = 5 * time.Millisecond
			}
			if packetIndex%53 == 0 {
				duplicate[packet.SequenceNumber] = 1
			}
			packetIndex++
		}
	}
	sim := newReceiverSim(120*time.Millisecond, loss)
	sim.delay = delay
	sim.duplicate = duplicate
	sim.repairDelay = 10 * time.Millisecond
	sim.dropWindows = []simWindow{
		{start: 2 * time.Second, end: 2200 * time.Millisecond},
		{start: 5 * time.Second, end: 5300 * time.Millisecond},
	}
	sim.run(frames, 10*time.Second)
	if len(sim.samples) < 100 {
		t.Fatalf("burst harness delivered too few samples: %d", len(sim.samples))
	}
	if sim.maxGap() >= 500*time.Millisecond {
		t.Fatalf("synthetic burst produced a persistent gap: %s", sim.maxGap())
	}
	if len(sim.samples) == 0 || sim.samples[len(sim.samples)-1] < 9*time.Second {
		t.Fatal("synthetic stream did not recover after the bursts")
	}
	p95, maximum, stalls := sim.gapStats()
	t.Logf("source=synthetic samples=%d p95_gap=%s max_gap=%s stalls=%d flushes=%d nacks=%d keyframes=%d fec=%d", len(sim.samples), p95, maximum, stalls, sim.flushes, len(sim.nacks), sim.keyframes, sim.fecRecovered)
}

func TestReceiverFECRecoversLostFragment(t *testing.T) {
	frames := syntheticH264Frames(2)
	group := frames[0].packets
	lost := group[2]
	sim := newReceiverSim(120*time.Millisecond, nil)
	sim.now = time.Unix(0, 0)
	for _, packet := range group {
		if packet.SequenceNumber != lost.SequenceNumber {
			sim.receiver.Push(packet)
		}
	}
	sim.receiver.Push(syntheticFECRepair(group, 0x8001))
	if sim.fecRecovered == 0 {
		t.Fatal("FEC repair did not reconstruct the lost fragment")
	}
	if sim.maxGap() > 0 {
		t.Logf("samples after FEC: %d", len(sim.samples))
	}
	t.Logf("fec_recovered=%d samples=%d", sim.fecRecovered, len(sim.samples))
}

func TestReceiverSourceGapPlusLossReproducesOldFloor(t *testing.T) {
	frames := syntheticH264Frames(45)
	for index := 6; index < len(frames); index++ {
		frames[index].at += 120 * time.Millisecond
	}
	loss := map[uint16]bool{frames[7].packets[0].SequenceNumber: true}
	for _, flush := range []time.Duration{120 * time.Millisecond, 250 * time.Millisecond} {
		t.Run(flush.String(), func(t *testing.T) {
			sim := newReceiverSim(flush, loss)
			sim.run(frames, 1800*time.Millisecond)
			t.Logf("source=synthetic flush=%s max_gap=%s flushes=%v", flush, sim.maxGap(), sim.flushAt)
			if flush == 250*time.Millisecond && sim.maxGap() < 250*time.Millisecond {
				t.Fatalf("expected to reproduce the 250ms floor, got %s", sim.maxGap())
			}
			if flush == 120*time.Millisecond && sim.maxGap() >= 300*time.Millisecond {
				t.Fatalf("new flush policy still exceeded 300ms: %s", sim.maxGap())
			}
		})
	}
}
