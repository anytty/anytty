package datachannel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"go/parser"
	"go/token"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
)

func validTestBinding(label string) transport.ChannelBinding {
	return transport.ChannelBinding{
		Kind: transport.ChannelBindingDTLSCertSHA256,
		Hash: sha256.Sum256([]byte(label)),
	}
}

func TestSessionRejectsNilTransportAndInvalidBinding(t *testing.T) {
	if _, err := NewSession(nil, nil, validTestBinding("nil"), streammux.IDSpaceLow); err == nil {
		t.Fatal("NewSession(nil) was accepted")
	}

	clientChannel, serverChannel := newFakeChannelPair()
	clientRaw := New(clientChannel)
	serverRaw := New(serverChannel)
	defer serverRaw.Close()

	if _, err := NewSession(clientRaw, nil, transport.ChannelBinding{}, streammux.IDSpaceLow); err == nil {
		t.Fatal("NewSession accepted a zero ChannelBinding")
	}
	select {
	case <-clientRaw.Done():
	case <-time.After(time.Second):
		t.Fatal("invalid binding did not close the rejected raw transport")
	}

	clientChannel, serverChannel = newFakeChannelPair()
	clientRaw = New(clientChannel)
	serverRaw = New(serverChannel)
	defer serverRaw.Close()
	invalidKind := transport.ChannelBinding{Kind: "made-up", Hash: validTestBinding("kind").Hash}
	if _, err := NewSession(clientRaw, nil, invalidKind, streammux.IDSpaceLow); err == nil {
		t.Fatal("NewSession accepted an unknown ChannelBinding kind")
	}
}

