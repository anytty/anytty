package endpoint

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
)

// sessionFakeStream adapts one transport.Session to the fake daemon's frame
// boundary. Channel 0 is the control MessageStream; every resource channel is
// accepted from the client and read by its own goroutine. Frames are merged
// into one ordered read stream so the fake session loop is unchanged.
type sessionFakeStream struct {
	session transport.Session
	control transport.MessageStream

	incoming chan sessionFakeRead
	done     chan struct{}
	once     sync.Once
	err      error

	mu      sync.Mutex
	streams map[uint16]transport.MessageStream
	notify  chan struct{}
}

type sessionFakeRead struct {
	channel uint16
	typ     uint8
	payload []byte
	err     error
}

func newSessionFakeStream(ctx context.Context, session transport.Session) (*sessionFakeStream, error) {
	if session == nil {
		return nil, errors.New("fake daemon session is required")
	}
	control, err := session.AcceptStream(ctx)
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	stream := &sessionFakeStream{
		session:  session,
		control:  control,
		incoming: make(chan sessionFakeRead, 64),
		done:     make(chan struct{}),
		streams:  make(map[uint16]transport.MessageStream),
		notify:   make(chan struct{}),
	}
	go stream.readControl()
	go stream.acceptResources()
	return stream, nil
}

func (stream *sessionFakeStream) readControl() {
	stream.readLoop(stream.control)
}

func (stream *sessionFakeStream) acceptResources() {
	for {
		resource, err := stream.session.AcceptStream(context.Background())
		if err != nil {
			return
		}
		spec := resource.Spec()
		if len(spec.OpaqueToken) < 2 {
			_ = resource.Reset(errors.New("fake daemon: resource token is required"))
			continue
		}
		channel := binary.BigEndian.Uint16(spec.OpaqueToken[:2])
		if channel == 0 {
			_ = resource.Reset(errors.New("fake daemon: resource channel is required"))
			continue
		}
		stream.mu.Lock()
		stream.streams[channel] = resource
		stream.signalLocked()
		stream.mu.Unlock()
		go stream.readLoop(resource)
	}
}

func (stream *sessionFakeStream) readLoop(source transport.MessageStream) {
	for {
		frame, err := source.Recv(context.Background())
		if err != nil {
			stream.push(sessionFakeRead{err: err})
			return
		}
		channel, typ, payload, err := wire.DecodeFrame(frame)
		stream.push(sessionFakeRead{channel: channel, typ: typ, payload: payload, err: err})
		if err != nil {
			return
		}
	}
}

func (stream *sessionFakeStream) push(read sessionFakeRead) {
	select {
	case stream.incoming <- read:
	case <-stream.done:
	}
}

func (stream *sessionFakeStream) readFrame() (uint16, uint8, []byte, error) {
	select {
	case read := <-stream.incoming:
		return read.channel, read.typ, read.payload, read.err
	case <-stream.done:
		return 0, 0, nil, io.EOF
	}
}

func (stream *sessionFakeStream) writeFrame(frame []byte) error {
	channel, _, _, err := wire.DecodeFrame(frame)
	if err != nil {
		return err
	}
	if channel == 0 {
		return stream.control.Send(context.Background(), frame)
	}
	stream.mu.Lock()
	resource := stream.streams[channel]
	notify := stream.notify
	stream.mu.Unlock()
	if resource == nil {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for resource == nil {
			select {
			case <-notify:
			case <-stream.done:
				return io.EOF
			case <-timer.C:
				return errors.New("fake daemon: resource stream was not opened in time")
			}
			stream.mu.Lock()
			resource = stream.streams[channel]
			notify = stream.notify
			stream.mu.Unlock()
		}
	}
	return resource.Send(context.Background(), frame)
}

func (stream *sessionFakeStream) signalLocked() {
	close(stream.notify)
	stream.notify = make(chan struct{})
}

func (stream *sessionFakeStream) close() error {
	stream.once.Do(func() {
		close(stream.done)
		stream.err = stream.session.Close()
	})
	return stream.err
}

var _ fakeStream = (*sessionFakeStream)(nil)
