package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/pion/webrtc/v4/pkg/media/samplebuilder"

	transportwebrtc "github.com/anytty/anytty/access/transport/webrtc"
)

// ClientOptions configures the receiving side of a desktop session. The native
// mobile engine embeds this client and hands OnVideo access units to
// VideoToolbox/MediaCodec; Flutter never sees RTP.
type ClientOptions struct {
	// WebRTC is passed to the shared Pion transport factory.
	WebRTC webrtc.Configuration
	// OnVideo receives complete H.264 or H.265 access units in Annex-B form.
	// The slice is only valid for the duration of the callback; a decoder that
	// queues it must copy the bytes.
	OnVideo func(media.Sample)
	// OnHostMessage receives host-to-client messages on the input channel.
	OnHostMessage func([]byte)
	// OnConnectionState observes peer state changes.
	OnConnectionState func(webrtc.PeerConnectionState)
}

// ClientMetrics is the transport-facing network/decoder snapshot. It is
// deliberately independent of Android so the desktop/iOS clients can expose the
// same fields through their own adapters.
type ClientMetrics struct {
	PacketsReceived    uint32  `json:"packetsReceived"`
	PacketsLost        int32   `json:"packetsLost"`
	NACKRequests       uint64  `json:"nackRequests"`
	NACKPackets        uint64  `json:"nackPackets"`
	PacketsRepaired    uint32  `json:"packetsRepaired"`
	FECRecovered       uint64  `json:"fecRecovered"`
	FECPackets         uint64  `json:"fecPackets"`
	NACKRecovered      uint64  `json:"nackRecovered"`
	RTPGapPackets      uint64  `json:"rtpGapPackets"`
	DuplicatePackets   uint64  `json:"duplicatePackets"`
	DuplicateRecovered uint64  `json:"duplicateRecovered"`
	RecoveredPackets   uint64  `json:"recoveredPackets"`
	JitterMillis       float64 `json:"jitterMillis"`
	FramesDecoded      uint32  `json:"framesDecoded"`
	FramesDropped      uint32  `json:"framesDropped"`
	Samples            uint64  `json:"samples"`
	ClockOffsetUs      int64   `json:"clockOffsetUs"`
	ClockRTTUs         int64   `json:"clockRttUs"`
	ClockSynced        bool    `json:"clockSynced"`
}

// Client is the receiving desktop peer. The endpoint offers the video track and
// input channel; this client answers, selects the H.264/H.265 depacketizer from
// the SDP, and hands Annex-B access units to the platform decoder.
type Client struct {
	peer *webrtc.PeerConnection

	onVideo           func(media.Sample)
	onHostMessage     func([]byte)
	onConnectionState func(webrtc.PeerConnectionState)

	input      *webrtc.DataChannel
	inputReady chan struct{}
	inputOnce  sync.Once

	ready     chan struct{}
	readyOnce sync.Once
	done      chan struct{}

	mu     sync.Mutex
	closed bool

	packetsRead atomic.Uint64
	samplesRead atomic.Uint64

	clockOnce          sync.Once
	clockPendingT0     atomic.Int64
	clockOffsetUs      atomic.Int64
	clockRTTUs         atomic.Int64
	clockBestOffset    atomic.Int64
	clockBestRTT       atomic.Int64
	clockSynced        atomic.Bool
	nackRequests       atomic.Uint64
	nackPackets        atomic.Uint64
	rtpGapPackets      atomic.Uint64
	duplicatePackets   atomic.Uint64
	duplicateRecovered atomic.Uint64
	fecPackets         atomic.Uint64
	fecRecovered       atomic.Uint64
	nackRecovered      atomic.Uint64
	recoveredPackets   atomic.Uint64
	metricsMu          sync.Mutex
	metrics            ClientMetrics
}

