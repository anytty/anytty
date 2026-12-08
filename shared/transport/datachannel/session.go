package datachannel

import (
	"context"
	"errors"
	"fmt"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
)

const (
	sessionProtocolVersion = 1
	sessionTransportKind   = "webrtc-datachannel"

	// sessionMaxFrameBytes leaves room for streammux's fixed header inside the
	// raw datachannel transport's wire frame limit. MessageStream payloads are
	// opaque Data payloads; the mux header is the only byte this adapter adds.
	sessionMaxFrameBytes = maxLogicalFrameSize - streammux.HeaderSize
)

// Session adapts one already-negotiated reliable datachannel.Transport plus its
// optional unordered media channel to transport.Session.
//
// The raw datachannel.Transport remains unchanged and keeps supporting the
// legacy raw Send/Recv path. A single connection must use either the raw
// transport or this Session, never both: Session starts the streammux reader,
// which becomes the only reader of the raw transport. The optional media
// channel is likewise owned exclusively by this Session's MediaSession.
type Session struct {
	raw     *Transport
	mux     *streammux.Mux
	binding transport.ChannelBinding
	media   *MediaSession
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps an existing reliable datachannel transport. media may be
// nil; the resulting Session then advertises UnreliableMedia=false and
// OpenMedia/AcceptMedia return transport.ErrMediaUnsupported. binding must
// already describe the actual peer channel (for WebRTC: the DTLS certificate
// SHA-256); the adapter does not derive security identity from SDP.
//
// space must be opposite the peer's space (dialer/offerer low, answerer high)
// so both endpoints may open streams concurrently. The session takes ownership
// of raw and media; callers must not read the raw transport afterwards.
func NewSession(raw *Transport, media transport.MediaChannel, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	if raw == nil {
		return nil, errors.New("transport/datachannel: nil reliable transport")
	}
	if err := binding.Validate(); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("transport/datachannel: invalid peer binding: %w", err)
	}
	mux, err := streammux.New(raw, streammux.Config{
		MaxFrameBytes: sessionMaxFrameBytes,
		IDSpace:       space,
	})
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	session := &Session{
		raw:     raw,
		mux:     mux,
		binding: binding,
	}
	if media != nil {
		session.media = newMediaSession(media, mediaMaxMessageBytes)
	}
	go session.closeMediaOnDone()
	return session, nil
}

// Capabilities reports the reliable stream and optional media capabilities of
// the existing DataChannels. It never creates a new DataChannel.
func (s *Session) Capabilities() transport.Capabilities {
	caps := transport.Capabilities{
		ProtocolVersion:    sessionProtocolVersion,
		ReliableStreams:    true,
		UnreliableMedia:    false,
		Datagrams:          false,
		HalfClose:          true,
		Relay:              false,
		WebTransport:       false,
		MaxFrameBytes:      sessionMaxFrameBytes,
		MaxMediaFrameBytes: 0,
		MaxBitrateBPS:      0,
		TransportKind:      sessionTransportKind,
	}
	if s != nil && s.media != nil {
		caps.UnreliableMedia = true
		caps.MaxMediaFrameBytes = s.media.maxFrameBytes
	}
	return caps
}

func (s *Session) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	if s == nil || s.mux == nil {
		return nil, transport.ErrSessionClosed
	}
	return s.mux.OpenStream(ctx, spec)
}

func (s *Session) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	if s == nil || s.mux == nil {
		return nil, transport.ErrSessionClosed
	}
	return s.mux.AcceptStream(ctx)
}

// OpenMedia returns a per-desktop-session media lease bound to this DataChannel
// peer. Closing a lease detaches that desktop session without closing the
// underlying unordered DataChannel, so desktop can be re-opened on the same
// Session.
func (s *Session) OpenMedia(ctx context.Context, spec transport.MediaSpec) (transport.MediaSession, error) {
	media, err := s.mediaEndpoint(ctx)
	if err != nil {
		return nil, err
	}
	if spec.MaxFrameBytes > 0 && spec.MaxFrameBytes > media.maxFrameBytes {
		return nil, transport.ErrFrameTooLarge
	}
	return media.openLease(), nil
}

// AcceptMedia returns a per-desktop-session media lease backed by the same
// unordered DataChannel as OpenMedia.
func (s *Session) AcceptMedia(ctx context.Context) (transport.MediaSession, error) {
	media, err := s.mediaEndpoint(ctx)
	if err != nil {
		return nil, err
	}
	return media.openLease(), nil
}

func (s *Session) mediaEndpoint(ctx context.Context) (*MediaSession, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if s == nil || s.mux == nil || s.media == nil {
		return nil, transport.ErrMediaUnsupported
	}
	select {
	case <-s.mux.Done():
		return nil, transport.ErrSessionClosed
	default:
	}
	return s.media, nil
}

// PeerBinding returns the binding injected by the WebRTC adapter. It is the
// adapter's proof of the actual secure channel; no SDP/ICE value builds it.
func (s *Session) PeerBinding() (transport.ChannelBinding, error) {
	if s == nil {
		return transport.ChannelBinding{}, errors.New("transport/datachannel: nil session")
	}
	return s.binding, nil
}

func (s *Session) Stats() transport.Stats {
	if s == nil || s.raw == nil {
		return transport.Stats{}
	}
	stats := transport.Stats{
		Route:      sessionTransportKind,
		Transport:  sessionTransportKind,
		QueueBytes: s.raw.OutboundBufferedAmount(),
	}
	if s.media != nil {
		stats.QueueBytes += s.media.Stats().QueueBytes
	}
	return stats
}

// CloseWithReason sends the streammux SessionClose frame and then closes the
// raw protocol DataChannel and the optional media DataChannel. The first
// terminal reason wins; repeated calls are harmless.
func (s *Session) CloseWithReason(reason transport.CloseReason) error {
	if s == nil || s.mux == nil {
		return nil
	}
	err := s.mux.CloseWithReason(reason)
	if s.media != nil {
		_ = s.media.Close()
	}
	return err
}

// Close is equivalent to CloseWithReason(CloseReasonNormal).
func (s *Session) Close() error {
	return s.CloseWithReason(transport.CloseReasonNormal)
}

func (s *Session) CloseReason() transport.CloseReason {
	if s == nil || s.mux == nil {
		return transport.CloseReasonUnspecified
	}
	return s.mux.CloseReason()
}

func (s *Session) Done() <-chan struct{} {
	if s == nil || s.mux == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return s.mux.Done()
}

// Drain waits until the underlying reliable DataChannel has flushed its send
// buffer. It is used by pairing/account handshakes whose final response closes
// the Session immediately afterwards.
func (s *Session) Drain(ctx context.Context) error {
	if s == nil || s.raw == nil {
		return transport.ErrSessionClosed
	}
	return s.raw.Drain(ctx)
}

// closeMediaOnDone closes the optional media endpoint when the session ends for
// any reason, including a peer SessionClose or a raw channel failure. Local
// CloseWithReason also closes it synchronously; MediaSession.Close is
// idempotent.
func (s *Session) closeMediaOnDone() {
	<-s.mux.Done()
	if s.media != nil {
		_ = s.media.Close()
	}
}
