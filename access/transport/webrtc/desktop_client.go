package webrtc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	"github.com/pion/rtcp"
	pion "github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// DesktopConnectionState is the neutral peer lifecycle surfaced to client
// engines that must not import Pion.
type DesktopConnectionState int

const (
	DesktopConnectionNew DesktopConnectionState = iota
	DesktopConnectionConnecting
	DesktopConnectionConnected
	DesktopConnectionDisconnected
	DesktopConnectionFailed
	DesktopConnectionClosed
)

func (state DesktopConnectionState) String() string {
	switch state {
	case DesktopConnectionNew:
		return "new"
	case DesktopConnectionConnecting:
		return "connecting"
	case DesktopConnectionConnected:
		return "connected"
	case DesktopConnectionDisconnected:
		return "disconnected"
	case DesktopConnectionFailed:
		return "failed"
	case DesktopConnectionClosed:
		return "closed"
	default:
		return "unknown"
	}
}

func desktopConnectionState(state pion.PeerConnectionState) DesktopConnectionState {
	switch state {
	case pion.PeerConnectionStateNew:
		return DesktopConnectionNew
	case pion.PeerConnectionStateConnecting:
		return DesktopConnectionConnecting
	case pion.PeerConnectionStateConnected:
		return DesktopConnectionConnected
	case pion.PeerConnectionStateDisconnected:
		return DesktopConnectionDisconnected
	case pion.PeerConnectionStateFailed:
		return DesktopConnectionFailed
	case pion.PeerConnectionStateClosed:
		return DesktopConnectionClosed
	default:
		return DesktopConnectionNew
	}
}

// DesktopClientOptions configures the receiving side of a desktop session. The
// native mobile engine embeds this client and hands OnVideo access units to
// VideoToolbox/MediaCodec; Flutter never sees RTP.
type DesktopClientOptions struct {
	// WebRTC is passed to the shared Pion transport factory.
	WebRTC pion.Configuration
	// OnVideo receives complete H.264 or H.265 access units in Annex-B form.
	// The frame slice is only valid for the duration of the callback; a decoder
	// that queues it must copy the bytes.
	OnVideo func(sharedtransport.MediaFrame)
	// OnAudio receives decoded 48 kHz stereo signed-16 interleaved PCM in
	// 20 ms frames. The slice is only valid for the duration of the callback.
	OnAudio func(desktop.AudioSample)
	// OnHostMessage receives host-to-client messages on the input channel.
	OnHostMessage func([]byte)
	// OnConnectionState observes peer state changes without importing Pion.
	OnConnectionState func(DesktopConnectionState)
}

// DesktopClient is the receiving desktop peer. The endpoint offers the video
// track and input channel; this client answers, selects the H.264/H.265
// depacketizer from the SDP, and hands Annex-B access units to the platform
// decoder.
type DesktopClient struct {
	peer *pion.PeerConnection

	onVideo           func(sharedtransport.MediaFrame)
	onAudio           func(desktop.AudioSample)
	onHostMessage     func([]byte)
	onConnectionState func(DesktopConnectionState)
	frameID           atomic.Uint64

	audioTrackReceived atomic.Bool
	audioReceiver      atomic.Pointer[audioReceiver]

	input      *pion.DataChannel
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
	metrics            desktop.ClientMetrics
}

