package remoteauth

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/anytty/anytty/shared/transport"
)

// MessageStreamTransport adapts one control transport.MessageStream to the raw
// transport.Transport shape expected by the remoteauth state machines. It is a
// handshake-boundary adapter only: after authorization the caller must hand
// the same MessageStream (not this carrier) to the session core so business
// frames stay on the Session path and no second raw reader is started.
//
// Send and Recv map exactly one complete MessageStream payload to one raw
// transport message. The carrier never frames, splits or coalesces payloads.
// Close is idempotent and closes only the wrapped stream, not the owning
// Session.
type MessageStreamTransport struct {
	stream transport.MessageStream

	// ctx bounds Send and Done. It is cancelled by Close or the owning Session.
	ctx    context.Context
	cancel context.CancelFunc

	// recvCtx is cancelled only by Close. A session close must not race ahead of
	// already-queued handshake frames: streammux delivers queued data before its
	// terminal ErrSessionClosed, and Recv must be allowed to drain that queue.
	recvCtx    context.Context
	recvCancel context.CancelFunc

	closeOnce sync.Once
	closeErr  error
}

var _ transport.Transport = (*MessageStreamTransport)(nil)

// NewMessageStreamTransport wraps stream for one handshake. sessionDone is the
// owning Session's Done channel; when it closes, Send/Done stop and the stream
// itself terminates. A nil sessionDone keeps the carrier alive until Close.
func NewMessageStreamTransport(stream transport.MessageStream, sessionDone <-chan struct{}) (*MessageStreamTransport, error) {
	if stream == nil {
		return nil, errors.New("remoteauth: handshake message stream is required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	recvCtx, recvCancel := context.WithCancel(context.Background())
	carrier := &MessageStreamTransport{
		stream:     stream,
		ctx:        ctx,
		cancel:     cancel,
		recvCtx:    recvCtx,
		recvCancel: recvCancel,
	}
	if sessionDone != nil {
		go func() {
			select {
			case <-sessionDone:
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	return carrier, nil
}

// Send sends one complete handshake frame. The payload is copied because the
// auth state machine reuses neither its envelope nor the encoded frame, but
// the raw Transport contract gives no aliasing guarantee to adapters.
func (carrier *MessageStreamTransport) Send(frame []byte) error {
	if carrier == nil || carrier.stream == nil {
		return io.EOF
	}
	if err := carrier.ctx.Err(); err != nil {
		return err
	}
	return carrier.stream.Send(carrier.ctx, append([]byte(nil), frame...))
}

// Recv receives one complete handshake frame. io.EOF and stable transport
// errors pass through unchanged so the handshake can classify the failure.
func (carrier *MessageStreamTransport) Recv() ([]byte, error) {
	if carrier == nil || carrier.stream == nil {
		return nil, io.EOF
	}
	return carrier.stream.Recv(carrier.recvCtx)
}

// Close releases the handshake stream. It is idempotent and does not close the
// owning Session; the access layer decides whether the Session survives
// (capability handoff) or must be rejected as a whole.
func (carrier *MessageStreamTransport) Close() error {
	if carrier == nil {
		return nil
	}
	carrier.closeOnce.Do(func() {
		carrier.cancel()
		carrier.recvCancel()
		if carrier.stream != nil {
			carrier.closeErr = carrier.stream.Close()
		}
	})
	return carrier.closeErr
}

// Done closes when the carrier is closed or the owning Session terminates.
func (carrier *MessageStreamTransport) Done() <-chan struct{} {
	if carrier == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return carrier.ctx.Done()
}
