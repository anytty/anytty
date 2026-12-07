// Package webrtc is the only adapter allowed to own Pion, SDP, ICE and
// DataChannel media details for AnyTTY desktop sessions.
package webrtc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	pion "github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

const (
	// InputDataChannel is the reliable ordered channel used for pointer,
	// keyboard and text events. Coordinates are normalized 0..1.
	InputDataChannel = "input"
	// VideoTrackLabel identifies the desktop video track.
	VideoTrackLabel = "desktop-video"
)

// DesktopSessionOptions configures one desktop peer.
type DesktopSessionOptions struct {
	// WebRTC is passed to the shared Pion transport factory. The zero value
	// uses the same trusted ICE defaults as the rest of the engine.
	WebRTC pion.Configuration
	// OnInput receives one raw input message from the client. The engine's
	// input adapter owns JSON parsing and platform injection.
	OnInput func([]byte)
	// OnConnectionState logs/observes peer state changes.
	OnConnectionState func(pion.PeerConnectionState)
	// Codec is the normalized video codec for this peer. Empty keeps the
	// original H.264 behavior for callers that do not negotiate.
	Codec string
	// Logger receives sender congestion-control diagnostics. Nil is silent for
	// Pion internals and uses slog.Default for periodic GCC stats.
	Logger *slog.Logger
	// InitialSendBitrateBPS seeds sender-side GCC and the pacer. It should match
	// the capture encoder's requested bitrate; zero uses 8 Mbps.
	InitialSendBitrateBPS int
	// OnTargetBitrate receives sender-side GCC target changes in bits per
	// second. The host may use it to adapt the capture encoder.
	OnTargetBitrate func(bitrateBPS int)
	// OnCursorMode tells the capture adapter whether the client renders its
	// own pointer overlay. The host can then hide the captured hardware cursor
	// so there is no duplicate cursor in the video.
	OnCursorMode func(localCursor bool)
	// DisableAudio keeps the peer video-only. By default NewDesktopPeer offers
	// a negotiated 48 kHz stereo Opus track in addition to video and input.
	DisableAudio bool
}

// DesktopPeer is one WebRTC desktop peer: a video track from the
// capture/encode adapter and an input data channel to the client. It implements
// desktop.MediaSink, so capture code never sees Pion or SDP.
type DesktopPeer struct {
	peer  *pion.PeerConnection
	video *pion.TrackLocalStaticSample
	audio *pion.TrackLocalStaticSample
	input *pion.DataChannel
	codec string

	audioPipeline *desktopAudioPipeline

	onInput           func([]byte)
	userInput         func([]byte)
	onConnectionState func(pion.PeerConnectionState)
	onCursorMode      func(localCursor bool)
	onBackpressure    func(congested bool)

	targetBitrateMu       sync.Mutex
	senderOnTargetBitrate func(bitrateBPS int)
	onTargetBitrate       func(bitrateBPS int64)

	frameMu     sync.Mutex
	lastFrameAt time.Time

	ready     chan struct{}
	readyOnce sync.Once
	done      chan struct{}

	mu     sync.Mutex
	closed bool
}

var _ desktop.MediaSink = (*DesktopPeer)(nil)

