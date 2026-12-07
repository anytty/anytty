// Package framed adapts a reliable, ordered byte stream to the legacy
// transport.Transport message contract with a 4-byte big-endian length prefix
// per frame.
//
// It is an internal implementation detail of the TCP and SSH Session adapters.
// It is transport-neutral: the only anytty package it knows is shared/transport.
package framed

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/anytty/anytty/shared/transport"
)

// ErrHalfCloseUnsupported reports that the underlying connection has no
// CloseWrite method.
var ErrHalfCloseUnsupported = errors.New("transport/framed: underlying stream does not support half-close")

// Conn is the reliable ordered byte stream owned by a Transport.
type Conn interface {
	io.ReadWriteCloser
}

// Transport frames messages over one reliable ordered byte stream. Send may be
// called concurrently; Recv has a single reader, matching streammux's ownership
// model.
type Transport struct {
	conn          Conn
	maxFrameBytes int

	writeMu sync.Mutex

	done      chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

var _ transport.Transport = (*Transport)(nil)

// New wraps conn. maxFrameBytes bounds one complete frame payload (excluding the
// 4-byte prefix). The Transport takes ownership of conn and closes it from Close.
func New(conn Conn, maxFrameBytes int) (*Transport, error) {
	if conn == nil {
		return nil, errors.New("transport/framed: nil connection")
	}
	if maxFrameBytes <= 0 || uint64(maxFrameBytes) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("transport/framed: invalid max frame bytes %d", maxFrameBytes)
	}
	return &Transport{
		conn:          conn,
		maxFrameBytes: maxFrameBytes,
		done:          make(chan struct{}),
	}, nil
}

// Send writes one complete length-prefixed frame.
func (t *Transport) Send(frame []byte) error {
	if t == nil || t.conn == nil {
		return transport.ErrSessionClosed
	}
	if len(frame) > t.maxFrameBytes {
		return transport.ErrFrameTooLarge
	}
	select {
	case <-t.done:
		return transport.ErrSessionClosed
	default:
	}

	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	select {
	case <-t.done:
		return transport.ErrSessionClosed
	default:
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(frame)))
	if err := writeFull(t.conn, header[:]); err != nil {
		t.closeDone()
		return err
	}
	if err := writeFull(t.conn, frame); err != nil {
		t.closeDone()
		return err
	}
	return nil
}

// Recv reads one complete frame. A normal peer half-close is returned as io.EOF.
func (t *Transport) Recv() ([]byte, error) {
	if t == nil || t.conn == nil {
		return nil, io.EOF
	}
	select {
	case <-t.done:
		return nil, io.EOF
	default:
	}
	var header [4]byte
	if _, err := io.ReadFull(t.conn, header[:]); err != nil {
		t.closeDone()
		return nil, err
	}
	length := binary.BigEndian.Uint32(header[:])
	if length > uint32(t.maxFrameBytes) {
		err := fmt.Errorf("%w: frame payload %d > %d", transport.ErrFrameTooLarge, length, t.maxFrameBytes)
		t.closeDone()
		return nil, err
	}
	frame := make([]byte, int(length))
	if _, err := io.ReadFull(t.conn, frame); err != nil {
		t.closeDone()
		return nil, err
	}
	return frame, nil
}

// CloseWrite half-closes the underlying stream when it supports CloseWrite
// (TCPConn, tls.Conn, ssh.Channel). Frames already handed to the stream keep
// their order; the peer observes EOF after draining them.
func (t *Transport) CloseWrite() error {
	if t == nil || t.conn == nil {
		return transport.ErrSessionClosed
	}
	closer, ok := t.conn.(interface{ CloseWrite() error })
	if !ok {
		return ErrHalfCloseUnsupported
	}
	return closer.CloseWrite()
}

// Close closes the underlying stream and releases the done signal.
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

// Done closes when Close is called or the underlying read side fails.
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

func writeFull(writer io.Writer, payload []byte) error {
	for len(payload) > 0 {
		written, err := writer.Write(payload)
		if err != nil {
			return err
		}
		if written <= 0 {
			return io.ErrShortWrite
		}
		payload = payload[written:]
	}
	return nil
}
