package enginehost

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/proto/access/wire"
	sharedtransport "github.com/anytty/anytty/shared/transport"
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

func waitForDesktopInput(t *testing.T, stream *desktopTestStream, want []byte) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case sent := <-stream.sent:
			if sent.typ == wire.TypeDesktopInput && string(sent.payload) == string(want) {
				return
			}
			// Desktop clock sync shares the reliable input stream; ignore it.
		case <-deadline:
			t.Fatalf("desktop input %q was not sent", want)
		}
	}
}

var _ clientruntime.ResourceStream = (*desktopTestStream)(nil)

type desktopTestMediaSession struct {
	frames    chan sharedtransport.MediaFrame
	closed    chan struct{}
	closeOnce sync.Once
	keyframes chan struct{}
}

func newDesktopTestMediaSession() *desktopTestMediaSession {
	return &desktopTestMediaSession{
		frames:    make(chan sharedtransport.MediaFrame, 8),
		closed:    make(chan struct{}),
		keyframes: make(chan struct{}, 8),
	}
}

func (media *desktopTestMediaSession) SendFrame(context.Context, sharedtransport.MediaFrame) error {
	return nil
}

func (media *desktopTestMediaSession) RecvFrame(ctx context.Context) (sharedtransport.MediaFrame, error) {
	select {
	case <-ctx.Done():
		return sharedtransport.MediaFrame{}, ctx.Err()
	case <-media.closed:
		return sharedtransport.MediaFrame{}, io.EOF
	case frame := <-media.frames:
		frame.Data = append([]byte(nil), frame.Data...)
		return frame, nil
	}
}

func (media *desktopTestMediaSession) RequestKeyframe() {
	select {
	case media.keyframes <- struct{}{}:
	default:
	}
}

func (*desktopTestMediaSession) SetBitrate(int64)            {}
func (*desktopTestMediaSession) OnTargetBitrate(func(int64)) {}
func (*desktopTestMediaSession) OnBackpressure(func(bool))   {}
func (*desktopTestMediaSession) Stats() sharedtransport.MediaStats {
	return sharedtransport.MediaStats{}
}

func (media *desktopTestMediaSession) Close() error {
	media.closeOnce.Do(func() { close(media.closed) })
	return nil
}

func (media *desktopTestMediaSession) deliver(frame sharedtransport.MediaFrame) {
	media.frames <- frame
}

func TestDesktopMediaSessionFeedsCompleteFramesAndClose(t *testing.T) {
	t.Parallel()
	control := newDesktopTestStream()
	media := newDesktopTestMediaSession()
	host := &Host{}
	if err := host.StartDesktopMediaSession(context.Background(), media, control); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.CloseDesktop() }()

	select {
	case frame := <-control.sent:
		if frame.typ != wire.TypeDesktopReady || string(frame.payload) != "media" {
			t.Fatalf("ready frame = %d %q", frame.typ, frame.payload)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop media session did not request media mode")
	}

	video := []byte{0, 0, 0, 1, 0x67, 0x42}
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, Data: video, IsKeyframe: true})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	frame, err := host.NextDesktopVideo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(frame) != string(video) {
		t.Fatalf("video frame = %x, want %x", frame, video)
	}

	audio := []byte{0x01, 0x02, 0x03, 0x04}
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackAudio, Data: audio})
	audioFrame, err := host.NextDesktopAudio(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(audioFrame) != string(audio) {
		t.Fatalf("audio frame = %x, want %x", audioFrame, audio)
	}

	if err := host.SendDesktopInput([]byte(`{"type":"pointer"}`)); err != nil {
		t.Fatal(err)
	}
	waitForDesktopInput(t, control, []byte(`{"type":"pointer"}`))

	_ = control.Close()
	select {
	case <-media.closed:
	case <-time.After(time.Second):
		t.Fatal("media Session was not closed with the desktop control stream")
	}
}
