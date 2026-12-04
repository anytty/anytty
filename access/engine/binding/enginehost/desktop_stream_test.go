package enginehost

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/proto/access/wire"
)

type desktopTestStream struct {
	frames chan desktopTestFrame
	sent   chan desktopTestFrame
	closed chan struct{}
	once   sync.Once
}

type desktopTestFrame struct {
	typ     uint8
	payload []byte
}

func newDesktopTestStream() *desktopTestStream {
	return &desktopTestStream{
		frames: make(chan desktopTestFrame, 8),
		sent:   make(chan desktopTestFrame, 8),
		closed: make(chan struct{}),
	}
}

func (stream *desktopTestStream) Receive(ctx context.Context) (uint8, []byte, error) {
	select {
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	case <-stream.closed:
		return 0, nil, io.EOF
	case frame := <-stream.frames:
		return frame.typ, append([]byte(nil), frame.payload...), nil
	}
}

func (stream *desktopTestStream) Send(_ context.Context, typ uint8, payload []byte) error {
	stream.sent <- desktopTestFrame{typ: typ, payload: append([]byte(nil), payload...)}
	return nil
}

func (stream *desktopTestStream) Close() error {
	stream.once.Do(func() { close(stream.closed) })
	return nil
}

func TestDesktopResourceStreamFeedsVideoAndSendsInput(t *testing.T) {
	t.Parallel()
	stream := newDesktopTestStream()
	host := &Host{}
	if err := host.StartDesktopStream(context.Background(), stream); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.CloseDesktop() }()

	select {
	case frame := <-stream.sent:
		if frame.typ != wire.TypeDesktopReady {
			t.Fatalf("first outbound frame = %d, want desktop ready", frame.typ)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop stream did not send ready")
	}

	encoded := []byte{0, 0, 0, 1, 0x67, 0x42}
	stream.frames <- desktopTestFrame{typ: wire.TypeDesktopVideo, payload: encoded}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	frame, err := host.NextDesktopVideo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(frame) != string(encoded) {
		t.Fatalf("video frame = %x, want %x", frame, encoded)
	}

	input := []byte(`{"type":"pointer"}`)
	if err := host.SendDesktopInput(input); err != nil {
		t.Fatal(err)
	}
	select {
	case sent := <-stream.sent:
		if sent.typ != wire.TypeDesktopInput || string(sent.payload) != string(input) {
			t.Fatalf("input frame = %d %q", sent.typ, sent.payload)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop input was not sent")
	}
}

var _ clientruntime.ResourceStream = (*desktopTestStream)(nil)

type desktopTestMedia struct {
	mu      sync.Mutex
	handler func([]byte)
	closed  chan struct{}
	once    sync.Once
	sent    chan []byte
}

func newDesktopTestMedia() *desktopTestMedia {
	return &desktopTestMedia{closed: make(chan struct{}), sent: make(chan []byte, 8)}
}

func (media *desktopTestMedia) SetMessageHandler(handler func([]byte)) {
	media.mu.Lock()
	media.handler = handler
	media.mu.Unlock()
}

func (media *desktopTestMedia) SetCloseHandler(func()) {}

func (media *desktopTestMedia) BufferedAmount() uint64 { return 0 }

func (media *desktopTestMedia) SetBufferedAmountLowThreshold(uint64) {}

func (media *desktopTestMedia) SetBufferedAmountLowHandler(func()) {}

func (media *desktopTestMedia) Send(payload []byte) error {
	media.sent <- append([]byte(nil), payload...)
	return nil
}

func (media *desktopTestMedia) Close() error {
	media.once.Do(func() { close(media.closed) })
	return nil
}

func (media *desktopTestMedia) deliver(payload []byte) {
	media.mu.Lock()
	handler := media.handler
	media.mu.Unlock()
	if handler != nil {
		handler(append([]byte(nil), payload...))
	}
}

func TestDesktopMediaStreamUsesUnorderedVideoAndReliableControl(t *testing.T) {
	t.Parallel()
	control := newDesktopTestStream()
	media := newDesktopTestMedia()
	host := &Host{}
	if err := host.StartDesktopMediaStream(context.Background(), media, control); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.CloseDesktop() }()

	select {
	case frame := <-control.sent:
		if frame.typ != wire.TypeDesktopReady || string(frame.payload) != "media" {
			t.Fatalf("ready frame = %d %q", frame.typ, frame.payload)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop media stream did not request media mode")
	}

	encoded := []byte{0, 0, 0, 1, 0x67}
	media.deliver(encoded)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	frame, err := host.NextDesktopVideo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(frame) != string(encoded) {
		t.Fatalf("video frame = %x, want %x", frame, encoded)
	}

	if err := host.SendDesktopInput([]byte(`{"type":"pointer"}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case sent := <-control.sent:
		if sent.typ != wire.TypeDesktopInput {
			t.Fatalf("input frame type = %d", sent.typ)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop input did not use the reliable control stream")
	}
}
