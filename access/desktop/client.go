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
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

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
	// OnAudio receives decoded 48 kHz stereo signed-16 interleaved PCM in
	// 20 ms frames. The slice is only valid for the duration of the callback.
	OnAudio func(AudioSample)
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
	EngineVideoDrops   uint64  `json:"engineVideoDrops"`
	ClockOffsetUs      int64   `json:"clockOffsetUs"`
	ClockRTTUs         int64   `json:"clockRttUs"`
	ClockSynced        bool    `json:"clockSynced"`

	// Audio receiver diagnostics. These stay zero when the host does not offer
	// or send an audio track; AudioTrackReceived is the authoritative signal
	// that Opus was negotiated and OnTrack fired.
	AudioTrackReceived  bool   `json:"audioTrackReceived"`
	AudioPackets        uint64 `json:"audioPacketsReceived"`
	AudioPacketsLost    uint64 `json:"audioPacketsLost"`
	AudioPacketsLate    uint64 `json:"audioPacketsLate"`
	AudioPacketsDropped uint64 `json:"audioPacketsDropped"`
	AudioFramesDecoded  uint64 `json:"audioFramesDecoded"`
	AudioPLCFrames      uint64 `json:"audioPlcFrames"`
	AudioDecodeErrors   uint64 `json:"audioDecodeErrors"`
	AudioJitterDepth    int    `json:"audioJitterDepth"`
	AudioJitterMs       int    `json:"audioJitterMs"`
	AudioBytes          uint64 `json:"audioBytes"`
	AudioBitrateKbps    int    `json:"audioBitrateKbps"`
	AudioError          string `json:"audioError,omitempty"`
	EngineAudioDrops    uint64 `json:"engineAudioDrops"`
}

// Client is the receiving desktop peer. The endpoint offers the video track and
// input channel; this client answers, selects the H.264/H.265 depacketizer from
// the SDP, and hands Annex-B access units to the platform decoder.
type Client struct {
	peer *webrtc.PeerConnection

	onVideo           func(media.Sample)
	onAudio           func(AudioSample)
	onHostMessage     func([]byte)
	onConnectionState func(webrtc.PeerConnectionState)

	audioTrackReceived atomic.Bool
	audioReceiver      atomic.Pointer[audioReceiver]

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
		onAudio:           options.OnAudio,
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
		switch track.Kind() {
		case webrtc.RTPCodecTypeVideo:
			go client.readVideo(track)
		case webrtc.RTPCodecTypeAudio:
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
// The recovery state lives in videoReceiver so deterministic loss tests can
// exercise the same FEC, NACK, flush and keyframe path without a phone.
func (c *Client) readVideo(track *webrtc.TrackRemote) {
	policy := DefaultRecoveryPolicy()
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
				c.onVideo(sample)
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
	m.AudioTrackReceived = c.audioTrackReceived.Load()
	if receiver := c.audioReceiver.Load(); receiver != nil {
		receiver.applyMetrics(&m)
	}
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
