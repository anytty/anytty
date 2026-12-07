package streammux

import (
	"io"
	"sync"

	"github.com/anytty/anytty/shared/transport"
)

// rawPipe is a minimal in-process raw transport used only by streammux tests.
// It mirrors the ownership rules of the production memory/unix transports:
// Send clones, Recv returns owned bytes, and closing one endpoint unblocks the
// peer after already-sent frames are drained.
type rawPipe struct {
	incoming <-chan []byte
	outgoing chan<- []byte
	done     chan struct{}
	peerDone <-chan struct{}

	closeOnce sync.Once
}

var _ transport.Transport = (*rawPipe)(nil)

func newRawPipePair() (*rawPipe, *rawPipe) {
	aToB := make(chan []byte, 1024)
	bToA := make(chan []byte, 1024)
	aDone := make(chan struct{})
	bDone := make(chan struct{})
	a := &rawPipe{incoming: bToA, outgoing: aToB, done: aDone, peerDone: bDone}
	b := &rawPipe{incoming: aToB, outgoing: bToA, done: bDone, peerDone: aDone}
	return a, b
}

func (r *rawPipe) Send(frame []byte) error {
	select {
	case <-r.done:
		return io.EOF
	case <-r.peerDone:
		return io.EOF
	default:
	}
	data := append([]byte(nil), frame...)
	select {
	case <-r.done:
		return io.EOF
	case <-r.peerDone:
		return io.EOF
	case r.outgoing <- data:
		return nil
	}
}

func (r *rawPipe) Recv() ([]byte, error) {
	select {
	case <-r.done:
		return nil, io.EOF
	default:
	}
	select {
	case data := <-r.incoming:
		return data, nil
	case <-r.done:
		return nil, io.EOF
	case <-r.peerDone:
		select {
		case data := <-r.incoming:
			return data, nil
		default:
			return nil, io.EOF
		}
	}
}

func (r *rawPipe) Close() error {
	r.closeOnce.Do(func() {
		close(r.done)
	})
	return nil
}

func (r *rawPipe) Done() <-chan struct{} {
	return r.done
}
