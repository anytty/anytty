package webrtc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
	"github.com/anytty/anytty/shared/transport/streammux"
)

// Session composes the transport-neutral datachannel Session over the
// WebRTC Answerer's existing DataChannels:
//
//   - the reliable ordered "protocol" DataChannel, wrapped by
//     datachannel.Transport and multiplexed with streammux;
//   - the optional unordered "media" DataChannel, wrapped as a MediaSession.
//
// It never creates a DataChannel and never changes Answerer behavior. The peer
// owner keeps the Pion lifecycle; Phase 1B only adds this adapter entry point.
type Session struct {
	core *datachannel.Session
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps an already-connected reliable datachannel transport plus its
// optional unordered media channel. binding is the adapter's proof of the
// actual DTLS channel (use ChannelBindingFromDTLSFingerprint); it is never
// derived from SDP. space must be opposite the peer's space (dialer/offerer
// low, answerer/server high).
//
// The Session takes ownership of reliable and media. Callers must not keep
// reading the raw protocol transport or the raw media channel afterwards.
func NewSession(reliable *datachannel.Transport, media transport.MediaChannel, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	core, err := datachannel.NewSession(reliable, media, binding, space)
	if err != nil {
		return nil, err
	}
	return &Session{core: core}, nil
}

// NewSessionFromTransport snapshots the media channel currently attached to
// reliable and wraps both. It must be called after the reliable protocol
// channel is open and, when media is expected, after the Answerer has attached
// the media channel via datachannel.Transport.SetMediaChannel. A media channel
// attached after this call is not observed by the Session; construct the
// Session after media readiness in that case.
func NewSessionFromTransport(reliable *datachannel.Transport, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	if reliable == nil {
		return nil, errors.New("webrtc: nil reliable datachannel transport")
	}
	return NewSession(reliable, reliable.MediaChannel(), binding, space)
}

// ChannelBindingFromDTLSFingerprint converts a DTLS certificate SHA-256
// fingerprint into the neutral transport.ChannelBinding. It accepts the
// normalized "sha-256:aa:bb:..." form produced by
// LocalCertificateFingerprint/RemoteCertificateFingerprint, as well as raw
// colon-separated or plain hex. It never reads SDP/ICE and rejects non-SHA-256
// algorithms or malformed hashes.
func ChannelBindingFromDTLSFingerprint(fingerprint string) (transport.ChannelBinding, error) {
	value := strings.TrimSpace(fingerprint)
	if value == "" {
		return transport.ChannelBinding{}, errors.New("webrtc: empty DTLS fingerprint")
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "sha-1:") || strings.HasPrefix(lower, "sha1:") {
		return transport.ChannelBinding{}, errors.New("webrtc: only SHA-256 DTLS fingerprints are supported")
	}
	for _, prefix := range []string{"sha-256:", "sha256:", "sha-256 ", "sha256 "} {
		if strings.HasPrefix(lower, prefix) {
			value = value[len(prefix):]
			break
		}
	}
	value = strings.ReplaceAll(value, ":", "")
	value = strings.ReplaceAll(value, " ", "")
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return transport.ChannelBinding{}, errors.New("webrtc: malformed SHA-256 DTLS fingerprint")
	}
	var hash [sha256.Size]byte
	copy(hash[:], decoded)
	return transport.ChannelBinding{
		Kind: transport.ChannelBindingDTLSCertSHA256,
		Hash: hash,
	}, nil
}

func (s *Session) Capabilities() transport.Capabilities {
	if s == nil || s.core == nil {
		return transport.Capabilities{}
	}
	return s.core.Capabilities()
}

func (s *Session) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	if s == nil || s.core == nil {
		return nil, transport.ErrSessionClosed
	}
	return s.core.OpenStream(ctx, spec)
}

func (s *Session) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	if s == nil || s.core == nil {
		return nil, transport.ErrSessionClosed
	}
	return s.core.AcceptStream(ctx)
}

func (s *Session) OpenMedia(ctx context.Context, spec transport.MediaSpec) (transport.MediaSession, error) {
	if s == nil || s.core == nil {
		return nil, transport.ErrSessionClosed
	}
	return s.core.OpenMedia(ctx, spec)
}

func (s *Session) AcceptMedia(ctx context.Context) (transport.MediaSession, error) {
	if s == nil || s.core == nil {
		return nil, transport.ErrSessionClosed
	}
	return s.core.AcceptMedia(ctx)
}

func (s *Session) PeerBinding() (transport.ChannelBinding, error) {
	if s == nil || s.core == nil {
		return transport.ChannelBinding{}, errors.New("webrtc: nil session")
	}
	return s.core.PeerBinding()
}

func (s *Session) Stats() transport.Stats {
	if s == nil || s.core == nil {
		return transport.Stats{}
	}
	return s.core.Stats()
}

func (s *Session) CloseWithReason(reason transport.CloseReason) error {
	if s == nil || s.core == nil {
		return nil
	}
	return s.core.CloseWithReason(reason)
}

func (s *Session) Close() error {
	if s == nil || s.core == nil {
		return nil
	}
	return s.core.Close()
}

func (s *Session) CloseReason() transport.CloseReason {
	if s == nil || s.core == nil {
		return transport.CloseReasonUnspecified
	}
	return s.core.CloseReason()
}

func (s *Session) Done() <-chan struct{} {
	if s == nil || s.core == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return s.core.Done()
}
