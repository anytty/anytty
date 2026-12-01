package desktop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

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

	peer.OnDataChannel(func(channel *webrtc.DataChannel) {
		if channel.Label() != InputDataChannel {
			return
		}
		client.mu.Lock()
		client.input = channel
		client.mu.Unlock()
		channel.OnMessage(func(message webrtc.DataChannelMessage) {
			if client.onHostMessage != nil {
				client.onHostMessage(message.Data)
			}
		})
		channel.OnOpen(func() {
			client.inputOnce.Do(func() { close(client.inputReady) })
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
	var (
		lastSequence   uint16
		haveSequence   bool
		lastKeyframeAt time.Time
	)
	for {
		packet, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		// NACK/RTX usually repairs a lost RTP packet, but a persistent gap means
		// a reference frame is damaged. Ask the endpoint for an IDR immediately
		// instead of leaving visible macroblocks until the periodic keyframe.
		// Throttle so a burst cannot turn into a keyframe storm.
		if haveSequence && packet.SequenceNumber != lastSequence+1 {
			if time.Since(lastKeyframeAt) >= 500*time.Millisecond {
				_ = c.SendInput([]byte(`{"type":"keyframe"}`))
				lastKeyframeAt = time.Now()
			}
		}
		lastSequence = packet.SequenceNumber
		haveSequence = true
		builder.Push(packet)
		for {
			sample := builder.Pop()
			if sample == nil {
				break
			}
			c.mu.Lock()
			closed := c.closed
			c.mu.Unlock()
			if closed {
				return
			}
			if c.onVideo != nil {
				c.onVideo(*sample)
			}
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
