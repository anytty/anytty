package contracttest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/anytty/anytty/shared/transport"
)

func testStreamRoundTrip(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	ctx, cancel := opContext(t)
	defer cancel()

	wantSpec := transport.StreamSpec{
		StreamID:     "stream-round-trip",
		ResourceKind: "terminal",
		OpaqueToken:  []byte{0x00, 0x01, 0xff, 0x10, 0x00},
		Priority:     7,
		Metadata:     map[string]string{"mode": "pty", "label": "round-trip"},
	}
	wantSnapshot := cloneStreamSpec(wantSpec)

	clientStream, err := client.OpenStream(ctx, wantSpec)
	if err != nil {
		t.Fatalf("contracttest: OpenStream: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream: %v", err)
	}

	assertSpecEqual(t, clientStream.Spec(), wantSnapshot)
	assertSpecEqual(t, serverStream.Spec(), wantSnapshot)

	// Spec is a read-only snapshot: mutating the caller's input after open must
	// not change either endpoint's view.
	wantSpec.Metadata["mode"] = "mutated"
	wantSpec.OpaqueToken[0] = 0xaa
	assertSpecEqual(t, clientStream.Spec(), wantSnapshot)
	assertSpecEqual(t, serverStream.Spec(), wantSnapshot)

	payloads := [][]byte{
		[]byte("hello"),
		{0x00, 0xff, 0x00, 0x01, 0xfe},
		bytes.Repeat([]byte{0x42}, 64*1024),
	}
	for _, payload := range payloads {
		if err := clientStream.Send(ctx, payload); err != nil {
			t.Fatalf("contracttest: client Send: %v", err)
		}
		got, err := serverStream.Recv(ctx)
		if err != nil {
			t.Fatalf("contracttest: server Recv: %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("contracttest: server received %x, want %x", got, payload)
		}
	}

	reply := []byte("reply")
	if err := serverStream.Send(ctx, reply); err != nil {
		t.Fatalf("contracttest: server Send: %v", err)
	}
	got, err := clientStream.Recv(ctx)
	if err != nil {
		t.Fatalf("contracttest: client Recv: %v", err)
	}
	if !bytes.Equal(got, reply) {
		t.Fatalf("contracttest: client received %q, want %q", got, reply)
	}
}

func testStreamMultiIsolation(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	ctx, cancel := opContext(t)
	defer cancel()

	const streamCount = 3
	clientStreams := make([]transport.MessageStream, streamCount)
	serverStreams := make([]transport.MessageStream, streamCount)
	for index := 0; index < streamCount; index++ {
		spec := transport.StreamSpec{
			StreamID:     fmt.Sprintf("stream-%d", index),
			ResourceKind: "files",
			OpaqueToken:  []byte{byte(index), 0xff},
			Priority:     index,
			Metadata:     map[string]string{"index": fmt.Sprintf("%d", index)},
		}
		clientStream, err := client.OpenStream(ctx, spec)
		if err != nil {
			t.Fatalf("contracttest: OpenStream(%d): %v", index, err)
		}
		serverStream, err := server.AcceptStream(ctx)
		if err != nil {
			t.Fatalf("contracttest: AcceptStream(%d): %v", index, err)
		}
		assertSpecEqual(t, serverStream.Spec(), spec)
		clientStreams[index] = clientStream
		serverStreams[index] = serverStream
	}

	// Interleave sends across streams; every stream must receive only its own
	// ordered payloads.
	for round := 0; round < 2; round++ {
		for index, stream := range clientStreams {
			payload := []byte(fmt.Sprintf("client-%d-%d", index, round))
			if err := stream.Send(ctx, payload); err != nil {
				t.Fatalf("contracttest: stream %d Send: %v", index, err)
			}
		}
	}
	for index, stream := range serverStreams {
		for round := 0; round < 2; round++ {
			got, err := stream.Recv(ctx)
			if err != nil {
				t.Fatalf("contracttest: stream %d Recv: %v", index, err)
			}
			want := []byte(fmt.Sprintf("client-%d-%d", index, round))
			if !bytes.Equal(got, want) {
				t.Fatalf("contracttest: stream %d received %q, want %q", index, got, want)
			}
		}
	}

	for index, stream := range serverStreams {
		payload := []byte(fmt.Sprintf("server-%d", index))
		if err := stream.Send(ctx, payload); err != nil {
			t.Fatalf("contracttest: stream %d reverse Send: %v", index, err)
		}
	}
	for index, stream := range clientStreams {
		got, err := stream.Recv(ctx)
		if err != nil {
			t.Fatalf("contracttest: stream %d reverse Recv: %v", index, err)
		}
		want := []byte(fmt.Sprintf("server-%d", index))
		if !bytes.Equal(got, want) {
			t.Fatalf("contracttest: stream %d received %q, want %q", index, got, want)
		}
	}

	reverseSpec := transport.StreamSpec{
		StreamID:     "server-initiated",
		ResourceKind: "browser",
		OpaqueToken:  []byte{0xde, 0xad, 0xbe, 0xef},
		Priority:     1,
		Metadata:     map[string]string{"method": "CONNECT"},
	}
	serverStream, err := server.OpenStream(ctx, reverseSpec)
	if err != nil {
		t.Fatalf("contracttest: server OpenStream: %v", err)
	}
	clientStream, err := client.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: client AcceptStream: %v", err)
	}
	assertSpecEqual(t, clientStream.Spec(), reverseSpec)
	if err := serverStream.Send(ctx, []byte("server-initiated")); err != nil {
		t.Fatalf("contracttest: server-initiated Send: %v", err)
	}
	got, err := clientStream.Recv(ctx)
	if err != nil {
		t.Fatalf("contracttest: server-initiated Recv: %v", err)
	}
	if !bytes.Equal(got, []byte("server-initiated")) {
		t.Fatalf("contracttest: server-initiated received %q", got)
	}
}