// NewDesktopClient creates the answering peer. OnDataChannel and OnTrack stay
// internal; callers receive decoded-ready video frames and input-channel
// messages instead.
func NewDesktopClient(options DesktopClientOptions) (*DesktopClient, error) {
	peer, err := NewPeerConnection(options.WebRTC)
	if err != nil {
		return nil, fmt.Errorf("desktop: create client peer: %w", err)
	}

	client := &DesktopClient{
		peer:              peer,
		onVideo:           options.OnVideo,
		onAudio:           options.OnAudio,
		onHostMessage:     options.OnHostMessage,
		onConnectionState: options.OnConnectionState,
		inputReady:        make(chan struct{}),
		ready:             make(chan struct{}),
		done:              make(chan struct{}),
	}
	go client.reportReceiveStats()

	peer.OnDataChannel(func(channel *pion.DataChannel) {
		if channel.Label() != InputDataChannel {
			return
		}
		client.mu.Lock()
		client.input = channel
		client.mu.Unlock()
		channel.OnMessage(func(message pion.DataChannelMessage) {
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
		if channel.ReadyState() == pion.DataChannelStateOpen {
			client.inputOnce.Do(func() { close(client.inputReady) })
		}
	})

	peer.OnTrack(func(track *pion.TrackRemote, _ *pion.RTPReceiver) {
		switch track.Kind() {
		case pion.RTPCodecTypeVideo:
			go client.readVideo(track)
		case pion.RTPCodecTypeAudio:
			client.audioTrackReceived.Store(true)
			log.Printf(
				"anytty desktop client audio track received codec=%s clock_rate=%d channels=%d",
				track.Codec().MimeType,
				track.Codec().ClockRate,
				track.Codec().Channels,
			)
			go client.readAudio(track)
		}
	})

	peer.OnConnectionStateChange(func(state pion.PeerConnectionState) {
		if state == pion.PeerConnectionStateConnected {
			client.readyOnce.Do(func() { close(client.ready) })
		}
		if client.onConnectionState != nil {
			client.onConnectionState(desktopConnectionState(state))
		}
	})

	return client, nil
}

// Answer consumes the endpoint offer and returns the completed answer.
func (c *DesktopClient) Answer(offer pion.SessionDescription) (pion.SessionDescription, error) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return pion.SessionDescription{}, errors.New("desktop: client is closed")
	}
	if err := c.peer.SetRemoteDescription(offer); err != nil {
		return pion.SessionDescription{}, fmt.Errorf("desktop: set remote offer: %w", err)
	}
	answer, err := c.peer.CreateAnswer(nil)
	if err != nil {
		return pion.SessionDescription{}, fmt.Errorf("desktop: create answer: %w", err)
	}
	if err := c.peer.SetLocalDescription(answer); err != nil {
		return pion.SessionDescription{}, fmt.Errorf("desktop: set local answer: %w", err)
	}
	gatherCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	select {
	case <-pion.GatheringCompletePromise(c.peer):
	case <-gatherCtx.Done():
		return pion.SessionDescription{}, fmt.Errorf("desktop: gather ICE: %w", gatherCtx.Err())
	}
	local := c.peer.LocalDescription()
	if local == nil {
		return pion.SessionDescription{}, errors.New("desktop: missing local description")
	}
	return *local, nil
}

// AnswerOffer is the string-only answer boundary used by callers that must not
// import Pion.
func (c *DesktopClient) AnswerOffer(offer string) (string, error) {
	answer, err := c.Answer(pion.SessionDescription{Type: pion.SDPTypeOffer, SDP: offer})
	if err != nil {
		return "", err
	}
	return answer.SDP, nil
}

