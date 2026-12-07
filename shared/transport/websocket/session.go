package websocket

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
	"golang.org/x/net/websocket"
)

const (
	sessionProtocol = 1

	sessionMaxFrameBytes = rawMaxFrameBytes - streammux.HeaderSize

	transportKind    = "websocket"
	transportKindTLS = "websocket-tls"
)

// Session adapts one WebSocket message stream to transport.Session. One binary
// WebSocket message maps to one streammux frame.
type Session struct {
	mux     *streammux.Mux
	binding transport.ChannelBinding
	kind    string
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps an already-upgraded WebSocket connection. The binding must
// be the actual channel proof (TLS exporter for wss, or an explicit test-only
// binding for ws). The connection is owned by the Session.
func NewSession(conn *websocket.Conn, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	return newSession(conn, binding, transportKind, space)
}

func newSession(conn *websocket.Conn, binding transport.ChannelBinding, kind string, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/websocket: nil connection")
	}
	if err := binding.Validate(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/websocket: invalid peer binding: %w", err)
	}
	conn.MaxPayloadBytes = rawMaxFrameBytes
	conn.PayloadType = websocket.BinaryFrame
	raw, err := newTransport(conn)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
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

// ClientOptions configures Dial.
type ClientOptions struct {
	// Config carries the WebSocket location, origin, subprotocols and headers.
	// Location must use ws:// or wss://.
	Config *websocket.Config

	// TLSConfig is used for wss://. It must verify the server; an unverified
	// client handshake is rejected by the TLS exporter binding helper.
	TLSConfig *tls.Config

	// Binding is required for ws:// and must be an explicit out-of-band proof
	// (test-only / authenticated tunnel boundary). It is ignored for wss://,
	// where the TLS exporter binding is derived instead.
	Binding transport.ChannelBinding

	// IDSpace must be opposite the peer's space. A dialing client normally uses
	// IDSpaceLow.
	IDSpace streammux.IDSpace
}

// Dial establishes a WebSocket client Session. It does not create an
// unauthenticated listener; for wss:// the TLS exporter binding comes from the
// verified handshake, and for ws:// the caller must supply an explicit binding.
func Dial(ctx context.Context, options ClientOptions) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if options.Config == nil || options.Config.Location == nil {
		return nil, errors.New("transport/websocket: client config and location are required")
	}
	if options.IDSpace != streammux.IDSpaceLow && options.IDSpace != streammux.IDSpaceHigh {
		return nil, fmt.Errorf("transport/websocket: invalid id space %d", options.IDSpace)
	}
	location := options.Config.Location
	host := strings.TrimSpace(location.Hostname())
	if host == "" {
		return nil, errors.New("transport/websocket: location host is required")
	}
	port := location.Port()
	if port == "" {
		switch location.Scheme {
		case "ws":
			port = "80"
		case "wss":
			port = "443"
		default:
			return nil, fmt.Errorf("transport/websocket: unsupported scheme %q", location.Scheme)
		}
	}
	address := net.JoinHostPort(host, port)

	var (
		conn    net.Conn
		binding transport.ChannelBinding
		kind    = transportKind
	)
	switch location.Scheme {
	case "ws":
		if err := options.Binding.Validate(); err != nil {
			return nil, fmt.Errorf("transport/websocket: plain ws requires an explicit binding: %w", err)
		}
		binding = options.Binding
		raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, err
		}
		conn = raw
	case "wss":
		tlsConfig := options.TLSConfig
		if tlsConfig == nil {
			tlsConfig = &tls.Config{}
		} else {
			tlsConfig = tlsConfig.Clone()
		}
		if tlsConfig.ServerName == "" {
			tlsConfig.ServerName = host
		}
		raw, err := (&tls.Dialer{NetDialer: &net.Dialer{}, Config: tlsConfig}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, err
		}
		tlsConn, ok := raw.(*tls.Conn)
		if !ok {
			_ = raw.Close()
			return nil, errors.New("transport/websocket: TLS dialer returned a non-TLS connection")
		}
		derived, err := transport.VerifiedTLSExporterBinding(tlsConn.ConnectionState())
		if err != nil {
			_ = tlsConn.Close()
			return nil, fmt.Errorf("transport/websocket: derive TLS exporter binding: %w", err)
		}
		binding = derived
		conn = tlsConn
		kind = transportKindTLS
	default:
		return nil, fmt.Errorf("transport/websocket: unsupported scheme %q", location.Scheme)
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	ws, err := websocket.NewClient(options.Config, conn)
	stopCancel()
	_ = conn.SetDeadline(time.Time{})
	if err != nil {
		_ = conn.Close()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		_ = ws.Close()
		return nil, ctxErr
	}
	return newSession(ws, binding, kind, options.IDSpace)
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

// OpenMedia reports a stable unsupported-media error. WebSocket sessions carry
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
		return transport.ChannelBinding{}, errors.New("transport/websocket: nil session")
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
