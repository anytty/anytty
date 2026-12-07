package streammux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

const testTimeout = 5 * time.Second

func newTestMuxPair(t *testing.T, cfg Config) (*Mux, *Mux, *rawPipe, *rawPipe) {
	t.Helper()
	clientRaw, serverRaw := newRawPipePair()
	clientCfg := cfg
	clientCfg.IDSpace = IDSpaceLow
	serverCfg := cfg
	serverCfg.IDSpace = IDSpaceHigh

	client, err := New(clientRaw, clientCfg)
	if err != nil {
		t.Fatalf("new client mux: %v", err)
	}
	server, err := New(serverRaw, serverCfg)
	if err != nil {
		_ = client.Close()
		t.Fatalf("new server mux: %v", err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		_ = clientRaw.Close()
		_ = serverRaw.Close()
	})
	return client, server, clientRaw, serverRaw
}

func testContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), testTimeout)
}

func openTestStreamPair(t *testing.T, client, server *Mux, spec transport.StreamSpec) (*Stream, *Stream) {
	t.Helper()
	ctx, cancel := testContext(t)
	defer cancel()
	clientStream, err := client.OpenStream(ctx, spec)
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("AcceptStream: %v", err)
	}
	local, ok := clientStream.(*Stream)
	if !ok {
		t.Fatalf("OpenStream returned %T", clientStream)
	}
	peer, ok := serverStream.(*Stream)
	if !ok {
		t.Fatalf("AcceptStream returned %T", serverStream)
	}
	return local, peer
}

func waitFor(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition was not met before the timeout")
}

func waitStreamOverflow(t *testing.T, stream *Stream) {
	t.Helper()
	waitFor(t, func() bool {
		stream.mu.Lock()
		defer stream.mu.Unlock()
		return errors.Is(stream.resetErr, ErrStreamOverflow)
	})
}

func waitMuxDone(t *testing.T, mux *Mux) {
	t.Helper()
	select {
	case <-mux.Done():
	case <-time.After(testTimeout):
		t.Fatal("mux Done did not close")
	}
}

func TestMuxOpenAcceptSpecRoundTrip(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	ctx, cancel := testContext(t)
	defer cancel()

	spec := transport.StreamSpec{
		StreamID:     "round-trip",
		ResourceKind: "terminal",
		OpaqueToken:  []byte{0x00, 0x01, 0xff},
		Priority:     7,
		Metadata:     map[string]string{"mode": "pty"},
	}
	clientStream, err := client.OpenStream(ctx, spec)
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("AcceptStream: %v", err)
	}
	for name, got := range map[string]transport.StreamSpec{
		"client": clientStream.Spec(),
		"server": serverStream.Spec(),
	} {
		if got.StreamID != spec.StreamID || got.ResourceKind != spec.ResourceKind {
			t.Fatalf("%s spec = %+v", name, got)
		}
		if !bytes.Equal(got.OpaqueToken, spec.OpaqueToken) || got.Priority != spec.Priority {
			t.Fatalf("%s spec = %+v", name, got)
		}
		if got.Metadata["mode"] != "pty" {
			t.Fatalf("%s metadata = %v", name, got.Metadata)
		}
	}

	// Spec is an immutable snapshot even after the caller mutates its input.
	spec.Metadata["mode"] = "mutated"
	spec.OpaqueToken[0] = 0xaa
	if got := clientStream.Spec(); got.Metadata["mode"] != "pty" || got.OpaqueToken[0] != 0x00 {
		t.Fatalf("client spec changed: %+v", got)
	}
	if got := serverStream.Spec(); got.Metadata["mode"] != "pty" || got.OpaqueToken[0] != 0x00 {
		t.Fatalf("server spec changed: %+v", got)
	}

	payloads := [][]byte{[]byte("hello"), {0x00, 0xff}, bytes.Repeat([]byte{0x42}, 64<<10)}
	for _, payload := range payloads {
		if err := clientStream.Send(ctx, payload); err != nil {
			t.Fatalf("Send: %v", err)
		}
		got, err := serverStream.Recv(ctx)
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("Recv payload mismatch")
		}
	}
}

