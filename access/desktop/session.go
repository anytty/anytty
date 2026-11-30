// Package desktop owns the transport-neutral remote desktop session on the
// AnyTTY engine side. It deliberately does not capture or encode: a capture
// adapter (ScreenCaptureKit, Graphics Capture, PipeWire) feeds encoded video
// samples into the session, and input events from the client are delivered to
// the input adapter.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	transportwebrtc "github.com/anytty/anytty/access/transport/webrtc"
)

const (
	// InputDataChannel is the reliable ordered channel used for pointer,
	// keyboard and text events. Coordinates are normalized 0..1.
	InputDataChannel = "input"
	// VideoTrackLabel identifies the desktop video track.
	VideoTrackLabel = "desktop-video"
)

// SessionOptions configures one desktop peer.
type SessionOptions struct {
	// WebRTC is passed to the shared Pion transport factory. The zero value
	// uses the same trusted ICE defaults as the rest of the engine.
	WebRTC webrtc.Configuration
	// OnInput receives one raw input message from the client. The engine's
	// input adapter owns JSON parsing and platform injection.
	OnInput func([]byte)
	// OnConnectionState logs/observes peer state changes.
	OnConnectionState func(webrtc.PeerConnectionState)
}

// Session is one WebRTC desktop peer: a video track from the capture/encode
// adapter and an input data channel to the client.
type Session struct {
	peer  *webrtc.PeerConnection
	video *webrtc.TrackLocalStaticSample
	input *webrtc.DataChannel

	onInput           func([]byte)
	onConnectionState func(webrtc.PeerConnectionState)

	ready     chan struct{}
	readyOnce sync.Once
	done      chan struct{}

	mu     sync.Mutex
	closed bool
}

// NewSession creates the peer, video track and input data channel. The caller
// must call Close.
func NewSession(options SessionOptions) (*Session, error) {
	peer, err := transportwebrtc.NewPeerConnection(options.WebRTC)
	if err != nil {
		return nil, fmt.Errorf("desktop: create peer: %w", err)
	}

	video, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264},
		VideoTrackLabel,
		"anytty-desktop",
	)
	if err != nil {
		_ = peer.Close()
		return nil, fmt.Errorf("desktop: create video track: %w", err)
	}
	if _, err := peer.AddTrack(video); err != nil {
		_ = peer.Close()
		return nil, fmt.Errorf("desktop: add video track: %w", err)
	}

	input, err := peer.CreateDataChannel(InputDataChannel, nil)
	if err != nil {
		_ = peer.Close()
		return nil, fmt.Errorf("desktop: create input channel: %w", err)
	}

	session := &Session{
		peer:              peer,
		video:             video,
		input:             input,
		onInput:           options.OnInput,
		onConnectionState: options.OnConnectionState,
		ready:             make(chan struct{}),
		done:              make(chan struct{}),
	}
	input.OnMessage(func(message webrtc.DataChannelMessage) {
		if session.onInput != nil {
			session.onInput(message.Data)
		}
	})
	peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			session.readyOnce.Do(func() { close(session.ready) })
		}
		if session.onConnectionState != nil {
			session.onConnectionState(state)
		}
	})
	return session, nil
}

// Peer exposes the underlying peer connection for tests and transport wiring.
// Production code should use Offer/SetAnswer/WriteSample/Close.
func (s *Session) Peer() *webrtc.PeerConnection { return s.peer }

// WaitReady blocks until the client answer is applied and the peer is
// connected, so the encoded track has a bound sender. A capture adapter should
// wait for it before starting the encoder.
func (s *Session) WaitReady(ctx context.Context) error {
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
func (s *Session) VideoTrack() *webrtc.TrackLocalStaticSample { return s.video }

// InputChannel exposes the input data channel.
func (s *Session) InputChannel() *webrtc.DataChannel { return s.input }

// Offer creates the host offer after adding the encoded video track and the
// input data channel. The mobile client answers; this matches the media
// direction (the endpoint owns capture/encode).
func (s *Session) Offer() (webrtc.SessionDescription, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return webrtc.SessionDescription{}, errors.New("desktop: session is closed")
	}
	s.mu.Unlock()

	offer, err := s.peer.CreateOffer(nil)
	if err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: create offer: %w", err)
	}
	if err := s.peer.SetLocalDescription(offer); err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: set local description: %w", err)
	}
	// GatheringCompletePromise has no context; bound it so a broken ICE stack
	// cannot hold the caller forever.
	gatherCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	select {
	case <-webrtc.GatheringCompletePromise(s.peer):
	case <-gatherCtx.Done():
		return webrtc.SessionDescription{}, fmt.Errorf("desktop: gather ICE: %w", gatherCtx.Err())
	}
	local := s.peer.LocalDescription()
	if local == nil {
		return webrtc.SessionDescription{}, errors.New("desktop: missing local description")
	}
	return *local, nil
}

// SetAnswer applies the client's answer to the host offer.
func (s *Session) SetAnswer(answer webrtc.SessionDescription) error {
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

// WriteSample sends one encoded access unit (for example an H.264 Annex-B
// access unit from VideoToolbox or the capture adapter).
func (s *Session) WriteSample(sample media.Sample) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("desktop: session is closed")
	}
	return s.video.WriteSample(sample)
}

// SendInput forwards one input message to the client (used for acknowledgements
// or future host-driven events).
func (s *Session) SendInput(message []byte) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("desktop: session is closed")
	}
	return s.input.Send(message)
}

// Close tears down the peer and both media paths.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.done)
	s.mu.Unlock()
	return s.peer.Close()
}
