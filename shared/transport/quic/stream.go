package quic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/anytty/anytty/shared/transport"
	quicgo "github.com/quic-go/quic-go"
)

const streamRecvQueueDepth = 256

// Stream adapts a single bidirectional QUIC stream to transport.MessageStream.
type Stream struct {
	session *Session
	qs      *quicgo.Stream
	spec    transport.StreamSpec

	writeMu     sync.Mutex
	writeClosed atomic.Bool
	resetFlag   atomic.Bool

	recvCh   chan []byte
	recvDone chan struct{}
	recvMu   sync.Mutex
	recvErr  error
}

var _ transport.MessageStream = (*Stream)(nil)

func newStream(session *Session, qs *quicgo.Stream, spec transport.StreamSpec) *Stream {
	st := &Stream{
		session:  session,
		qs:       qs,
		spec:     cloneStreamSpec(spec),
		recvCh:   make(chan []byte, streamRecvQueueDepth),
		recvDone: make(chan struct{}),
	}
	go st.readLoop()
	return st
}

func (st *Stream) Spec() transport.StreamSpec {
	return cloneStreamSpec(st.spec)
}

func (st *Stream) Send(ctx context.Context, frame []byte) error {
	if st == nil || st.qs == nil {
		return transport.ErrStreamClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	maxFrame := st.session.maxFrameBytes()
	if len(frame) > maxFrame {
		return fmt.Errorf("%w: %d > %d", transport.ErrFrameTooLarge, len(frame), maxFrame)
	}
	if st.resetFlag.Load() {
		return transport.ErrStreamReset
	}
	if st.writeClosed.Load() {
		return transport.ErrStreamClosed
	}
	if st.session.closed.Load() {
		return transport.ErrSessionClosed
	}

	st.writeMu.Lock()
	defer st.writeMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	if st.resetFlag.Load() {
		return transport.ErrStreamReset
	}
	if st.writeClosed.Load() {
		return transport.ErrStreamClosed
	}
	if st.session.closed.Load() {
		return transport.ErrSessionClosed
	}

	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(frame)))
	buf := make([]byte, 4+len(frame))
	copy(buf[:4], hdr[:])
	copy(buf[4:], frame)

	if _, err := st.qs.Write(buf); err != nil {
		return st.mapWriteError(err)
	}
	st.session.streamSent.Store(true)
	return nil
}

func (st *Stream) Recv(ctx context.Context) ([]byte, error) {
	if st == nil {
		return nil, transport.ErrStreamClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Prefer already-buffered frames so peer-close drain succeeds deterministically.
	select {
	case frame, ok := <-st.recvCh:
		if ok {
			return frame, nil
		}
		return nil, st.terminalRecvErr()
	default:
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case frame, ok := <-st.recvCh:
		if ok {
			return frame, nil
		}
		return nil, st.terminalRecvErr()
	}
}

func (st *Stream) CloseWrite() error {
	if st == nil || st.qs == nil {
		return nil
	}
	st.writeMu.Lock()
	defer st.writeMu.Unlock()
	if st.writeClosed.Swap(true) {
		return nil
	}
	if st.resetFlag.Load() {
		return nil
	}
	return st.qs.Close()
}

func (st *Stream) Reset(_ error) error {
	if st == nil || st.qs == nil {
		return nil
	}
	st.resetFlag.Store(true)
	st.writeClosed.Store(true)
	st.qs.CancelWrite(streamErrReset)
	st.qs.CancelRead(streamErrReset)
	return nil
}

func (st *Stream) Close() error {
	if st == nil || st.qs == nil {
		return nil
	}
	_ = st.CloseWrite()
	st.qs.CancelRead(0)
	return nil
}

func (st *Stream) readLoop() {
	defer func() {
		close(st.recvCh)
		close(st.recvDone)
	}()
	var hdr [4]byte
	for {
		_, err := io.ReadFull(st.qs, hdr[:])
		if err != nil {
			st.setRecvErr(st.mapReadError(err))
			return
		}
		length := int(binary.BigEndian.Uint32(hdr[:]))
		maxFrame := st.session.maxFrameBytes()
		if length > maxFrame {
			st.qs.CancelRead(streamErrReset)
			st.setRecvErr(fmt.Errorf("%w: %d > %d", transport.ErrFrameTooLarge, length, maxFrame))
			return
		}
		payload := make([]byte, length)
		if length > 0 {
			if _, err := io.ReadFull(st.qs, payload); err != nil {
				st.setRecvErr(st.mapReadError(err))
				return
			}
		}
		st.recvCh <- payload
	}
}

func (st *Stream) setRecvErr(err error) {
	st.recvMu.Lock()
	if st.recvErr == nil {
		st.recvErr = err
	}
	st.recvMu.Unlock()
}

func (st *Stream) terminalRecvErr() error {
	st.recvMu.Lock()
	err := st.recvErr
	st.recvMu.Unlock()
	if err != nil {
		return err
	}
	if st.resetFlag.Load() {
		return transport.ErrStreamReset
	}
	if st.session.closed.Load() {
		return transport.ErrSessionClosed
	}
	return io.EOF
}

func (st *Stream) mapReadError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, io.EOF) {
		return io.EOF
	}
	var streamErr *quicgo.StreamError
	if errors.As(err, &streamErr) {
		if streamErr.ErrorCode == streamErrReset || st.resetFlag.Load() {
			return fmt.Errorf("%w: quic stream reset (%d)", transport.ErrStreamReset, streamErr.ErrorCode)
		}
		return transport.ErrStreamClosed
	}
	if st.resetFlag.Load() {
		return transport.ErrStreamReset
	}
	return st.session.mapConnError(err)
}