func TestMuxMultiStreamIsolationAndBidirectionalOpen(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	ctx, cancel := testContext(t)
	defer cancel()

	const count = 3
	clientStreams := make([]*Stream, count)
	serverStreams := make([]*Stream, count)
	for index := 0; index < count; index++ {
		local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{
			StreamID:     fmt.Sprintf("client-%d", index),
			ResourceKind: "files",
			Priority:     index,
		})
		clientStreams[index] = local
		serverStreams[index] = peer
	}

	for round := 0; round < 2; round++ {
		for index, stream := range clientStreams {
			payload := []byte(fmt.Sprintf("client-%d-%d", index, round))
			if err := stream.Send(ctx, payload); err != nil {
				t.Fatalf("stream %d Send: %v", index, err)
			}
		}
	}
	for index, stream := range serverStreams {
		for round := 0; round < 2; round++ {
			got, err := stream.Recv(ctx)
			if err != nil {
				t.Fatalf("stream %d Recv: %v", index, err)
			}
			want := []byte(fmt.Sprintf("client-%d-%d", index, round))
			if !bytes.Equal(got, want) {
				t.Fatalf("stream %d got %q, want %q", index, got, want)
			}
		}
	}

	// The peer opens a stream while local low-space streams are still live; the
	// partitioned ID spaces must keep it distinct from stream IDs 1..3.
	reverse, reversePeer := openTestStreamPair(t, server, client, transport.StreamSpec{
		StreamID:     "server-initiated",
		ResourceKind: "browser",
	})
	if reverse.id != highIDFirst {
		t.Fatalf("server stream id = %#x, want %#x", reverse.id, highIDFirst)
	}
	if err := reverse.Send(ctx, []byte("reverse")); err != nil {
		t.Fatalf("reverse Send: %v", err)
	}
	got, err := reversePeer.Recv(ctx)
	if err != nil {
		t.Fatalf("reverse Recv: %v", err)
	}
	if !bytes.Equal(got, []byte("reverse")) {
		t.Fatalf("reverse payload = %q", got)
	}
}

func TestMuxCloseWriteDrainsAndKeepsReverseDirection(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "half-close",
		ResourceKind: "browser",
	})
	ctx, cancel := testContext(t)
	defer cancel()

	for _, payload := range [][]byte{[]byte("first"), []byte("second")} {
		if err := local.Send(ctx, payload); err != nil {
			t.Fatalf("Send before CloseWrite: %v", err)
		}
	}
	if err := local.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}
	if err := local.Send(ctx, []byte("after")); err == nil {
		t.Fatal("Send after CloseWrite succeeded")
	}
	for _, want := range [][]byte{[]byte("first"), []byte("second")} {
		got, err := peer.Recv(ctx)
		if err != nil {
			t.Fatalf("Recv before EOF: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	for repeat := 0; repeat < 2; repeat++ {
		if _, err := peer.Recv(ctx); !errors.Is(err, io.EOF) {
			t.Fatalf("Recv after CloseWrite = %v, want EOF", err)
		}
	}

	if err := peer.Send(ctx, []byte("reverse")); err != nil {
		t.Fatalf("reverse Send: %v", err)
	}
	got, err := local.Recv(ctx)
	if err != nil {
		t.Fatalf("reverse Recv: %v", err)
	}
	if !bytes.Equal(got, []byte("reverse")) {
		t.Fatalf("reverse payload = %q", got)
	}
	if err := peer.CloseWrite(); err != nil {
		t.Fatalf("reverse CloseWrite: %v", err)
	}
	if _, err := local.Recv(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("reverse Recv after CloseWrite = %v, want EOF", err)
	}
}

func TestMuxResetIsNotEOFAndSiblingSurvives(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	resetStream, peerResetStream := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID: "reset",
	})
	surviving, peerSurviving := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID: "survivor",
	})
	ctx, cancel := testContext(t)
	defer cancel()

	if err := resetStream.Reset(errors.New("test abort")); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	for repeat := 0; repeat < 2; repeat++ {
		data, err := peerResetStream.Recv(ctx)
		if data != nil {
			t.Fatalf("Recv after Reset returned data %x", data)
		}
		if errors.Is(err, io.EOF) {
			t.Fatal("Reset looked like a normal EOF")
		}
		if !errors.Is(err, transport.ErrStreamReset) {
			t.Fatalf("Recv after Reset = %v, want ErrStreamReset", err)
		}
	}

	if err := surviving.Send(ctx, []byte("still-open")); err != nil {
		t.Fatalf("sibling Send: %v", err)
	}
	got, err := peerSurviving.Recv(ctx)
	if err != nil {
		t.Fatalf("sibling Recv: %v", err)
	}
	if !bytes.Equal(got, []byte("still-open")) {
		t.Fatalf("sibling payload = %q", got)
	}
	select {
	case <-client.Done():
		t.Fatal("Reset closed the session")
	default:
	}
}

