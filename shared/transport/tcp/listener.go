package tcp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
)

const acceptPollInterval = 50 * time.Millisecond

// BindingResolver derives the neutral channel binding for one accepted plain
// TCP connection. Production plain-TCP listeners must authenticate the peer
// through an enclosing tunnel/protocol before accepting; tests may return a
// deterministic explicit binding.
type BindingResolver func(net.Conn) (transport.ChannelBinding, error)

// Listener adapts a net.Listener to transport.SessionListener.
type Listener struct {
	ln        net.Listener
	space     streammux.IDSpace
	resolve   BindingResolver
	tlsConfig *tls.Config

	closeOnce sync.Once
	closeErr  error
}

var _ transport.SessionListener = (*Listener)(nil)

// NewListener wraps a plain TCP listener. resolve is required: plain TCP alone
// has no channel binding, so the caller must provide the authenticated
// boundary (or an explicit test-only binding).
func NewListener(ln net.Listener, space streammux.IDSpace, resolve BindingResolver) (*Listener, error) {
	if ln == nil {
		return nil, errors.New("transport/tcp: nil listener")
	}
	if resolve == nil {
		return nil, errors.New("transport/tcp: plain TCP listener requires a binding resolver")
	}
	if space != streammux.IDSpaceLow && space != streammux.IDSpaceHigh {
		return nil, fmt.Errorf("transport/tcp: invalid id space %d", space)
	}
	return &Listener{ln: ln, space: space, resolve: resolve}, nil
}

// NewTLSListener wraps a plain TCP listener and performs tls.Server on each
// accepted connection. The TLS exporter binding is derived from the completed
// handshake; no plaintext fallback is offered.
func NewTLSListener(ln net.Listener, config *tls.Config, space streammux.IDSpace) (*Listener, error) {
	if ln == nil {
		return nil, errors.New("transport/tcp: nil listener")
	}
	if config == nil {
		return nil, errors.New("transport/tcp: TLS config is required")
	}
	if space != streammux.IDSpaceLow && space != streammux.IDSpaceHigh {
		return nil, fmt.Errorf("transport/tcp: invalid id space %d", space)
	}
	return &Listener{ln: ln, space: space, tlsConfig: config}, nil
}

// AcceptSession accepts one connection and wraps it as a Session.
func (l *Listener) AcceptSession(ctx context.Context) (transport.Session, error) {
	if l == nil || l.ln == nil {
		return nil, transport.ErrListenerClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := acceptWithContext(ctx, l.ln)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if l.tlsConfig != nil {
		tlsConn := tls.Server(conn, l.tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = tlsConn.Close()
			return nil, fmt.Errorf("transport/tcp: TLS handshake: %w", err)
		}
		return NewTLSServerSession(tlsConn, l.space)
	}
	binding, err := l.resolve(conn)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("transport/tcp: resolve peer binding: %w", err)
	}
	return NewSession(conn, binding, l.space)
}

// Addr returns the configured listener address.
func (l *Listener) Addr() string {
	if l == nil || l.ln == nil {
		return ""
	}
	return l.ln.Addr().String()
}

// Close closes the listener; repeated calls are harmless.
func (l *Listener) Close() error {
	if l == nil || l.ln == nil {
		return nil
	}
	l.closeOnce.Do(func() {
		l.closeErr = l.ln.Close()
	})
	return l.closeErr
}

// acceptWithContext mirrors the unix listener's deadline polling so a canceled
// wait never leaves a goroutine that can steal the next Accept.
func acceptWithContext(ctx context.Context, ln net.Listener) (net.Conn, error) {
	deadlineLn, _ := ln.(interface {
		SetDeadline(time.Time) error
	})
	if deadlineLn != nil {
		defer deadlineLn.SetDeadline(time.Time{})
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if deadlineLn != nil {
			_ = deadlineLn.SetDeadline(time.Now().Add(acceptPollInterval))
		}
		conn, err := ln.Accept()
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				return nil, transport.ErrListenerClosed
			}
			return nil, err
		}
		if conn == nil {
			return nil, transport.ErrListenerClosed
		}
		return conn, nil
	}
}
