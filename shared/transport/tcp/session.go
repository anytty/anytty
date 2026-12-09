// Package tcp exposes a first-class transport.Session over a TCP or TCP/TLS
// byte stream. It carries reliable, ordered MessageStreams only; it never
// carries desktop media.
package tcp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"math/big"
	"net"
	"time"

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
	mux        *streammux.Mux
	binding    transport.ChannelBinding
	kind       string
	localAddr  net.Addr
	remoteAddr net.Addr
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps an already-established plain TCP connection.
//
// Plain TCP has no cryptographic peer identity of its own. The caller must
// supply a binding derived from an authenticated boundary (or a deterministic
// test-only binding); an empty/invalid binding is rejected and conn is closed.
// Production TLS callers should use NewTLSClientSession/NewTLSServerSession.
func NewSession(conn net.Conn, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	return newConnSession(conn, binding, transportKind, space)
}

func newConnSession(conn net.Conn, binding transport.ChannelBinding, kind string, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil connection")
	}
	if err := binding.Validate(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/tcp: invalid peer binding: %w", err)
	}
	localAddr, remoteAddr := conn.LocalAddr(), conn.RemoteAddr()
	raw, err := framed.New(conn, rawMaxFrameBytes)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return newSession(raw, binding, kind, localAddr, remoteAddr, space)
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
	return newConnSession(conn, binding, transportKindTLS, space)
}

// NewEphemeralTLSClientSession derives a TLS 1.3 exporter binding from a
// completed TLS handshake against an ephemeral self-signed server certificate.
//
// SECURITY: Callers MUST immediately authenticate the peer's pinned Ed25519
// DeviceIdentity over Session.PeerBinding() before exchanging application data.
func NewEphemeralTLSClientSession(conn *tls.Conn, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil TLS connection")
	}
	binding, err := transport.TLSExporterBinding(conn.ConnectionState())
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/tcp: derive TLS exporter binding: %w", err)
	}
	return newConnSession(conn, binding, transportKindTLS, space)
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
	return newConnSession(conn, binding, transportKindTLS, space)
}

// AcceptTLSConn runs the TLS server handshake on an already-accepted net.Conn
// and wraps it in a transport.Session bound to the TLS exporter. On failure,
// conn is closed.
func AcceptTLSConn(ctx context.Context, conn net.Conn, config *tls.Config, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil connection")
	}
	if config == nil {
		_ = conn.Close()
		return nil, errors.New("transport/tcp: TLS config is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tlsConn := tls.Server(conn, config)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = tlsConn.Close()
		return nil, fmt.Errorf("transport/tcp: TLS handshake: %w", err)
	}
	return NewTLSServerSession(tlsConn, space)
}

// DialEphemeralTLSConn runs a TLS 1.3 client handshake over an already-dialed
// net.Conn (e.g. a direct TCP socket or an SSH direct-tcpip channel) against an
// ephemeral self-signed server certificate and returns a Session bound to the
// TLS 1.3 exporter channel binding. On failure, conn is closed.
//
// SECURITY: Callers MUST immediately authenticate the peer's pinned Ed25519
// DeviceIdentity over Session.PeerBinding() before exchanging application data.
func DialEphemeralTLSConn(ctx context.Context, conn net.Conn, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/tcp: nil connection")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tlsConn := tls.Client(conn, &tls.Config{
		InsecureSkipVerify: true, // Peer identity is verified via remoteauth over TLSExporterBinding.
		MinVersion:         tls.VersionTLS13,
	})
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = tlsConn.Close()
		return nil, fmt.Errorf("transport/tcp: ephemeral TLS handshake: %w", err)
	}
	return NewEphemeralTLSClientSession(tlsConn, space)
}

// DialEphemeralTLSContext dials TCP to address and upgrades it with
// DialEphemeralTLSConn.
func DialEphemeralTLSContext(ctx context.Context, network, address string, space streammux.IDSpace) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return DialEphemeralTLSConn(ctx, conn, space)
}

// GenerateSelfSignedCert creates an ephemeral P-256 TLS certificate suitable
// for Direct TCP/TLS listeners whose peer identity is verified via remoteauth
// over TLSExporterBinding.
func GenerateSelfSignedCert() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("transport/tcp: generate key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("transport/tcp: generate serial: %w", err)
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "anytty-tcp"},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(7 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{"localhost", "anytty.local"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("transport/tcp: create certificate: %w", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
	}, nil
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

func newSession(raw *framed.Transport, binding transport.ChannelBinding, kind string, localAddr, remoteAddr net.Addr, space streammux.IDSpace) (*Session, error) {
	mux, err := streammux.New(raw, streammux.Config{
		MaxFrameBytes: sessionMaxFrameBytes,
		IDSpace:       space,
	})
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	return &Session{mux: mux, binding: binding, kind: kind, localAddr: localAddr, remoteAddr: remoteAddr}, nil
}

// LocalAddr returns the underlying connection's local address when known.
func (s *Session) LocalAddr() net.Addr {
	if s == nil {
		return nil
	}
	return s.localAddr
}

// RemoteAddr returns the underlying connection's remote address when known.
func (s *Session) RemoteAddr() net.Addr {
	if s == nil {
		return nil
	}
	return s.remoteAddr
}

func (s *Session) Capabilities() transport.Capabilities {
	if s == nil {
		return transport.Capabilities{}
	}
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