// NewDesktopPeer creates the peer, video track and input data channel. The
// caller must call Close.
func NewDesktopPeer(options DesktopSessionOptions) (*DesktopPeer, error) {
	codec := desktop.VideoCodecH264
	if strings.TrimSpace(options.Codec) != "" {
		codec = desktop.NormalizeVideoCodec(options.Codec)
		if codec == "" {
			return nil, fmt.Errorf("desktop: unsupported video codec %q", options.Codec)
		}
	}

	session := &DesktopPeer{
		codec:                 codec,
		userInput:             options.OnInput,
		onConnectionState:     options.OnConnectionState,
		onCursorMode:          options.OnCursorMode,
		senderOnTargetBitrate: options.OnTargetBitrate,
		ready:                 make(chan struct{}),
		done:                  make(chan struct{}),
	}
	peer, err := NewDesktopPeerConnection(options.WebRTC, DesktopPeerOptions{
		Logger:            options.Logger,
		InitialBitrateBPS: options.InitialSendBitrateBPS,
		OnTargetBitrate:   session.handleTargetBitrate,
	})
	if err != nil {
		return nil, fmt.Errorf("desktop: create peer: %w", err)
	}
	session.peer = peer

	video, err := pion.NewTrackLocalStaticSample(
		pion.RTPCodecCapability{MimeType: desktopVideoCodecMime(codec)},
		VideoTrackLabel,
		"anytty-desktop",
	)
	if err != nil {
		_ = peer.Close()
		return nil, fmt.Errorf("desktop: create video track: %w", err)
	}
	session.video = video
	sender, err := peer.AddTrack(video)
	if err != nil {
		_ = peer.Close()
		return nil, fmt.Errorf("desktop: add video track: %w", err)
	}

	var audioTrack *pion.TrackLocalStaticSample
	var audioSender *pion.RTPSender
	var audioPipeline *desktopAudioPipeline
	if !options.DisableAudio {
		audioTrack, err = pion.NewTrackLocalStaticSample(
			desktopOpusAudioCapability(),
			AudioTrackLabel,
			"anytty-desktop",
		)
		if err != nil {
			_ = peer.Close()
			return nil, fmt.Errorf("desktop: create audio track: %w", err)
		}
		audioSender, err = peer.AddTrack(audioTrack)
		if err != nil {
			_ = peer.Close()
			return nil, fmt.Errorf("desktop: add audio track: %w", err)
		}
		audioPipeline, err = newDesktopAudioPipeline(audioTrack.WriteSample, options.Logger)
		if err != nil {
			_ = peer.Close()
			return nil, err
		}
	}

	input, err := peer.CreateDataChannel(InputDataChannel, nil)
	if err != nil {
		audioPipeline.Close()
		_ = peer.Close()
		return nil, fmt.Errorf("desktop: create input channel: %w", err)
	}
	session.audio = audioTrack
	session.audioPipeline = audioPipeline
	session.input = input
	session.onInput = session.handleInput
	input.OnMessage(func(message pion.DataChannelMessage) {
		session.onInput(message.Data)
	})
	peer.OnConnectionStateChange(func(state pion.PeerConnectionState) {
		if state == pion.PeerConnectionStateConnected {
			session.readyOnce.Do(func() { close(session.ready) })
		}
		if session.onConnectionState != nil {
			session.onConnectionState(state)
		}
	})
	// Pion only runs the sender-side RTCP interceptor chain while the
	// application reads RTCP from the RTPSender. Without this drain loop,
	// NACK/PLI packets sit unread and a single lost keyframe fragment stalls
	// the receiver until its assembler watchdog fires.
	go session.readRTCP(sender)
	if audioSender != nil {
		go session.readRTCP(audioSender)
	}
	return session, nil
}

// handleInput owns the small reliable-channel clock exchange before forwarding
// user input to the platform adapter. t1/t2 are host wall-clock microseconds;
// the client computes the NTP offset and RTT from t0/t3.
func (s *DesktopPeer) handleInput(message []byte) {
	var control struct {
		Type string `json:"type"`
		Mode string `json:"mode"`
		T0   int64  `json:"t0"`
	}
	if json.Unmarshal(message, &control) == nil && control.Type == "cursor" {
		if s.onCursorMode != nil {
			s.onCursorMode(strings.EqualFold(control.Mode, "local"))
		}
		return
	}
	if json.Unmarshal(message, &control) == nil && control.Type == "clockSync" {
		t1 := time.Now().UnixMicro()
		response, err := json.Marshal(map[string]any{
			"type": "clockSync",
			"t0":   control.T0,
			"t1":   t1,
			"t2":   time.Now().UnixMicro(),
		})
		if err == nil {
			_ = s.SendInput(response)
		}
		return
	}
	if s.userInput != nil {
		s.userInput(message)
	}
}