func TestSessionWithoutMediaReportsUnsupported(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientRaw := New(clientChannel)
	serverRaw := New(serverChannel)

	client, err := NewSession(clientRaw, nil, validTestBinding("client"), streammux.IDSpaceLow)
	if err != nil {
		t.Fatalf("NewSession(client): %v", err)
	}
	server, err := NewSession(serverRaw, nil, validTestBinding("server"), streammux.IDSpaceHigh)
	if err != nil {
		_ = client.Close()
		t.Fatalf("NewSession(server): %v", err)
	}
	defer client.Close()
	defer server.Close()

	caps := client.Capabilities()
	if !caps.ReliableStreams || !caps.HalfClose {
		t.Fatalf("capabilities = %+v, want reliable streams and half-close", caps)
	}
	if caps.UnreliableMedia {
		t.Fatal("session without a media channel advertises media")
	}
	if caps.MaxMediaFrameBytes != 0 {
		t.Fatalf("MaxMediaFrameBytes = %d, want 0", caps.MaxMediaFrameBytes)
	}
	if caps.MaxFrameBytes <= 0 || caps.MaxFrameBytes != sessionMaxFrameBytes {
		t.Fatalf("MaxFrameBytes = %d, want %d", caps.MaxFrameBytes, sessionMaxFrameBytes)
	}
	if caps.TransportKind != sessionTransportKind {
		t.Fatalf("TransportKind = %q", caps.TransportKind)
	}

	ctx := context.Background()
	spec := transport.MediaSpec{Track: transport.MediaTrackVideo, Codec: "h264"}
	for name, session := range map[string]*Session{"client": client, "server": server} {
		if _, err := session.OpenMedia(ctx, spec); !errors.Is(err, transport.ErrMediaUnsupported) {
			t.Errorf("%s OpenMedia = %v, want ErrMediaUnsupported", name, err)
		}
		if _, err := session.AcceptMedia(ctx); !errors.Is(err, transport.ErrMediaUnsupported) {
			t.Errorf("%s AcceptMedia = %v, want ErrMediaUnsupported", name, err)
		}
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.OpenMedia(canceled, spec); !errors.Is(err, context.Canceled) {
		t.Errorf("OpenMedia(canceled) = %v, want context.Canceled", err)
	}
}

func TestMediaSessionCompleteFrameAndMalformedDrop(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, mediaMaxMessageBytes)
	serverMedia := newMediaSession(serverChannel, mediaMaxMessageBytes)
	defer clientMedia.Close()
	defer serverMedia.Close()

	ctx := context.Background()
	keyframe := transport.MediaFrame{
		Track:      transport.MediaTrackVideo,
		FrameID:    41,
		Codec:      "h264",
		IsKeyframe: true,
		Flags:      0x01,
		Timestamp:  time.Unix(1_700_000_000, 123_456_789).UTC(),
		Data:       append([]byte{0x00, 0x00, 0x00, 0x01, 0x67}, bytes.Repeat([]byte{0x11}, 32<<10)...),
	}
	if err := clientMedia.SendFrame(ctx, keyframe); err != nil {
		t.Fatalf("SendFrame(keyframe): %v", err)
	}
	got, err := serverMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame(keyframe): %v", err)
	}
	assertMediaFrameEqual(t, got, keyframe)

	sentStats := clientMedia.Stats()
	if sentStats.FramesSent != 1 || sentStats.KeyframesSent != 1 || sentStats.LastFrameID != keyframe.FrameID {
		t.Fatalf("sent stats = %+v", sentStats)
	}
	receivedStats := serverMedia.Stats()
	if receivedStats.KeyframesRecv != 1 || receivedStats.LastFrameID != keyframe.FrameID {
		t.Fatalf("received stats = %+v", receivedStats)
	}

	// A short message is dropped with a stable error and never surfaces as a
	// frame.
	if err := clientChannel.Send([]byte{0x41}); err != nil {
		t.Fatalf("deliver short media message: %v", err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 1 {
		t.Fatalf("FramesDropped after short message = %d, want 1", got)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMalformedMediaFrame) {
		t.Fatalf("LastDropError after short message = %v, want ErrMalformedMediaFrame", err)
	}

	// Truncated and trailing-byte v2 messages are dropped by the v2 decoder;
	// they never seed partial reassembly state.
	small := transport.MediaFrame{
		Track:   transport.MediaTrackVideo,
		FrameID: 44,
		Codec:   "h264",
		Data:    []byte{0x00, 0x00, 0x00, 0x01, 0x41},
	}
	messages, err := encodeMediaFrameV2Fragments(small, mediaMaxMessageBytes, mediaMaxFrameBytes, 0)
	if err != nil {
		t.Fatalf("encode media frame: %v", err)
	}
	encoded := messages[0]
	if err := clientChannel.Send(encoded[:len(encoded)-1]); err != nil {
		t.Fatalf("deliver truncated media message: %v", err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 2 {
		t.Fatalf("FramesDropped after truncated message = %d, want 2", got)
	}
	if err := clientChannel.Send(append(append([]byte(nil), encoded...), 0x00)); err != nil {
		t.Fatalf("deliver trailing-byte media message: %v", err)
	}
	if got := serverMedia.Stats().FramesDropped; got != 3 {
		t.Fatalf("FramesDropped after trailing bytes = %d, want 3", got)
	}

	// The next valid frame is still delivered in full.
	pframe := transport.MediaFrame{
		Track:     transport.MediaTrackVideo,
		FrameID:   42,
		Codec:     "h264",
		Timestamp: time.Unix(1_700_000_000, 140_000_000).UTC(),
		Data:      append([]byte{0x00, 0x00, 0x00, 0x01, 0x41}, bytes.Repeat([]byte{0x22}, 1024)...),
	}
	if err := clientMedia.SendFrame(ctx, pframe); err != nil {
		t.Fatalf("SendFrame(pframe): %v", err)
	}
	got, err = serverMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame(pframe): %v", err)
	}
	assertMediaFrameEqual(t, got, pframe)

	// A zero timestamp round-trips as a zero time.
	noTimestamp := transport.MediaFrame{Track: transport.MediaTrackAudio, FrameID: 43, Codec: "pyrowave", Data: []byte{0x01}}
	if err := clientMedia.SendFrame(ctx, noTimestamp); err != nil {
		t.Fatalf("SendFrame(no timestamp): %v", err)
	}
	got, err = serverMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame(no timestamp): %v", err)
	}
	if !got.Timestamp.IsZero() {
		t.Fatalf("zero timestamp became %s", got.Timestamp)
	}

	oversize := transport.MediaFrame{
		Track: transport.MediaTrackVideo,
		Codec: "h264",
		Data:  make([]byte, mediaMaxFrameBytes+1),
	}
	if err := clientMedia.SendFrame(ctx, oversize); !errors.Is(err, transport.ErrFrameTooLarge) {
		t.Fatalf("oversized SendFrame = %v, want ErrFrameTooLarge", err)
	}
}

func TestMediaSessionFeedbackIsObservable(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, mediaMaxMessageBytes)
	serverMedia := newMediaSession(serverChannel, mediaMaxMessageBytes)
	defer clientMedia.Close()
	defer serverMedia.Close()

	ctx := context.Background()
	backpressure := make(chan bool, 8)
	targets := make(chan int64, 8)
	keyframeEvents := make(chan struct{}, 8)
	clientMedia.OnBackpressure(func(congested bool) { backpressure <- congested })
	clientMedia.OnTargetBitrate(func(bps int64) { targets <- bps })
	clientMedia.OnKeyframeRequest(func() { keyframeEvents <- struct{}{} })

	clientMedia.EmitBackpressure(true)
	expectBool(t, backpressure, true)
	clientMedia.EmitBackpressure(false)
	expectBool(t, backpressure, false)

	clientMedia.EmitTargetBitrate(750_000)
	expectInt64(t, targets, 750_000)
	if got := clientMedia.Stats().TargetBitrateBPS; got != 750_000 {
		t.Fatalf("TargetBitrateBPS after EmitTargetBitrate = %d", got)
	}

	// Target-bitrate feedback travels over the media channel to the peer.
	serverMedia.SetBitrate(1_500_000)
	expectInt64(t, targets, 1_500_000)
	if got := serverMedia.Stats().TargetBitrateBPS; got != 1_500_000 {
		t.Fatalf("server TargetBitrateBPS = %d", got)
	}
	if got := clientMedia.Stats().TargetBitrateBPS; got != 1_500_000 {
		t.Fatalf("peer TargetBitrateBPS = %d", got)
	}

	before := clientMedia.KeyframeRequestCount()
	serverMedia.RequestKeyframe()
	if got := clientMedia.KeyframeRequestCount(); got != before+1 {
		t.Fatalf("keyframe request count = %d, want %d", got, before+1)
	}
	select {
	case <-keyframeEvents:
	case <-time.After(time.Second):
		t.Fatal("OnKeyframeRequest callback was not invoked")
	}
	before = serverMedia.KeyframeRequestCount()
	clientMedia.RequestKeyframe()
	if got := serverMedia.KeyframeRequestCount(); got != before+1 {
		t.Fatalf("reverse keyframe request count = %d, want %d", got, before+1)
	}

	// BufferedAmount drives the backpressure callback in both directions.
	frame := transport.MediaFrame{Track: transport.MediaTrackVideo, FrameID: 1, Codec: "h264", Data: []byte{1}}
	clientChannel.setBufferedAmount(mediaBackpressureHigh + 1)
	if err := clientMedia.SendFrame(ctx, frame); err != nil {
		t.Fatalf("SendFrame(congested): %v", err)
	}
	expectBool(t, backpressure, true)
	clientChannel.setBufferedAmount(0)
	if err := clientMedia.SendFrame(ctx, frame); err != nil {
		t.Fatalf("SendFrame(drained): %v", err)
	}
	expectBool(t, backpressure, false)
}