// WaitReady blocks until ICE/DTLS are connected.
func (c *DesktopClient) WaitReady(ctx context.Context) error {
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
func (c *DesktopClient) WaitInputReady(ctx context.Context) error {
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
func (c *DesktopClient) SendInput(message []byte) error {
	c.mu.Lock()
	channel := c.input
	c.mu.Unlock()
	if channel == nil || channel.ReadyState() != pion.DataChannelStateOpen {
		return errors.New("desktop: input channel is not open")
	}
	return channel.Send(message)
}

// readVideo depacketizes H.264 or H.265 RTP into complete Annex-B access units.
// The recovery state lives in videoReceiver so deterministic loss tests can
// exercise the same FEC, NACK, flush and keyframe path without a phone.
func (c *DesktopClient) readVideo(track *pion.TrackRemote) {
	policy := desktop.DefaultRecoveryPolicy()
	codec := desktop.NormalizeVideoCodec(track.Codec().MimeType)
	var receiver *videoReceiver
	receiver = newVideoReceiver(videoReceiverConfig{
		mimeType:           track.Codec().MimeType,
		clockRate:          track.Codec().ClockRate,
		FlushAfter:         policy.SamplebuilderStall,
		KeyframeFlushAfter: policy.KeyframeStall,
		NACKRetryAfter:     policy.NACKRetry,
		MaxNACKRetries:     policy.MaxNACKRetries,
		KeyframeCooldown:   policy.KeyframeMinInterval,
		SourceGapAfter:     policy.SourceGap,
		TickInterval:       10 * time.Millisecond,
		OnSample: func(sample media.Sample) {
			c.mu.Lock()
			closed := c.closed
			c.mu.Unlock()
			if closed {
				return
			}
			c.samplesRead.Add(1)
			if c.onVideo != nil {
				c.onVideo(sharedtransport.MediaFrame{
					Track:      sharedtransport.MediaTrackVideo,
					FrameID:    c.frameID.Add(1),
					Codec:      codec,
					IsKeyframe: desktop.ContainsKeyframe(codec, sample.Data),
					Timestamp:  time.Now(),
					Data:       sample.Data,
				})
			}
		},
		OnNACK: func(start, count uint16) {
			c.nackRequests.Add(1)
			c.nackPackets.Add(uint64(count))
			sequences := make([]uint16, count)
			for index := range sequences {
				sequences[index] = start + uint16(index)
			}
			nack := &rtcp.TransportLayerNack{
				SenderSSRC: 1,
				MediaSSRC:  uint32(track.SSRC()),
				Nacks:      rtcp.NackPairsFromSequenceNumbers(sequences),
			}
			if err := c.peer.WriteRTCP([]rtcp.Packet{nack}); err != nil {
				log.Printf("anytty desktop client nack failed: %v", err)
			}
		},
		OnKeyframeRequest: func() {
			if err := c.SendInput([]byte(`{"type":"keyframe"}`)); err != nil {
				log.Printf("anytty desktop keyframe request failed: %v", err)
			}
		},
		OnGap: func(missing int) {
			c.rtpGapPackets.Add(uint64(missing))
			log.Printf("anytty desktop client rtp gap missing=%d", missing)
		},
		OnFECPacket: func() { c.fecPackets.Add(1) },
		OnFECRecovered: func() {
			c.fecRecovered.Add(1)
			c.recoveredPackets.Add(1)
		},
		OnNACKRecovered: func() {
			c.nackRecovered.Add(1)
			c.recoveredPackets.Add(1)
		},
		OnFlush: func(stalled time.Duration, buffered int) {
			log.Printf(
				"anytty desktop client samplebuilder stalled for %s with %d packets buffered; flushing",
				stalled.Round(time.Millisecond),
				buffered,
			)
		},
	})
	done := make(chan struct{})
	defer close(done)
	go receiver.RunTicker(done)
	for {
		packet, _, err := track.ReadRTP()
		if err != nil {
			log.Printf("anytty desktop client video reader stopped: %v", err)
			return
		}
		c.packetsRead.Add(1)
		receiver.Push(packet)
	}
}

// reportReceiveStats periodically logs the receiver-side RTP counters. The
// desktop client has no UI for WebRTC stats, and a silent NACK/packet-loss
// problem otherwise looks identical to a decoder stall.
func (c *DesktopClient) clockSyncLoop() {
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

func (c *DesktopClient) sendClockSync() {
	c.mu.Lock()
	channel := c.input
	c.mu.Unlock()
	if channel == nil || channel.ReadyState() != pion.DataChannelStateOpen {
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

func (c *DesktopClient) handleHostMessage(message []byte) bool {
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
func (c *DesktopClient) Metrics() desktop.ClientMetrics {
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
	m.AudioTrackReceived = c.audioTrackReceived.Load()
	if receiver := c.audioReceiver.Load(); receiver != nil {
		receiver.applyMetrics(&m)
	}
	return m
}

func (c *DesktopClient) refreshMetrics() {
	metrics := desktop.ClientMetrics{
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
		inbound, ok := entry.(pion.InboundRTPStreamStats)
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

func (c *DesktopClient) reportReceiveStats() {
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
				"anytty desktop client stats source=real received=%d lost=%d gap_packets=%d nack=%d nack_packets=%d repaired=%d fec_packets=%d fec_recovered=%d nack_recovered=%d jitter=%.1fms samples=%d clock_offset_us=%d clock_rtt_us=%d synced=%t",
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

// Close tears down the peer and the video/input paths.
func (c *DesktopClient) Close() error {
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