// readRTCP keeps the sender-side RTCP interceptor chain (NACK responder,
// receiver reports) active. The packets themselves are consumed by the
// interceptors; nothing above the desktop session needs them.
func (s *DesktopPeer) readRTCP(sender *pion.RTPSender) {
	for {
		if _, _, err := sender.ReadRTCP(); err != nil {
			return
		}
	}
}

// Peer exposes the underlying peer connection for tests and transport wiring.
// Production code should use OfferSDP/SetAnswerSDP/SendFrame/Close.
func (s *DesktopPeer) Peer() *pion.PeerConnection { return s.peer }

// WaitReady blocks until the client answer is applied and the peer is
// connected, so the encoded track has a bound sender. A capture adapter should
// wait for it before starting the encoder.
func (s *DesktopPeer) WaitReady(ctx context.Context) error {
	select {
	case <-s.ready:
		return nil
	case <-s.done:
		return errors.New("desktop: session is closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// VideoTrack exposes the encoded desktop track.
func (s *DesktopPeer) VideoTrack() *pion.TrackLocalStaticSample { return s.video }

// AudioTrack exposes the Opus system-audio track, or nil when audio is
// disabled for this session.
func (s *DesktopPeer) AudioTrack() *pion.TrackLocalStaticSample { return s.audio }

// Codec returns the negotiated, normalized video codec for this session.
func (s *DesktopPeer) Codec() string { return s.codec }

// AudioStats returns capture/encode/send diagnostics for the system-audio
// path. It is safe to call while the session is active and never blocks.
func (s *DesktopPeer) AudioStats() desktop.HostAudioStats {
	if s == nil {
		return desktop.HostAudioStats{}
	}
	return s.audioPipeline.Stats()
}

// InputChannel exposes the input data channel.
func (s *DesktopPeer) InputChannel() *pion.DataChannel { return s.input }

// Offer creates the host offer after adding the encoded video track and the
// input data channel. The mobile client answers; this matches the media
// direction (the endpoint owns capture/encode).
func (s *DesktopPeer) Offer() (pion.SessionDescription, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return pion.SessionDescription{}, errors.New("desktop: session is closed")
	}
	s.mu.Unlock()

	offer, err := s.peer.CreateOffer(nil)
	if err != nil {
		return pion.SessionDescription{}, fmt.Errorf("desktop: create offer: %w", err)
	}
	if err := s.peer.SetLocalDescription(offer); err != nil {
		return pion.SessionDescription{}, fmt.Errorf("desktop: set local description: %w", err)
	}
	// GatheringCompletePromise has no context; bound it so a broken ICE stack
	// cannot hold the caller forever.
	gatherCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	select {
	case <-pion.GatheringCompletePromise(s.peer):
	case <-gatherCtx.Done():
		return pion.SessionDescription{}, fmt.Errorf("desktop: gather ICE: %w", gatherCtx.Err())
	}
	local := s.peer.LocalDescription()
	if local == nil {
		return pion.SessionDescription{}, errors.New("desktop: missing local description")
	}
	return *local, nil
}

// OfferSDP is the string-only offer boundary used by callers that must not
// import Pion. The transport adapter owns the underlying SDP type.
func (s *DesktopPeer) OfferSDP() (string, error) {
	offer, err := s.Offer()
	if err != nil {
		return "", err
	}
	return offer.SDP, nil
}

// SetAnswer applies the client's answer to the host offer.
func (s *DesktopPeer) SetAnswer(answer pion.SessionDescription) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("desktop: session is closed")
	}
	s.mu.Unlock()
	if err := s.peer.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("desktop: set remote description: %w", err)
	}
	return nil
}