// NewClient creates the answering peer. OnDataChannel and OnTrack stay
// internal; callers receive decoded-ready video samples and input-channel
// messages instead.
func NewClient(options ClientOptions) (*Client, error) {
	peer, err := transportwebrtc.NewPeerConnection(options.WebRTC)
	if err != nil {
		return nil, fmt.Errorf("desktop: create client peer: %w", err)
	}

	client := &Client{
		peer:              peer,
		onVideo:           options.OnVideo,
		onHostMessage:     options.OnHostMessage,
		onConnectionState: options.OnConnectionState,
		inputReady:        make(chan struct{}),
		ready:             make(chan struct{}),
		done:              make(chan struct{}),
	}
	go client.reportReceiveStats()

	peer.OnDataChannel(func(channel *webrtc.DataChannel) {
		if channel.Label() != InputDataChannel {
			return
		}
		client.mu.Lock()
		client.input = channel
		client.mu.Unlock()
		channel.OnMessage(func(message webrtc.DataChannelMessage) {
			if client.handleHostMessage(message.Data) {
				return
			}
			if client.onHostMessage != nil {
				client.onHostMessage(message.Data)
			}
		})
		channel.OnOpen(func() {
			client.inputOnce.Do(func() { close(client.inputReady) })
			client.clockOnce.Do(func() { go client.clockSyncLoop() })
		})
		if channel.ReadyState() == webrtc.DataChannelStateOpen {
			client.inputOnce.Do(func() { close(client.inputReady) })
		}
	})

	peer.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
			return
		}
		go client.readVideo(track)
	})

	peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			client.readyOnce.Do(func() { close(client.ready) })
		}
		if client.onConnectionState != nil {
			client.onConnectionState(state)
		}
	})

	return client, nil
}

// Answer consumes the endpoint offer and returns the completed answer.
func (c *Client) Answer(offer webrtc.SessionDescription) (webrtc.SessionDescription, error) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return webrtc.SessionDescription{}, errors.New("desktop: client is closed")
	}
	if err := c.peer.SetRemoteDescription(offer); err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: set remote offer: %w", err)
	}
	answer, err := c.peer.CreateAnswer(nil)
	if err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: create answer: %w", err)
	}
	if err := c.peer.SetLocalDescription(answer); err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: set local answer: %w", err)
	}
	gatherCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	select {
	case <-webrtc.GatheringCompletePromise(c.peer):
	case <-gatherCtx.Done():
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: gather ICE: %w", gatherCtx.Err())
	}
	local := c.peer.LocalDescription()
	if local == nil {
		return webrtc.SessionDescription{}, errors.New("desktop: missing local description")
	}
	return *local, nil
}