func testStreamLargeFrame(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	maxFrame := client.Capabilities().MaxFrameBytes
	if maxFrame > largeFrameCap {
		t.Skipf("contracttest: MaxFrameBytes %d is too large for the boundary test", maxFrame)
	}

	ctx, cancel := opContext(t)
	defer cancel()

	clientStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "large-frame", ResourceKind: "files"})
	if err != nil {
		t.Fatalf("contracttest: OpenStream: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream: %v", err)
	}

	payload := make([]byte, maxFrame)
	for index := range payload {
		payload[index] = byte(index)
	}
	if err := clientStream.Send(ctx, payload); err != nil {
		t.Fatalf("contracttest: Send at MaxFrameBytes: %v", err)
	}
	got, err := serverStream.Recv(ctx)
	if err != nil {
		t.Fatalf("contracttest: Recv at MaxFrameBytes: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("contracttest: MaxFrameBytes payload was corrupted")
	}

	oversize := make([]byte, maxFrame+1)
	if err := clientStream.Send(ctx, oversize); !errors.Is(err, transport.ErrFrameTooLarge) {
		t.Fatalf("contracttest: oversized Send error = %v, want ErrFrameTooLarge", err)
	}
}

func testStreamCloseWrite(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	ctx, cancel := opContext(t)
	defer cancel()

	clientStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "half-close", ResourceKind: "browser"})
	if err != nil {
		t.Fatalf("contracttest: OpenStream: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream: %v", err)
	}

	for _, payload := range [][]byte{[]byte("first"), []byte("second")} {
		if err := clientStream.Send(ctx, payload); err != nil {
			t.Fatalf("contracttest: Send before CloseWrite: %v", err)
		}
	}
	if err := clientStream.CloseWrite(); err != nil {
		t.Fatalf("contracttest: CloseWrite: %v", err)
	}
	if err := clientStream.Send(ctx, []byte("after-close-write")); err == nil {
		t.Fatal("contracttest: Send after CloseWrite succeeded")
	}

	for _, want := range [][]byte{[]byte("first"), []byte("second")} {
		got, err := serverStream.Recv(ctx)
		if err != nil {
			t.Fatalf("contracttest: Recv before EOF: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("contracttest: received %q, want %q", got, want)
		}
	}
	if _, err := serverStream.Recv(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("contracttest: Recv after CloseWrite = %v, want EOF", err)
	}
	if _, err := serverStream.Recv(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("contracttest: repeated Recv after CloseWrite = %v, want EOF", err)
	}

	// Half-close only ends one direction: the reverse direction stays usable.
	if err := serverStream.Send(ctx, []byte("reverse")); err != nil {
		t.Fatalf("contracttest: reverse Send after peer CloseWrite: %v", err)
	}
	got, err := clientStream.Recv(ctx)
	if err != nil {
		t.Fatalf("contracttest: reverse Recv after local CloseWrite: %v", err)
	}
	if !bytes.Equal(got, []byte("reverse")) {
		t.Fatalf("contracttest: reverse received %q", got)
	}
	if err := serverStream.CloseWrite(); err != nil {
		t.Fatalf("contracttest: reverse CloseWrite: %v", err)
	}
	if _, err := clientStream.Recv(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("contracttest: reverse Recv after CloseWrite = %v, want EOF", err)
	}
}