func TestMuxSessionCloseCarriesReasonAndPreservesQueuedFrames(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID: "peer-close",
	})
	ctx, cancel := testContext(t)
	defer cancel()

	for _, payload := range [][]byte{[]byte("last-1"), []byte("last-2")} {
		if err := local.Send(ctx, payload); err != nil {
			t.Fatalf("Send before close: %v", err)
		}
	}
	if err := client.CloseWithReason(transport.CloseReasonAuthRevoked); err != nil {
		t.Fatalf("CloseWithReason: %v", err)
	}
	waitMuxDone(t, client)
	waitMuxDone(t, server)

	for _, want := range [][]byte{[]byte("last-1"), []byte("last-2")} {
		got, err := peer.Recv(ctx)
		if err != nil {
			t.Fatalf("Recv queued frame: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if _, err := peer.Recv(ctx); !errors.Is(err, transport.ErrSessionClosed) {
		t.Fatalf("Recv after close = %v, want ErrSessionClosed", err)
	}
	if err := peer.Send(ctx, []byte("after-close")); !errors.Is(err, transport.ErrSessionClosed) {
		t.Fatalf("Send after close = %v, want ErrSessionClosed", err)
	}

	if got := client.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("local CloseReason = %s", got)
	}
	if got := server.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("peer CloseReason = %s", got)
	}

	if err := client.CloseWithReason(transport.CloseReasonNormal); err != nil {
		t.Fatalf("second CloseWithReason: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close after CloseWithReason: %v", err)
	}
	if got := client.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("reason changed after repeated close: %s", got)
	}
}

func TestMuxPeerVanishKeepsUnspecifiedReason(t *testing.T) {
	client, server, clientRaw, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	openTestStreamPair(t, client, server, transport.StreamSpec{StreamID: "vanish"})

	if err := clientRaw.Close(); err != nil {
		t.Fatalf("raw close: %v", err)
	}
	waitMuxDone(t, server)
	waitMuxDone(t, client)
	if got := server.CloseReason(); got != transport.CloseReasonUnspecified {
		t.Fatalf("peer vanish reason = %s, want unspecified", got)
	}
}

func TestMuxContextCancellation(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := client.OpenStream(canceled, transport.StreamSpec{StreamID: "canceled"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenStream canceled = %v", err)
	}
	if _, err := server.AcceptStream(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("AcceptStream canceled = %v", err)
	}

	ctx, stop := testContext(t)
	defer stop()
	local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{StreamID: "live"})

	if _, err := peer.Recv(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("Recv canceled = %v", err)
	}
	if err := local.Send(canceled, []byte("canceled")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Send canceled = %v", err)
	}

	// A canceled Accept must not consume a stream opened afterwards.
	clientStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "after-cancel"})
	if err != nil {
		t.Fatalf("OpenStream after canceled accept: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("AcceptStream after canceled accept: %v", err)
	}
	if got := serverStream.Spec().StreamID; got != "after-cancel" {
		t.Fatalf("accepted stream = %q", got)
	}
	_ = local
	_ = clientStream
}

func TestMuxBoundedReceiveQueueResetsSlowResource(t *testing.T) {
	t.Run("item-bound", func(t *testing.T) {
		client, server, _, _ := newTestMuxPair(t, Config{
			MaxFrameBytes:    64,
			StreamQueueItems: 2,
			StreamQueueBytes: 1024,
		})
		local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{
			StreamID:     "items",
			ResourceKind: "terminal",
		})
		ctx, cancel := testContext(t)
		defer cancel()

		// Two frames fit the item limit; the third retires the stream without
		// blocking the raw reader.
		for index := 0; index < 3; index++ {
			if err := local.Send(ctx, []byte{byte(index)}); err != nil {
				t.Fatalf("Send(%d): %v", index, err)
			}
		}
		waitStreamOverflow(t, peer)
		if _, err := peer.Recv(ctx); !errors.Is(err, ErrStreamOverflow) {
			t.Fatalf("Recv after overflow = %v, want ErrStreamOverflow", err)
		}
		select {
		case <-client.Done():
			t.Fatal("stream overflow terminated the session")
		default:
		}
	})

	t.Run("byte-bound", func(t *testing.T) {
		client, server, _, _ := newTestMuxPair(t, Config{
			MaxFrameBytes:    8,
			StreamQueueItems: 16,
			StreamQueueBytes: 8,
		})
		local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{
			StreamID:     "bytes",
			ResourceKind: "terminal",
		})
		ctx, cancel := testContext(t)
		defer cancel()

		payload := bytes.Repeat([]byte{0x01}, 8)
		for index := 0; index < 2; index++ {
			if err := local.Send(ctx, payload); err != nil {
				t.Fatalf("Send(%d): %v", index, err)
			}
		}
		waitStreamOverflow(t, peer)
		if _, err := peer.Recv(ctx); !errors.Is(err, ErrStreamOverflow) {
			t.Fatalf("Recv after byte overflow = %v, want ErrStreamOverflow", err)
		}
	})
}

