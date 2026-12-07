package ssh

import (
	"context"
	"errors"
	"fmt"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/internal/framed"
	"github.com/anytty/anytty/shared/transport/streammux"
	gossh "golang.org/x/crypto/ssh"
)

const (
	sessionProtocol = 1

	rawMaxFrameBytes     = wire.MaxEncodedFrameSize
	sessionMaxFrameBytes = rawMaxFrameBytes - streammux.HeaderSize

	transportKind = "ssh"
)

// Session adapts one established SSH channel to transport.Session.
type Session struct {
	mux     *streammux.Mux
	binding transport.ChannelBinding
}

var _ transport.Session = (*Session)(nil)

// NewSession wraps an existing ssh.Channel with an explicit binding. The caller
// must have verified the host key and derived the binding at the SSH boundary;
// an empty or invalid binding is rejected and the channel is closed.
func NewSession(channel gossh.Channel, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	if channel == nil {
		return nil, errors.New("transport/ssh: nil channel")
	}
	if err := binding.Validate(); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("transport/ssh: invalid peer binding: %w", err)
	}
	raw, err := framed.New(channel, rawMaxFrameBytes)
	if err != nil {
		_ = channel.Close()
		return nil, err
	}
	return newSession(raw, binding, space)
}

// NewClientSession verifies the negotiated host key against the configured
// pins and derives the SSH host-key binding. The negotiated key must come from
// the actual handshake (for example captured by ssh.ClientConfig.HostKeyCallback).
func NewClientSession(channel gossh.Channel, hostKey gossh.PublicKey, pinnedFingerprints []string, space streammux.IDSpace) (*Session, error) {
	if err := VerifyHostKeyFingerprints(hostKey, pinnedFingerprints); err != nil {
		if channel != nil {
			_ = channel.Close()
		}
		return nil, err
	}
	binding, err := HostKeyBinding(hostKey)
	if err != nil {
		if channel != nil {
			_ = channel.Close()
		}
		return nil, err
	}
	return NewSession(channel, binding, space)
}

// NewServerSession derives the binding from the SSH server's own host key. The
// host key is the identity the client verified during the SSH handshake.
func NewServerSession(channel gossh.Channel, hostKey gossh.PublicKey, space streammux.IDSpace) (*Session, error) {
	binding, err := HostKeyBinding(hostKey)
	if err != nil {
		if channel != nil {
			_ = channel.Close()
		}
		return nil, err
	}
	return NewSession(channel, binding, space)
}

// NewTransport exposes the raw length-prefixed transport over an SSH channel.
// It maps CloseWrite to ssh.Channel.CloseWrite.
func NewTransport(channel gossh.Channel) (transport.Transport, error) {
	if channel == nil {
		return nil, errors.New("transport/ssh: nil channel")
	}
	return framed.New(channel, rawMaxFrameBytes)
}

func newSession(raw *framed.Transport, binding transport.ChannelBinding, space streammux.IDSpace) (*Session, error) {
	mux, err := streammux.New(raw, streammux.Config{
		MaxFrameBytes: sessionMaxFrameBytes,
		IDSpace:       space,
	})
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	return &Session{mux: mux, binding: binding}, nil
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
		TransportKind:      transportKind,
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

// OpenMedia reports a stable unsupported-media error. Raw SSH channels never
// carry desktop media.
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
		return transport.ChannelBinding{}, errors.New("transport/ssh: nil session")
	}
	return s.binding, nil
}

func (s *Session) Stats() transport.Stats {
	return transport.Stats{Route: transportKind, Transport: transportKind}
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
