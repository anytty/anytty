// Package tcp exposes a first-class transport.Session over a TCP or TCP/TLS
// byte stream. It carries reliable, ordered MessageStreams only; it never
// carries desktop media.
package tcp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/internal/framed"
	"github.com/anytty/anytty/shared/transport/streammux"
)

const (
	sessionProtocol = 1

	// rawMaxFrameBytes is the full length-prefixed payload limit. The streammux
	// header consumes part of it, so Session.MaxFrameBytes leaves room for it.
	rawMaxFrameBytes     = wire.MaxEncodedFrameSize
	sessionMaxFrameBytes = rawMaxFrameBytes - streammux.HeaderSize

	transportKind    = "tcp"
	transportKindTLS = "tcp-tls"
)

// Session adapts one established TCP (or TCP/TLS) connection to
// transport.Session. A connection must be owned by either a raw Transport or a
// Session, never both.
type Session struct {
	mux     *streammux.Mux
	binding transport.ChannelBinding
	kind    string
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps an already-established plain TCP connection.
//
// Plain TCP has no cryptographic peer identity of its own. The caller must
// supply a binding derived from an authenticated boundary (or a deterministic
// test-only binding); an empty/invalid binding is rejected and conn is closed.
// Production TLS callers should use NewTLSClientSession/NewTLSServerSession.
func NewSession(conn net.Conn, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil connection")
	}
	if err := binding.Validate(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/tcp: invalid peer binding: %w", err)
	}
	raw, err := framed.New(conn, rawMaxFrameBytes)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return newSession(raw, binding, transportKind, space)
}

// NewTLSClientSession derives a verified TLS exporter binding from conn and
// wraps it. The TLS handshake must already be complete and the client config
// must have verified the server certificate chain.
func NewTLSClientSession(conn *tls.Conn, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil TLS connection")
	}
	binding, err := transport.VerifiedTLSExporterBinding(conn.ConnectionState())
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/tcp: derive TLS exporter binding: %w", err)
	}
	return NewSession(conn, binding, space)
}

// NewTLSServerSession derives a TLS exporter binding from an accepted TLS
// connection. Server sessions do not normally have a verified client
// certificate, so only the completed handshake is required.
func NewTLSServerSession(conn *tls.Conn, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil TLS connection")
	}
	binding, err := transport.TLSExporterBinding(conn.ConnectionState())
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/tcp: derive TLS exporter binding: %w", err)
	}
	return NewSession(conn, binding, space)
}

// DialContext opens a plain TCP connection and wraps it with an explicit
// out-of-band binding. It is intended for authenticated tunnels/tests; ordinary
// TLS deployments should use DialTLSContext.
func DialContext(ctx context.Context, network, address string, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := binding.Validate(); err != nil {
		return nil, fmt.Errorf("transport/tcp: invalid peer binding: %w", err)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return NewSession(conn, binding, space)
}

// DialTLSContext establishes a TLS connection, verifies the handshake and
// derives the TLS exporter binding.
func DialTLSContext(ctx context.Context, network, address string, config *tls.Config, space streammux.IDSpace) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if config == nil {
		return nil, errors.New("transport/tcp: TLS config is required")
	}
	dialer := &tls.Dialer{NetDialer: &net.Dialer{}, Config: config}
	raw, err := dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	conn, ok := raw.(*tls.Conn)
	if !ok {
		_ = raw.Close()
		return nil, errors.New("transport/tcp: TLS dialer returned a non-TLS connection")
	}
	return NewTLSClientSession(conn, space)
}

// NewTransport exposes the raw length-prefixed transport for adapters/tests
// that need the underlying byte stream rather than a Session. The returned
// transport takes ownership of conn and supports CloseWrite when conn does.
func NewTransport(conn net.Conn) (transport.Transport, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil connection")
	}
	return framed.New(conn, rawMaxFrameBytes)
}

func newSession(raw *framed.Transport, binding transport.ChannelBinding, kind string, space streammux.IDSpace) (*Session, error) {
	mux, err := streammux.New(raw, streammux.Config{
		MaxFrameBytes: sessionMaxFrameBytes,
		IDSpace:       space,
	})
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	return &Session{mux: mux, binding: binding, kind: kind}, nil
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
		TransportKind:      s.kind,
	}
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

// OpenMedia reports a stable unsupported-media error. TCP sessions carry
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
	if s == nil {
		return transport.ChannelBinding{}, errors.New("transport/tcp: nil session")
	}
	return s.binding, nil
}

func (s *Session) Stats() transport.Stats {
	if s == nil {
		return transport.Stats{}
	}
	return transport.Stats{Route: s.kind, Transport: s.kind}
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
		done := make(chan struct{})
		close(done)
		return done
	}
	return s.mux.Done()
}
