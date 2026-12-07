package ssh

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
	gossh "golang.org/x/crypto/ssh"
)

// ChannelSource supplies dedicated SSH channels to a Listener. A server-side
// adapter normally accepts direct-tcpip/session channels from
// ssh.ServerConfig.ChannelHandlers (or ssh.NewServerConn's channel stream) and
// forwards the accepted ssh.Channel here; an enclosing authenticated SSH
// connection owns authentication and host-key verification.
type ChannelSource interface {
	AcceptChannel(context.Context) (gossh.Channel, error)
	Addr() string
	Close() error
}

// Listener adapts a dedicated SSH channel source to transport.SessionListener.
type Listener struct {
	source  ChannelSource
	space   streammux.IDSpace
	binding transport.ChannelBinding

	closeOnce sync.Once
	closeErr  error
}

var _ transport.SessionListener = (*Listener)(nil)

// NewListener creates a server-side Session listener for the SSH host key the
// client verified. hostKey must be the public key paired with the server's
// private host key.
func NewListener(source ChannelSource, hostKey gossh.PublicKey, space streammux.IDSpace) (*Listener, error) {
	if source == nil {
		return nil, errors.New("transport/ssh: nil channel source")
	}
	if space != streammux.IDSpaceLow && space != streammux.IDSpaceHigh {
		return nil, fmt.Errorf("transport/ssh: invalid id space %d", space)
	}
	binding, err := HostKeyBinding(hostKey)
	if err != nil {
		return nil, err
	}
	return &Listener{source: source, space: space, binding: binding}, nil
}

// AcceptSession accepts one dedicated channel and wraps it as a Session.
func (l *Listener) AcceptSession(ctx context.Context) (transport.Session, error) {
	if l == nil || l.source == nil {
		return nil, transport.ErrListenerClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	channel, err := l.source.AcceptChannel(ctx)
	if err != nil {
		return nil, err
	}
	if channel == nil {
		return nil, errors.New("transport/ssh: channel source returned a nil channel")
	}
	return NewSession(channel, l.binding, l.space)
}

// Addr returns the source address label.
func (l *Listener) Addr() string {
	if l == nil || l.source == nil {
		return ""
	}
	return l.source.Addr()
}

// Close closes the underlying channel source; repeated calls are harmless.
func (l *Listener) Close() error {
	if l == nil || l.source == nil {
		return nil
	}
	l.closeOnce.Do(func() {
		l.closeErr = l.source.Close()
	})
	return l.closeErr
}