func TestMuxOverflowedStreamDoesNotBlockSibling(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{
		MaxFrameBytes:    64,
		StreamQueueItems: 1,
		StreamQueueBytes: 64,
	})
	blockedLocal, blockedPeer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "blocked",
		ResourceKind: "terminal",
	})
	otherLocal, otherPeer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "other",
		ResourceKind: "terminal",
	})
	ctx, cancel := testContext(t)
	defer cancel()

	// One frame fits; the next overflows and retires only the slow stream. A
	// later Send may already observe the peer's reset frame.
	for index := 0; index < 3; index++ {
		if err := blockedLocal.Send(ctx, []byte{byte(index)}); err != nil {
			if errors.Is(err, transport.ErrStreamReset) {
				break
			}
			t.Fatalf("blocked Send(%d): %v", index, err)
		}
	}
	if err := otherLocal.Send(ctx, []byte("other")); err != nil {
		t.Fatalf("other Send: %v", err)
	}
	waitStreamOverflow(t, blockedPeer)
	if _, err := blockedPeer.Recv(ctx); !errors.Is(err, ErrStreamOverflow) {
		t.Fatalf("blocked Recv = %v, want ErrStreamOverflow", err)
	}
	if err := blockedPeer.Close(); err != nil {
		t.Fatalf("blocked Close: %v", err)
	}
	got, err := otherPeer.Recv(ctx)
	if err != nil {
		t.Fatalf("other Recv: %v", err)
	}
	if !bytes.Equal(got, []byte("other")) {
		t.Fatalf("other Recv = %q", got)
	}
	select {
	case <-server.Done():
		t.Fatal("slow stream overflow terminated the session")
	default:
	}
}

func TestMuxFrameSizeLimit(t *testing.T) {
	client, server, clientRaw, _ := newTestMuxPair(t, Config{MaxFrameBytes: 16})
	local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{StreamID: "limit"})
	ctx, cancel := testContext(t)
	defer cancel()

	maxPayload := bytes.Repeat([]byte{0x11}, 16)
	if err := local.Send(ctx, maxPayload); err != nil {
		t.Fatalf("Send at limit: %v", err)
	}
	got, err := peer.Recv(ctx)
	if err != nil {
		t.Fatalf("Recv at limit: %v", err)
	}
	if !bytes.Equal(got, maxPayload) {
		t.Fatal("payload at limit was corrupted")
	}
	if err := local.Send(ctx, make([]byte, 17)); !errors.Is(err, transport.ErrFrameTooLarge) {
		t.Fatalf("oversized Send = %v, want ErrFrameTooLarge", err)
	}

	// An inbound frame above the configured limit is a protocol error and
	// terminates the session rather than growing memory without bound.
	if err := clientRaw.Send(encodeDataFrame(local.id, make([]byte, 17))); err != nil {
		t.Fatalf("raw oversized send: %v", err)
	}
	waitMuxDone(t, server)
	waitMuxDone(t, client)
}

func TestMuxRejectsPeerIDInLocalSpace(t *testing.T) {
	clientRaw, serverRaw := newRawPipePair()
	client, err := New(clientRaw, Config{MaxFrameBytes: 1024, IDSpace: IDSpaceLow})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	server, err := New(serverRaw, Config{MaxFrameBytes: 1024, IDSpace: IDSpaceLow})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	defer client.Close()
	defer server.Close()

	ctx, cancel := testContext(t)
	defer cancel()
	if _, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "misconfigured"}); err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	waitMuxDone(t, server)
	waitMuxDone(t, client)
}

func TestMuxOpenIDExhaustion(t *testing.T) {
	mux := &Mux{
		cfg:    Config{IDSpace: IDSpaceLow},
		nextID: lowIDLast,
	}
	id, ok := mux.allocIDLocked()
	if !ok || id != lowIDLast {
		t.Fatalf("last low id = %#x, %t", id, ok)
	}
	if _, ok := mux.allocIDLocked(); ok {
		t.Fatal("allocator returned an id after exhaustion")
	}
}
