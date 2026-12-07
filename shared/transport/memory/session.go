package memory

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
)

const (
	sessionMaxFrameBytes = 4 << 20
	sessionProtocol      = 1
)

// sessionBinding is a deterministic, test-only local binding. It proves the
// Session adapter has a stable non-zero ChannelBinding without pretending that
// an in-process pair has a cryptographic channel identity.
var sessionBinding = transport.ChannelBinding{
	Kind: transport.ChannelBindingLocalUnix,
	Hash: sha256.Sum256([]byte("anytty/transport/memory/session/test-only")),
}

// Session adapts one raw memory transport connection to transport.Session.
// The raw memory transport remains available and unchanged for legacy users;
// a single connection must not be read by both the raw transport and a Session.
type Session struct {
	mux *streammux.Mux
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps one raw memory transport connection. space must be opposite
// the peer's space so both endpoints can open streams concurrently. Use
// NewSessionPair when creating both endpoints together.
func NewSession(conn transport.Transport, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/memory: nil raw transport")
	}
	mux, err := streammux.New(conn, streammux.Config{
		MaxFrameBytes: sessionMaxFrameBytes,
		IDSpace:       space,
	})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Session{mux: mux}, nil
}

// NewSessionPair creates a connected client/server Session pair over
// memory.NewPair. The raw pair constructor is unchanged.
func NewSessionPair() (*Session, *Session, error) {
	clientRaw, serverRaw := NewPair()
	client, err := NewSession(clientRaw, streammux.IDSpaceLow)
	if err != nil {
		_ = serverRaw.Close()
		return nil, nil, err
	}
	server, err := NewSession(serverRaw, streammux.IDSpaceHigh)
	if err != nil {
		_ = client.Close()
		return nil, nil, err
	}
	return client, server, nil
}

func (s *Session) Capabilities() transport.Capabilities {
	return transport.Capabilities{
		ProtocolVersion:    sessionProtocol,
		ReliableStreams:    true,
		UnreliableMedia:    false,
		Datagrams:          false,
		HalfClose:          true,
		Relay:              false,
		WebTransport:       false,
		MaxFrameBytes:      sessionMaxFrameBytes,
		MaxMediaFrameBytes: 0,
		MaxBitrateBPS:      0,
		TransportKind:      "memory",
	}
}

func (s *Session) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	return s.mux.OpenStream(ctx, spec)
}

func (s *Session) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	return s.mux.AcceptStream(ctx)
}

// OpenMedia reports a stable unsupported-media error. Memory sessions carry
// reliable streams only; UnreliableMedia is false.
func (s *Session) OpenMedia(ctx context.Context, _ transport.MediaSpec) (transport.MediaSession, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return nil, transport.ErrMediaUnsupported
}

// AcceptMedia reports a stable unsupported-media error.
func (s *Session) AcceptMedia(ctx context.Context) (transport.MediaSession, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return nil, transport.ErrMediaUnsupported
}

func (s *Session) PeerBinding() (transport.ChannelBinding, error) {
	return sessionBinding, nil
}

func (s *Session) Stats() transport.Stats {
	return transport.Stats{
		Route:     "memory",
		Transport: "memory",
	}
}

func (s *Session) CloseWithReason(reason transport.CloseReason) error {
	if s == nil || s.mux == nil {
		return nil
	}
	return s.mux.CloseWithReason(reason)
}

func (s *Session) Close() error {
	if s == nil || s.mux == nil {
		return nil
	}
	return s.mux.Close()
}

func (s *Session) CloseReason() transport.CloseReason {
	if s == nil || s.mux == nil {
		return transport.CloseReasonUnspecified
	}
	return s.mux.CloseReason()
}

func (s *Session) Done() <-chan struct{} {
	if s == nil || s.mux == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return s.mux.Done()
}