// WaitReady blocks until ICE/DTLS are connected.
func (c *Client) WaitReady(ctx context.Context) error {
	select {
	case <-c.ready:
		return nil
	case <-c.done:
		return errors.New("desktop: client is closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// WaitInputReady blocks until the endpoint's input data channel is open.
func (c *Client) WaitInputReady(ctx context.Context) error {
	select {
	case <-c.inputReady:
		return nil
	case <-c.done:
		return errors.New("desktop: client is closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SendInput sends one input event to the endpoint. Callers should wait for
// WaitInputReady first; the shortcut returns an error instead of queueing.
func (c *Client) SendInput(message []byte) error {
	c.mu.Lock()
	channel := c.input
	c.mu.Unlock()
	if channel == nil || channel.ReadyState() != webrtc.DataChannelStateOpen {
		return errors.New("desktop: input channel is not open")
	}
	return channel.Send(message)
}

// readVideo depacketizes H.264 or H.265 RTP into complete Annex-B access units.
func (c *Client) readVideo(track *webrtc.TrackRemote) {
	var depacketizer rtp.Depacketizer
	switch NormalizeVideoCodec(track.Codec().MimeType) {
	case VideoCodecH265:
		depacketizer = &codecs.H265Depacketizer{}
	default:
		depacketizer = &codecs.H264Packet{}
	}
	// H.265 intra frames are much larger than H.264 IDRs.  At desktop
	// resolutions a detailed browser/video keyframe can exceed a few hundred
	// RTP packets; a 256-packet ring silently discarded every later keyframe,
	// leaving the decoder stuck on P-frame corruption.  Keep a generous
	// keyframe-assembly window (the stream is still bounded by the decoder
	// queue and latest-frame policies).
	maxPackets := 1024
	if NormalizeVideoCodec(track.Codec().MimeType) == VideoCodecH265 {
		maxPackets = 4096
	}
	builder := samplebuilder.New(
		uint16(maxPackets),
		depacketizer,
		track.Codec().ClockRate,
	)
	type fecGroup struct {
		base    uint16
		lengths []uint16
		parity  []byte
	}
	var (
		lastSequence   uint16
		haveSequence   bool
		missingSeqs    = make(map[uint16]struct{})
		recentRaw      = make(map[uint16][]byte)
		recentOrder    = make([]uint16, 0, 2048)
		fecGroups      = make(map[uint16]fecGroup)
		fecOrder       = make([]uint16, 0, 256)
		lastKeyframeAt time.Time
		lastSampleAt   = time.Now()
		packetsWaiting int
	)
	cacheRaw := func(sequence uint16, raw []byte) {
		if _, exists := recentRaw[sequence]; !exists {
			recentOrder = append(recentOrder, sequence)
		}
		recentRaw[sequence] = raw
		for len(recentOrder) > 2048 {
			oldest := recentOrder[0]
			recentOrder = recentOrder[1:]
			delete(recentRaw, oldest)
		}
	}
	pushFECRecovered := func(raw []byte) bool {
		var recovered rtp.Packet
		if err := recovered.Unmarshal(raw); err != nil {
			return false
		}
		sequence := recovered.SequenceNumber
		cacheRaw(sequence, append([]byte(nil), raw...))
		delete(missingSeqs, sequence)
		builder.Push(&recovered)
		packetsWaiting++
		c.fecRecovered.Add(1)
		c.recoveredPackets.Add(1)
		if c.popSamples(builder) {
			lastSampleAt = time.Now()
			packetsWaiting = 0
		}
		return true
	}
	tryFECRecover := func(sequence uint16) bool {
		for base, group := range fecGroups {
			if sequence < base || sequence >= base+uint16(len(group.lengths)) {
				continue
			}
			if raw, ok := transportwebrtc.RecoverFECPacket(
				group.base, group.lengths, group.parity, recentRaw,
			); ok {
				return pushFECRecovered(raw)
			}
		}
		return false
	}
	for {
		packet, _, err := track.ReadRTP()
		if err != nil {
			log.Printf("anytty desktop client video reader stopped: %v", err)
			return
		}
		c.packetsRead.Add(1)
		if base, lengths, parity, repair := transportwebrtc.ParseFECPayload(packet.Payload); repair {
			c.fecPackets.Add(1)
			fecGroups[base] = fecGroup{
				base:    base,
				lengths: append([]uint16(nil), lengths...),
				parity:  append([]byte(nil), parity...),
			}
			fecOrder = append(fecOrder, base)
			for len(fecOrder) > 256 {
				oldest := fecOrder[0]
				fecOrder = fecOrder[1:]
				delete(fecGroups, oldest)
			}
			if raw, ok := transportwebrtc.RecoverFECPacket(
				base, lengths, parity, recentRaw,
			); ok {
				pushFECRecovered(raw)
			}
			continue
		}
		if originalSequence, repairPayload, repair := transportwebrtc.ParseNACKRepairPayload(packet.Payload); repair {
			if _, alreadyPresent := recentRaw[originalSequence]; !alreadyPresent {
				repaired := &rtp.Packet{
					Header:  packet.Header,
					Payload: append([]byte(nil), repairPayload...),
				}
				repaired.Header.SequenceNumber = originalSequence
				if raw, err := repaired.Marshal(); err == nil {
					cacheRaw(originalSequence, raw)
					builder.Push(repaired)
					delete(missingSeqs, originalSequence)
					c.nackRecovered.Add(1)
					c.recoveredPackets.Add(1)
					packetsWaiting++
					if c.popSamples(builder) {
						lastSampleAt = time.Now()
						packetsWaiting = 0
					}
				}
			}
			continue
		}
		if raw, err := (&rtp.Packet{Header: packet.Header, Payload: packet.Payload}).Marshal(); err == nil {
			cacheRaw(packet.SequenceNumber, raw)
		}
		// A gap means a reference frame is damaged. Ask for the exact missing
		// RTP packets immediately instead of waiting for the periodic IDR. The
		// Pion samplebuilder cannot repair the hole by itself, and a lost
		// 270 KB screen IDR otherwise buffers every later frame behind it.
		delta := int16(packet.SequenceNumber - lastSequence)
		if haveSequence && delta > 0 {
			if missing := int(delta - 1); missing > 0 {
				c.rtpGapPackets.Add(uint64(missing))
				log.Printf(
					"anytty desktop client rtp gap missing=%d seq=%d->%d",
					missing,
					lastSequence,
					packet.SequenceNumber,
				)
				for offset := 1; offset <= missing && offset <= 1024; offset++ {
					missingSeqs[lastSequence+uint16(offset)] = struct{}{}
				}
				if len(missingSeqs) > 4096 {
					clear(missingSeqs)
				}
				// Fill holes from the FEC cache before pushing the newer packet
				// into samplebuilder.
				for offset := 1; offset <= missing && offset <= 256; offset++ {
					sequence := lastSequence + uint16(offset)
					tryFECRecover(sequence)
				}
				// Retransmitting a large burst competes with the video stream
				// and commonly makes the outage worse. Repair only short gaps;
				// a large gap gets one fresh IDR instead.
				if missing <= 64 {
					c.sendNACK(track.SSRC(), lastSequence+1, uint16(missing))
				} else if time.Since(lastKeyframeAt) >= 500*time.Millisecond {
					// A large burst loss is cheaper to repair with one IDR than
					// with hundreds of retransmissions.
					_ = c.SendInput([]byte(`{"type":"keyframe"}`))
					lastKeyframeAt = time.Now()
				}
			}
			if _, repaired := missingSeqs[packet.SequenceNumber]; repaired {
				delete(missingSeqs, packet.SequenceNumber)
				c.recoveredPackets.Add(1)
			}
			lastSequence = packet.SequenceNumber
		} else if haveSequence && delta == 0 {
			c.duplicatePackets.Add(1)
		} else if haveSequence && delta < 0 {
			if _, repaired := missingSeqs[packet.SequenceNumber]; repaired {
				delete(missingSeqs, packet.SequenceNumber)
				c.recoveredPackets.Add(1)
			} else {
				c.duplicatePackets.Add(1)
			}
		}
		if !haveSequence {
			lastSequence = packet.SequenceNumber
			haveSequence = true
		}
		builder.Push(packet)
		packetsWaiting++
		if c.popSamples(builder) {
			lastSampleAt = time.Now()
			packetsWaiting = 0
			continue
		}
		// A single missing RTP packet can wedge the samplebuilder: it waits for
		// that exact sequence number, so every subsequent frame stays buffered
		// behind the hole even while NACK retransmissions are in flight. Keep
		// the large maxLate window for keyframe assembly, but recover stalled
		// streams promptly. Flush drops the incomplete sample, then the IDR
		// requested below gives the decoder a fresh self-contained reference.
		if packetsWaiting > 0 && time.Since(lastSampleAt) >= 250*time.Millisecond {
			log.Printf(
				"anytty desktop client samplebuilder stalled for %s with %d packets buffered; flushing",
				time.Since(lastSampleAt).Round(time.Millisecond),
				packetsWaiting,
			)
			builder.Flush()
			_ = c.popSamples(builder)
			lastSampleAt = time.Now()
			packetsWaiting = 0
			if time.Since(lastKeyframeAt) >= 500*time.Millisecond {
				_ = c.SendInput([]byte(`{"type":"keyframe"}`))
				lastKeyframeAt = time.Now()
			}
		}
	}
}

// sendNACK asks the endpoint to retransmit a contiguous run of missing RTP
// sequence numbers. Pion's default NACK generator is registered, but on the
// mobile path it does not always repair large keyframe bursts; sending the
// NACK from the video reader keeps recovery tied to the sequence gap we
// actually observe.
func (c *Client) sendNACK(mediaSSRC webrtc.SSRC, start, count uint16) {
	if count == 0 || count > 64 {
		return
	}
	sequences := make([]uint16, count)
	for index := range sequences {
		sequences[index] = start + uint16(index)
	}
	c.nackRequests.Add(1)
	c.nackPackets.Add(uint64(count))
	nack := &rtcp.TransportLayerNack{
		SenderSSRC: 1,
		MediaSSRC:  uint32(mediaSSRC),
		Nacks:      rtcp.NackPairsFromSequenceNumbers(sequences),
	}
	if err := c.peer.WriteRTCP([]rtcp.Packet{nack}); err != nil {
		log.Printf("anytty desktop client nack failed: %v", err)
	}
}

// reportReceiveStats periodically logs the receiver-side RTP counters. The
// desktop client has no UI for WebRTC stats, and a silent NACK/packet-loss
// problem otherwise looks identical to a decoder stall.
func (c *Client) clockSyncLoop() {
	c.sendClockSync()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			c.sendClockSync()
		}
	}
}

func (c *Client) sendClockSync() {
	c.mu.Lock()
	channel := c.input
	c.mu.Unlock()
	if channel == nil || channel.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	t0 := time.Now().UnixMicro()
	c.clockPendingT0.Store(t0)
	payload, err := json.Marshal(map[string]any{
		"type": "clockSync",
		"t0":   t0,
	})
	if err == nil {
		_ = channel.Send(payload)
	}
}

func (c *Client) handleHostMessage(message []byte) bool {
	var response struct {
		Type string `json:"type"`
		T0   int64  `json:"t0"`
		T1   int64  `json:"t1"`
		T2   int64  `json:"t2"`
	}
	if json.Unmarshal(message, &response) != nil || response.Type != "clockSync" {
		return false
	}
	pending := c.clockPendingT0.Load()
	if pending == 0 || response.T0 != pending {
		return true
	}
	t3 := time.Now().UnixMicro()
	if response.T1 <= 0 || response.T2 < response.T1 {
		return true
	}
	offset := ((response.T1 - response.T0) + (response.T2 - t3)) / 2
	rtt := (t3 - response.T0) - (response.T2 - response.T1)
	if rtt < 0 {
		rtt = 0
	}
	c.clockOffsetUs.Store(offset)
	c.clockRTTUs.Store(rtt)
	bestRTT := c.clockBestRTT.Load()
	if bestRTT == 0 || rtt < bestRTT {
		c.clockBestRTT.Store(rtt)
		c.clockBestOffset.Store(offset)
	}
	c.clockSynced.Store(true)
	c.clockPendingT0.Store(0)
	return true
}

// Metrics returns the latest cached Pion/decoder/clock snapshot. It never
// blocks the video path.
func (c *Client) Metrics() ClientMetrics {
	c.metricsMu.Lock()
	defer c.metricsMu.Unlock()
	m := c.metrics
	m.ClockOffsetUs = c.clockBestOffset.Load()
	m.ClockRTTUs = c.clockBestRTT.Load()
	if m.ClockOffsetUs == 0 {
		m.ClockOffsetUs = c.clockOffsetUs.Load()
	}
	if m.ClockRTTUs == 0 {
		m.ClockRTTUs = c.clockRTTUs.Load()
	}
	m.ClockSynced = c.clockSynced.Load()
	m.NACKRequests = c.nackRequests.Load()
	m.NACKPackets = c.nackPackets.Load()
	m.RTPGapPackets = c.rtpGapPackets.Load()
	m.FECPackets = c.fecPackets.Load()
	m.FECRecovered = c.fecRecovered.Load()
	m.NACKRecovered = c.nackRecovered.Load()
	m.DuplicatePackets = c.duplicatePackets.Load()
	m.DuplicateRecovered = c.duplicateRecovered.Load()
	m.RecoveredPackets = c.recoveredPackets.Load()
	m.Samples = c.samplesRead.Load()
	return m
}

func (c *Client) refreshMetrics() {
	metrics := ClientMetrics{
		ClockOffsetUs:      c.clockBestOffset.Load(),
		ClockRTTUs:         c.clockBestRTT.Load(),
		ClockSynced:        c.clockSynced.Load(),
		NACKRequests:       c.nackRequests.Load(),
		NACKPackets:        c.nackPackets.Load(),
		RTPGapPackets:      c.rtpGapPackets.Load(),
		FECPackets:         c.fecPackets.Load(),
		FECRecovered:       c.fecRecovered.Load(),
		NACKRecovered:      c.nackRecovered.Load(),
		DuplicatePackets:   c.duplicatePackets.Load(),
		DuplicateRecovered: c.duplicateRecovered.Load(),
		RecoveredPackets:   c.recoveredPackets.Load(),
		Samples:            c.samplesRead.Load(),
	}
	for _, entry := range c.peer.GetStats() {
		inbound, ok := entry.(webrtc.InboundRTPStreamStats)
		if !ok || inbound.Kind != "video" {
			continue
		}
		metrics.PacketsReceived = inbound.PacketsReceived
		metrics.PacketsLost = inbound.PacketsLost
		metrics.NACKRequests = max(metrics.NACKRequests, uint64(inbound.NACKCount))
		metrics.PacketsRepaired = inbound.PacketsRepaired
		metrics.JitterMillis = inbound.Jitter * 1000
		metrics.FramesDecoded = inbound.FramesDecoded
		metrics.FramesDropped = inbound.FramesDropped
		break
	}
	c.metricsMu.Lock()
	c.metrics = metrics
	c.metricsMu.Unlock()
}

func (c *Client) reportReceiveStats() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	logTicks := 0
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			c.refreshMetrics()
			logTicks++
			if logTicks%5 != 0 {
				continue
			}
			metrics := c.Metrics()
			log.Printf(
				"anytty desktop client stats received=%d lost=%d gap_packets=%d nack=%d nack_packets=%d repaired=%d fec_packets=%d fec_recovered=%d nack_recovered=%d jitter=%.1fms samples=%d clock_offset_us=%d clock_rtt_us=%d synced=%t",
				metrics.PacketsReceived,
				metrics.PacketsLost,
				metrics.RTPGapPackets,
				metrics.NACKRequests,
				metrics.NACKPackets,
				metrics.PacketsRepaired,
				metrics.FECPackets,
				metrics.FECRecovered,
				metrics.NACKRecovered,
				metrics.JitterMillis,
				metrics.Samples,
				metrics.ClockOffsetUs,
				metrics.ClockRTTUs,
				metrics.ClockSynced,
			)
		}
	}
}

// popSamples drains every complete sample currently available. It reports
// whether at least one sample was delivered so the caller can reset its
// stall timer.
func (c *Client) popSamples(builder *samplebuilder.SampleBuilder) bool {
	delivered := false
	for {
		sample := builder.Pop()
		if sample == nil {
			return delivered
		}
		c.mu.Lock()
		closed := c.closed
		c.mu.Unlock()
		if closed {
			return delivered
		}
		c.samplesRead.Add(1)
		if c.onVideo != nil {
			c.onVideo(*sample)
		}
		delivered = true
	}
}

// Close tears down the peer and the video/input paths.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	close(c.done)
	c.mu.Unlock()
	return c.peer.Close()
}
