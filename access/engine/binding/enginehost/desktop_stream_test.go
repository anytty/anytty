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

func TestDesktopMediaSessionH265DiscontinuityEmitsDamageAndRecoversOnIDR(t *testing.T) {
	t.Parallel()
	control := newDesktopTestStream()
	media := newDesktopTestMediaSession()
	host := &Host{}
	if err := host.StartDesktopMediaSession(context.Background(), media, control); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.CloseDesktop() }()

	// Drain ready frame.
	<-control.sent

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	idr1 := []byte{0, 0, 0, 1, 0x26, 0x01, 0x01}
	p2 := []byte{0, 0, 0, 1, 0x02, 0x01, 0x02}
	p4 := []byte{0, 0, 0, 1, 0x02, 0x01, 0x04}
	p5 := []byte{0, 0, 0, 1, 0x02, 0x01, 0x05}
	idr6 := []byte{0, 0, 0, 1, 0x26, 0x01, 0x06}
	p7 := []byte{0, 0, 0, 1, 0x02, 0x01, 0x07}

	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 1, Codec: "h265", IsKeyframe: true, Data: idr1})
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 2, Codec: "h265", Data: p2})

	got, err := host.NextDesktopVideo(ctx)
	if err != nil || string(got) != string(idr1) {
		t.Fatalf("frame 1 = %x err=%v, want %x", got, err, idr1)
	}
	got, err = host.NextDesktopVideo(ctx)
	if err != nil || string(got) != string(p2) {
		t.Fatalf("frame 2 = %x err=%v, want %x", got, err, p2)
	}

	// Skip FrameID 3: FrameID 4 must trigger ATDR and drop p4/p5 until idr6.
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 4, Codec: "h265", Data: p4})
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 5, Codec: "h265", Data: p5})
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 6, Codec: "h265", IsKeyframe: true, Data: idr6})
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 7, Codec: "h265", Data: p7})

	got, err = host.NextDesktopVideo(ctx)
	if err != nil || string(got) != desktopVideoDamageMarker {
		t.Fatalf("after gap got %q err=%v, want %q", got, err, desktopVideoDamageMarker)
	}
	select {
	case <-media.keyframes:
	case <-time.After(time.Second):
		t.Fatal("media.RequestKeyframe was not called on H.265 frame gap")
	}
	waitForDesktopInput(t, control, []byte(`{"type":"keyframe"}`))

	got, err = host.NextDesktopVideo(ctx)
	if err != nil || string(got) != string(idr6) {
		t.Fatalf("recovery IDR = %x err=%v, want %x", got, err, idr6)
	}
	got, err = host.NextDesktopVideo(ctx)
	if err != nil || string(got) != string(p7) {
		t.Fatalf("post-recovery P = %x err=%v, want %x", got, err, p7)
	}
}

func TestDesktopMediaSessionPyroWaveAllowsFrameGapsWithoutDamage(t *testing.T) {
	t.Parallel()
	control := newDesktopTestStream()
	media := newDesktopTestMediaSession()
	host := &Host{}
	if err := host.StartDesktopMediaSession(context.Background(), media, control); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.CloseDesktop() }()
	<-control.sent

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	f1 := []byte("PYW1frame1")
	f3 := []byte("PYW1frame3")
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 1, Codec: "pyrowave", IsKeyframe: true, Data: f1})
	media.deliver(sharedtransport.MediaFrame{Track: sharedtransport.MediaTrackVideo, FrameID: 3, Codec: "pyrowave", IsKeyframe: true, Data: f3})

	got, err := host.NextDesktopVideo(ctx)
	if err != nil || string(got) != string(f1) {
		t.Fatalf("pyrowave frame 1 = %q err=%v", got, err)
	}
	got, err = host.NextDesktopVideo(ctx)
	if err != nil || string(got) != string(f3) {
		t.Fatalf("pyrowave frame 3 = %q err=%v, want %q", got, err, f3)
	}
}
