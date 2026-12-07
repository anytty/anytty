// Package websocket exposes a first-class transport.Session over WebSocket
// binary messages. It carries reliable, ordered MessageStreams only. The Go
// server is an http.Handler that upgrades only requests authorized by an
// enclosing HTTP boundary; this package never opens a public listener.
package websocket

import (
	"fmt"
	"sync"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"golang.org/x/net/websocket"
)

const rawMaxFrameBytes = wire.MaxEncodedFrameSize

// Transport adapts one WebSocket binary-message stream to the message-oriented
// transport.Transport contract. One binary message is exactly one frame.
type Transport struct {
	conn *websocket.Conn

	sendMu sync.Mutex

	done      chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

var _ transport.Transport = (*Transport)(nil)

func newTransport(conn *websocket.Conn) (*Transport, error) {
	if conn == nil {
		return nil, fmt.Errorf("transport/websocket: nil connection")
	}
	return &Transport{conn: conn, done: make(chan struct{})}, nil
}

// Send writes one complete binary message.
func (t *Transport) Send(frame []byte) error {
	if t == nil || t.conn == nil {
		return transport.ErrSessionClosed
	}
	if len(frame) > rawMaxFrameBytes {
		return transport.ErrFrameTooLarge
	}
	select {
	case <-t.done:
		return transport.ErrSessionClosed
	default:
	}
	t.sendMu.Lock()
	defer t.sendMu.Unlock()
	if err := websocket.Message.Send(t.conn, frame); err != nil {
		t.closeDone()
		return err
	}
	return nil
}

// Recv returns one complete binary message. WebSocket close/error is surfaced
// as the underlying error; the Session turns it into a terminal session close.
func (t *Transport) Recv() ([]byte, error) {
	if t == nil || t.conn == nil {
		return nil, transport.ErrSessionClosed
	}
	select {
	case <-t.done:
		return nil, transport.ErrSessionClosed
	default:
	}
	var frame []byte
	if err := websocket.Message.Receive(t.conn, &frame); err != nil {
		t.closeDone()
		return nil, err
	}
	if len(frame) > rawMaxFrameBytes {
		t.closeDone()
		return nil, fmt.Errorf("%w: websocket message %d > %d", transport.ErrFrameTooLarge, len(frame), rawMaxFrameBytes)
	}
	return frame, nil
}

// Close closes the WebSocket connection.
func (t *Transport) Close() error {
	if t == nil {
		return nil
	}
	t.closeOnce.Do(func() {
		t.closeDone()
		if t.conn != nil {
			t.closeErr = t.conn.Close()
		}
	})
	return t.closeErr
}

// Done closes when Close is called or the read side fails.
func (t *Transport) Done() <-chan struct{} {
	if t == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return t.done
}

func (t *Transport) closeDone() {
	if t == nil {
		return
	}
	t.doneOnce.Do(func() {
		close(t.done)
	})
}