func TestMediaSessionCloseUnblocksRecv(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, mediaMaxMessageBytes)
	serverMedia := newMediaSession(serverChannel, mediaMaxMessageBytes)
	defer clientMedia.Close()

	recvErr := make(chan error, 1)
	go func() {
		_, err := serverMedia.RecvFrame(context.Background())
		recvErr <- err
	}()
	select {
	case err := <-recvErr:
		t.Fatalf("RecvFrame returned before close: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	if err := serverMedia.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case err := <-recvErr:
		if !errors.Is(err, transport.ErrStreamClosed) {
			t.Fatalf("RecvFrame after Close = %v, want ErrStreamClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not unblock RecvFrame")
	}
	frame := transport.MediaFrame{Track: transport.MediaTrackVideo, Codec: "h264", Data: []byte{1}}
	if err := serverMedia.SendFrame(context.Background(), frame); !errors.Is(err, transport.ErrStreamClosed) {
		t.Fatalf("SendFrame after Close = %v, want ErrStreamClosed", err)
	}
}

func TestSessionAndMediaFilesStayTransportNeutral(t *testing.T) {
	allowedTransport := "github.com/anytty/anytty/shared/transport"
	for _, name := range []string{"session.go", "media.go", "media_v2.go", "media_queue.go"} {
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imported := range parsed.Imports {
			path := strings.Trim(imported.Path.Value, `"`)
			if path == allowedTransport || strings.HasPrefix(path, allowedTransport+"/") {
				continue
			}
			if strings.HasPrefix(path, "github.com/anytty/anytty/proto/") ||
				strings.HasPrefix(path, "github.com/pion/") ||
				strings.HasPrefix(path, "anytty-cloud") {
				t.Errorf("%s imports forbidden namespace %s", name, path)
				continue
			}
			first := strings.SplitN(path, "/", 2)[0]
			if !strings.Contains(first, ".") {
				continue // standard library
			}
			t.Errorf("%s imports non-neutral package %s", name, path)
		}
	}
}

func assertMediaFrameEqual(t *testing.T, got, want transport.MediaFrame) {
	t.Helper()
	if got.Track != want.Track || got.FrameID != want.FrameID || got.Codec != want.Codec ||
		got.IsKeyframe != want.IsKeyframe || got.Flags != want.Flags {
		t.Fatalf("media frame metadata = %+v, want %+v", got, want)
	}
	if !got.Timestamp.Equal(want.Timestamp) {
		t.Fatalf("media timestamp = %s, want %s", got.Timestamp, want.Timestamp)
	}
	if !bytes.Equal(got.Data, want.Data) {
		t.Fatalf("media data length = %d, want %d", len(got.Data), len(want.Data))
	}
}

func expectBool(t *testing.T, values <-chan bool, want bool) {
	t.Helper()
	select {
	case got := <-values:
		if got != want {
			t.Fatalf("backpressure callback = %t, want %t", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("backpressure callback was not invoked with %t", want)
	}
}

func expectInt64(t *testing.T, values <-chan int64, want int64) {
	t.Helper()
	select {
	case got := <-values:
		if got != want {
			t.Fatalf("value = %d, want %d", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("value %d was not observed", want)
	}
}