func testStreamReset(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	ctx, cancel := opContext(t)
	defer cancel()

	resetStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "reset", ResourceKind: "terminal"})
	if err != nil {
		t.Fatalf("contracttest: OpenStream(reset): %v", err)
	}
	peerResetStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream(reset): %v", err)
	}
	survivingStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "survivor", ResourceKind: "terminal"})
	if err != nil {
		t.Fatalf("contracttest: OpenStream(survivor): %v", err)
	}
	peerSurvivingStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream(survivor): %v", err)
	}

	if err := resetStream.Reset(errors.New("contracttest: abort")); err != nil {
		t.Fatalf("contracttest: Reset: %v", err)
	}
	data, err := peerResetStream.Recv(ctx)
	if data != nil {
		t.Fatalf("contracttest: Recv after Reset returned data %x", data)
	}
	if errors.Is(err, io.EOF) {
		t.Fatal("contracttest: Reset must not look like a normal EOF")
	}
	if !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("contracttest: Recv after Reset = %v, want ErrStreamReset", err)
	}
	if _, err := peerResetStream.Recv(ctx); !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("contracttest: repeated Recv after Reset = %v, want ErrStreamReset", err)
	}

	// Reset is stream-scoped: the session and sibling streams keep working.
	if err := survivingStream.Send(ctx, []byte("still-open")); err != nil {
		t.Fatalf("contracttest: sibling Send after Reset: %v", err)
	}
	got, err := peerSurvivingStream.Recv(ctx)
	if err != nil {
		t.Fatalf("contracttest: sibling Recv after Reset: %v", err)
	}
	if !bytes.Equal(got, []byte("still-open")) {
		t.Fatalf("contracttest: sibling received %q", got)
	}
	if err := peerSurvivingStream.Send(ctx, []byte("still-open-reply")); err != nil {
		t.Fatalf("contracttest: sibling reverse Send after Reset: %v", err)
	}
	reply, err := survivingStream.Recv(ctx)
	if err != nil {
		t.Fatalf("contracttest: sibling reverse Recv after Reset: %v", err)
	}
	if !bytes.Equal(reply, []byte("still-open-reply")) {
		t.Fatalf("contracttest: sibling reverse received %q", reply)
	}

	select {
	case <-client.Done():
		t.Fatal("contracttest: Reset closed the session")
	default:
	}
}

func testStreamContextCancel(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := client.OpenStream(canceled, transport.StreamSpec{StreamID: "canceled-open"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("contracttest: OpenStream with canceled context = %v, want context.Canceled", err)
	}
	if _, err := server.AcceptStream(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("contracttest: AcceptStream with canceled context = %v, want context.Canceled", err)
	}

	// A canceled Accept must not consume a stream opened afterwards.
	ctx, cancel := opContext(t)
	defer cancel()
	clientStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "after-cancel", ResourceKind: "terminal"})
	if err != nil {
		t.Fatalf("contracttest: OpenStream after canceled accept: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream after canceled accept: %v", err)
	}

	if _, err := serverStream.Recv(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("contracttest: Recv with canceled context = %v, want context.Canceled", err)
	}
	if err := clientStream.Send(canceled, []byte("canceled")); !errors.Is(err, context.Canceled) {
		t.Fatalf("contracttest: Send with canceled context = %v, want context.Canceled", err)
	}
}

func testStreamPeerClose(t *testing.T, factory Factory) {
	t.Helper()
	client, server := newPair(t, factory)
	requireReliable(t, client, server)

	ctx, cancel := opContext(t)
	defer cancel()

	clientStream, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "peer-close", ResourceKind: "terminal"})
	if err != nil {
		t.Fatalf("contracttest: OpenStream: %v", err)
	}
	serverStream, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptStream: %v", err)
	}

	payloads := [][]byte{[]byte("last-1"), []byte("last-2")}
	for _, payload := range payloads {
		if err := clientStream.Send(ctx, payload); err != nil {
			t.Fatalf("contracttest: Send before close: %v", err)
		}
	}
	if err := client.CloseWithReason(transport.CloseReasonNormal); err != nil {
		t.Fatalf("contracttest: CloseWithReason: %v", err)
	}
	waitDone(t, client)
	waitDone(t, server)

	for _, want := range payloads {
		got, err := serverStream.Recv(ctx)
		if err != nil {
			t.Fatalf("contracttest: Recv queued frame after peer close: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("contracttest: received %q, want %q", got, want)
		}
	}
	if _, err := serverStream.Recv(ctx); err == nil {
		t.Fatal("contracttest: Recv after peer close and drained queue succeeded")
	} else if !errors.Is(err, io.EOF) && !errors.Is(err, transport.ErrSessionClosed) {
		t.Fatalf("contracttest: Recv terminal error = %v, want EOF or ErrSessionClosed", err)
	}
	if err := serverStream.Send(ctx, []byte("after-close")); err == nil {
		t.Fatal("contracttest: Send after peer close succeeded")
	} else if !errors.Is(err, io.EOF) && !errors.Is(err, transport.ErrSessionClosed) {
		t.Fatalf("contracttest: Send after peer close = %v, want EOF or ErrSessionClosed", err)
	}
	if got := server.CloseReason(); got != transport.CloseReasonNormal {
		t.Fatalf("contracttest: peer CloseReason = %s, want normal", got)
	}
}
