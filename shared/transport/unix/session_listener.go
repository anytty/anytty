package unix

import (
	"context"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
)

// SessionListener adapts the existing unix Listener to
// transport.SessionListener. The raw Listener and its Accept behavior are
// unchanged; a connection must not be read by both a raw transport and a
// Session.
type SessionListener struct {
	listener *Listener
	space    streammux.IDSpace
}

var _ transport.SessionListener = (*SessionListener)(nil)

// NewSessionListener creates the same owner-only unix socket and alias handling
// as NewListener, and accepts server-side Sessions with IDSpaceHigh.
func NewSessionListener(path string) (*SessionListener, error) {
	listener, err := NewListener(path)
	if err != nil {
		return nil, err
	}
	return &SessionListener{listener: listener, space: streammux.IDSpaceHigh}, nil
}

// AcceptSession accepts one raw unix connection and wraps it in a Session using
// the same canonical local-unix binding as NewSession.
func (listener *SessionListener) AcceptSession(ctx context.Context) (transport.Session, error) {
	if listener == nil || listener.listener == nil {
		return nil, transport.ErrListenerClosed
	}
	raw, err := listener.listener.Accept(ctx)
	if err != nil {
		return nil, err
	}
	return NewSession(raw, listener.listener.Addr(), listener.space)
}

// Addr returns the user-visible listener path.
func (listener *SessionListener) Addr() string {
	if listener == nil || listener.listener == nil {
		return ""
	}
	return listener.listener.Addr()
}

// Close closes the underlying raw listener and removes its socket paths.
func (listener *SessionListener) Close() error {
	if listener == nil || listener.listener == nil {
		return nil
	}
	return listener.listener.Close()
}
