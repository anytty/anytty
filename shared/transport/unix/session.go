package unix

import (
	"context"
	"crypto/sha256"
	"errors"
	"path/filepath"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
)

const sessionProtocol = 1

// Session adapts one raw unix transport connection to transport.Session. The
// raw unix Dial/NewListener/Accept APIs and their behavior are unchanged; a
// single connection must not be read by both the raw transport and a Session.
type Session struct {
	mux     *streammux.Mux
	binding transport.ChannelBinding
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps one raw unix transport connection and derives a local-unix
// PeerBinding from the canonical socket path. space must be opposite the
// peer's space so both endpoints can open streams concurrently.
func NewSession(conn transport.Transport, socketPath string, space streammux.IDSpace) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/unix: nil raw transport")
	}
	binding, err := localUnixBinding(socketPath)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	mux, err := streammux.New(conn, streammux.Config{
		// Leave two bytes for streammux's header inside the raw frame limit.
		MaxFrameBytes: wire.MaxEncodedFrameSize - streammux.HeaderSize,
		IDSpace:       space,
	})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Session{mux: mux, binding: binding}, nil
}

func localUnixBinding(socketPath string) (transport.ChannelBinding, error) {
	if socketPath == "" {
		return transport.ChannelBinding{}, errors.New("transport/unix: empty socket path")
	}
	canonical := socketPath
	if absolute, err := filepath.Abs(canonical); err == nil {
		canonical = absolute
	}
	if actual, _ := resolveSocketPath(canonical); actual != "" {
		canonical = actual
	}
	canonical = filepath.Clean(canonical)
	if canonical == "" || canonical == "." {
		return transport.ChannelBinding{}, errors.New("transport/unix: invalid socket path")
	}
	hash := sha256.Sum256([]byte("anytty/transport/unix/local-unix\x00" + canonical))
	return transport.ChannelBinding{Kind: transport.ChannelBindingLocalUnix, Hash: hash}, nil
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
		MaxFrameBytes:      wire.MaxEncodedFrameSize - streammux.HeaderSize,
		MaxMediaFrameBytes: 0,
		MaxBitrateBPS:      0,
		TransportKind:      "unix",
	}
}

func (s *Session) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	return s.mux.OpenStream(ctx, spec)
}

func (s *Session) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	return s.mux.AcceptStream(ctx)
}

// OpenMedia reports a stable unsupported-media error. Unix sessions carry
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
	return s.binding, nil
}

func (s *Session) Stats() transport.Stats {
	return transport.Stats{
		Route:     "unix",
		Transport: "unix",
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