func (st *Stream) mapWriteError(err error) error {
	if err == nil {
		return nil
	}
	var streamErr *quicgo.StreamError
	if errors.As(err, &streamErr) {
		return fmt.Errorf("%w: quic stream reset (%d)", transport.ErrStreamReset, streamErr.ErrorCode)
	}
	if st.resetFlag.Load() {
		return transport.ErrStreamReset
	}
	return st.session.mapConnError(err)
}

func cloneStreamSpec(spec transport.StreamSpec) transport.StreamSpec {
	out := spec
	if spec.OpaqueToken != nil {
		out.OpaqueToken = append([]byte(nil), spec.OpaqueToken...)
	}
	if spec.Metadata != nil {
		out.Metadata = make(map[string]string, len(spec.Metadata))
		for k, v := range spec.Metadata {
			out.Metadata[k] = v
		}
	}
	return out
}

func writeStreamOpenHeader(w io.Writer, spec transport.StreamSpec) error {
	var body bytes.Buffer
	writeLenString(&body, spec.StreamID)
	writeLenString(&body, spec.ResourceKind)
	writeLenBytes(&body, spec.OpaqueToken)
	var prio [4]byte
	binary.BigEndian.PutUint32(prio[:], uint32(int32(spec.Priority)))
	body.Write(prio[:])

	keys := make([]string, 0, len(spec.Metadata))
	for k := range spec.Metadata {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var count [4]byte
	binary.BigEndian.PutUint32(count[:], uint32(len(keys)))
	body.Write(count[:])
	for _, k := range keys {
		writeLenString(&body, k)
		writeLenString(&body, spec.Metadata[k])
	}
	if body.Len() > maxSpecBytes {
		return fmt.Errorf("%w: stream spec %d > %d", transport.ErrFrameTooLarge, body.Len(), maxSpecBytes)
	}
	pkt := make([]byte, 1+4+body.Len())
	pkt[0] = streamKindMessage
	binary.BigEndian.PutUint32(pkt[1:5], uint32(body.Len()))
	copy(pkt[5:], body.Bytes())
	_, err := w.Write(pkt)
	return err
}

func readStreamOpenHeader(r io.Reader) (transport.StreamSpec, error) {
	length, err := readUint32(r)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	if length > maxSpecBytes {
		return transport.StreamSpec{}, fmt.Errorf("%w: stream spec %d > %d", transport.ErrFrameTooLarge, length, maxSpecBytes)
	}
	raw := make([]byte, length)
	if _, err := io.ReadFull(r, raw); err != nil {
		return transport.StreamSpec{}, err
	}
	rd := bytes.NewReader(raw)
	streamID, err := readLenString(rd)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	resourceKind, err := readLenString(rd)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	token, err := readLenBytes(rd)
	if err != nil {
		return transport.StreamSpec{}, err
	}
	var prio [4]byte
	if _, err := io.ReadFull(rd, prio[:]); err != nil {
		return transport.StreamSpec{}, err
	}
	var countBuf [4]byte
	if _, err := io.ReadFull(rd, countBuf[:]); err != nil {
		return transport.StreamSpec{}, err
	}
	count := int(binary.BigEndian.Uint32(countBuf[:]))
	if count < 0 || count > 1024 {
		return transport.StreamSpec{}, errors.New("transport/quic: invalid stream metadata count")
	}
	var meta map[string]string
	if count > 0 {
		meta = make(map[string]string, count)
		for i := 0; i < count; i++ {
			k, err := readLenString(rd)
			if err != nil {
				return transport.StreamSpec{}, err
			}
			v, err := readLenString(rd)
			if err != nil {
				return transport.StreamSpec{}, err
			}
			meta[k] = v
		}
	}
	return transport.StreamSpec{
		StreamID:     streamID,
		ResourceKind: resourceKind,
		OpaqueToken:  token,
		Priority:     int(int32(binary.BigEndian.Uint32(prio[:]))),
		Metadata:     meta,
	}, nil
}

func writeLenString(b *bytes.Buffer, s string) {
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(s)))
	b.Write(hdr[:])
	b.WriteString(s)
}

func writeLenBytes(b *bytes.Buffer, data []byte) {
	if data == nil {
		var hdr [4]byte
		binary.BigEndian.PutUint32(hdr[:], 0xffffffff)
		b.Write(hdr[:])
		return
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(data)))
	b.Write(hdr[:])
	b.Write(data)
}

func readLenString(r *bytes.Reader) (string, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return "", err
	}
	n := int(binary.BigEndian.Uint32(hdr[:]))
	if n < 0 || n > r.Len() {
		return "", io.ErrUnexpectedEOF
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func readLenBytes(r *bytes.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	rawLen := binary.BigEndian.Uint32(hdr[:])
	if rawLen == 0xffffffff {
		return nil, nil
	}
	n := int(rawLen)
	if n < 0 || n > r.Len() {
		return nil, io.ErrUnexpectedEOF
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
