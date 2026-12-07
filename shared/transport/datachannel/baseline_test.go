package datachannel

// Phase 0B baseline: these tests freeze the raw legacy Transport behavior that
// the transport refactor must preserve before Phase 1 introduces Session. They
// intentionally do not construct or depend on transport.Session.

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"
)

func TestBaselineOpaquePayloadMessageBoundaries(t *testing.T) {
	clientChannel, serverChannel := newFakeChannelPair()
	client := New(clientChannel)
	server := New(serverChannel)
	defer client.Close()
	defer server.Close()

	frames := [][]byte{
		{0x00, 0x00, 0x01, 0x65, 0x00, 0xff, 0xfe},
		{},
		bytes.Repeat([]byte{0x00, 0x00, 0x01, 0x02, 0x7f}, 8<<10),
		[]byte(`{"type":"input","payload":"00 00 01 65"}`),
	}
	for index, frame := range frames {
		if err := client.Send(frame); err != nil {
			t.Fatalf("send frame %d: %v", index, err)
		}
	}
	for index, want := range frames {
		got, err := server.Recv()
		if err != nil {
			t.Fatalf("recv frame %d: %v", index, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("frame %d boundary changed: got %d bytes want %d", index, len(got), len(want))
		}
	}
	if got := receiveQueuedBytes(server); got != 0 {
		t.Fatalf("server retained %d bytes after reading every frame", got)
	}
}

func TestBaselineSendRecvAfterPeerCloseAndLocalClose(t *testing.T) {
	t.Run("peer close", func(t *testing.T) {
		clientChannel, serverChannel := newFakeChannelPair()
		client := New(clientChannel)
		server := New(serverChannel)
		if err := client.Close(); err != nil {
			t.Fatalf("close client: %v", err)
		}

		if _, err := server.Recv(); !errors.Is(err, io.EOF) {
			t.Fatalf("server Recv after peer close = %v, want EOF", err)
		}
		if err := server.Send([]byte("after-close")); !errors.Is(err, io.EOF) {
			t.Fatalf("server Send after peer close = %v, want EOF", err)
		}
		select {
		case <-server.Done():
		default:
			t.Fatal("peer close did not close server Done")
		}
		if _, err := client.Recv(); !errors.Is(err, io.EOF) {
			t.Fatalf("closed client Recv = %v, want EOF", err)
		}
		if err := client.Send([]byte("after-local-close")); !errors.Is(err, io.EOF) {
			t.Fatalf("closed client Send = %v, want EOF", err)
		}
	})

	t.Run("local close", func(t *testing.T) {
		clientChannel, serverChannel := newFakeChannelPair()
		client := New(clientChannel)
		server := New(serverChannel)
		if err := server.Close(); err != nil {
			t.Fatalf("close server: %v", err)
		}

		if _, err := server.Recv(); !errors.Is(err, io.EOF) {
			t.Fatalf("local closed Recv = %v, want EOF", err)
		}
		if err := server.Send([]byte("after-local-close")); !errors.Is(err, io.EOF) {
			t.Fatalf("local closed Send = %v, want EOF", err)
		}
		select {
		case <-server.Done():
		default:
			t.Fatal("local close did not close Done")
		}
		select {
		case <-client.Done():
		case <-time.After(time.Second):
			t.Fatal("local close did not terminate the peer transport")
		}
	})
}

func TestBaselinePriorityWatermarksAndMediaYields(t *testing.T) {
	// Phase 0 freezes the current thresholds. Any Phase 1+ change must be an
	// explicit baseline update, not an accidental drift.
	if defaultSendBufferLow != 8*1024 ||
		mediaSendBufferHigh != 16*1024 ||
		bulkSendBufferHigh != 24*1024 ||
		defaultSendBufferHigh != 48*1024 {
		t.Fatalf(
			"priority watermarks changed: low=%d media=%d bulk=%d normal=%d",
			defaultSendBufferLow,
			mediaSendBufferHigh,
			bulkSendBufferHigh,
			defaultSendBufferHigh,
		)
	}
	if !(defaultSendBufferLow < mediaSendBufferHigh &&
		mediaSendBufferHigh < bulkSendBufferHigh &&
		bulkSendBufferHigh < defaultSendBufferHigh) {
		t.Fatalf(
			"priority watermarks are not ordered low < media < bulk < normal: %d %d %d %d",
			defaultSendBufferLow,
			mediaSendBufferHigh,
			bulkSendBufferHigh,
			defaultSendBufferHigh,
		)
	}

	clientChannel, serverChannel := newFakeChannelPair()
	// Above the media watermark, below the bulk and normal watermarks.
	clientChannel.setBufferedAmount(uint64(mediaSendBufferHigh) + 1)
	transport := New(clientChannel)
	peer := New(serverChannel)
	defer transport.Close()
	defer peer.Close()
	transport.drainTimeout = 10 * time.Millisecond

	if err := transport.SendWithPriority([]byte("media"), PriorityMedia); !errors.Is(err, ErrBackpressure) {
		t.Fatalf("media send error = %v, want ErrBackpressure", err)
	}
	if err := transport.SendWithPriority([]byte("file"), PriorityBulk); err != nil {
		t.Fatalf("bulk send below its watermark: %v", err)
	}
	if err := transport.SendWithPriority([]byte("screen"), PriorityNormal); err != nil {
		t.Fatalf("normal send below its watermark: %v", err)
	}
	// Backpressure is a retryable congestion signal, not a transport failure.
	select {
	case <-transport.Done():
		t.Fatal("media backpressure closed the transport")
	default:
	}
}