// SetAnswerSDP is the string-only answer boundary used by callers that must
// not import Pion.
func (s *DesktopPeer) SetAnswerSDP(answer string) error {
	return s.SetAnswer(pion.SessionDescription{Type: pion.SDPTypeAnswer, SDP: answer})
}

// WriteSample sends one encoded access unit (H.264 or H.265 Annex-B from
// VideoToolbox or another capture adapter).
func (s *DesktopPeer) WriteSample(sample media.Sample) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("desktop: session is closed")
	}
	err := s.video.WriteSample(sample)
	s.targetBitrateMu.Lock()
	backpressure := s.onBackpressure
	s.targetBitrateMu.Unlock()
	if backpressure != nil {
		backpressure(err != nil)
	}
	return err
}

// SendFrame implements desktop.MediaSink for complete neutral media frames.
func (s *DesktopPeer) SendFrame(ctx context.Context, frame sharedtransport.MediaFrame) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if frame.Track != sharedtransport.MediaTrackVideo {
		return nil
	}
	duration := time.Second / 30
	s.frameMu.Lock()
	if !frame.Timestamp.IsZero() {
		if !s.lastFrameAt.IsZero() {
			if elapsed := frame.Timestamp.Sub(s.lastFrameAt); elapsed >= time.Millisecond && elapsed <= 2*time.Second {
				duration = elapsed
			}
		}
		s.lastFrameAt = frame.Timestamp
	}
	s.frameMu.Unlock()
	return s.WriteSample(media.Sample{Data: frame.Data, Duration: duration})
}

// RequestKeyframe implements desktop.MediaSink. Keyframe requests from the
// client input channel are already forwarded through OnInput; the transport
// callbacks are a second neutral path for future Session wiring.
func (s *DesktopPeer) RequestKeyframe() {}

// SetBitrate implements desktop.MediaSink. Pion's GCC owns the live sender
// estimate; encoder adaptation is driven by OnTargetBitrate.
func (s *DesktopPeer) SetBitrate(int64) {}

// OnTargetBitrate implements desktop.MediaSink.
func (s *DesktopPeer) OnTargetBitrate(callback func(bps int64)) {
	s.targetBitrateMu.Lock()
	s.onTargetBitrate = callback
	s.targetBitrateMu.Unlock()
}

// OnBackpressure implements desktop.MediaSink.
func (s *DesktopPeer) OnBackpressure(callback func(congested bool)) {
	s.targetBitrateMu.Lock()
	s.onBackpressure = callback
	s.targetBitrateMu.Unlock()
}

func (s *DesktopPeer) handleTargetBitrate(bps int) {
	s.targetBitrateMu.Lock()
	senderCallback := s.senderOnTargetBitrate
	callback := s.onTargetBitrate
	s.targetBitrateMu.Unlock()
	if senderCallback != nil {
		senderCallback(bps)
	}
	if callback != nil {
		callback(int64(bps))
	}
}

// Done implements desktop.MediaSink.
func (s *DesktopPeer) Done() <-chan struct{} { return s.done }

// WriteAudioPCM queues one 20 ms 48 kHz stereo signed-16 interleaved frame for
// Opus encoding and transmission. It never blocks on the network path. A
// malformed frame is rejected; a disabled/unnegotiated audio track is a no-op
// so a video session can keep running without audio.
func (s *DesktopPeer) WriteAudioPCM(pcm []byte) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("desktop: session is closed")
	}
	if s.audioPipeline == nil {
		return errors.New("desktop: audio is not enabled for this session")
	}
	return s.audioPipeline.PushPCM(pcm)
}

// SendInput forwards one input message to the client (used for acknowledgements
// or future host-driven events).
func (s *DesktopPeer) SendInput(message []byte) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("desktop: session is closed")
	}
	return s.input.Send(message)
}

// Close tears down the peer and both media paths.
func (s *DesktopPeer) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.done)
	s.mu.Unlock()
	s.audioPipeline.Close()
	return s.peer.Close()
}
