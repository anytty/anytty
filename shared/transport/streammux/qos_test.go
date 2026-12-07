package streammux

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/anytty/anytty/shared/transport"
)

func TestMuxControlStreamReservedCapacity(t *testing.T) {
	cases := []struct {
		name string
		spec transport.StreamSpec
	}{
		{
			name: "resource-kind",
			spec: transport.StreamSpec{StreamID: "control-kind", ResourceKind: ControlResourceKind},
		},
		{
			name: "priority",
			spec: transport.StreamSpec{StreamID: "control-priority", Priority: PriorityControl},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			client, server, _, _ := newTestMuxPair(t, Config{
				MaxFrameBytes:    64,
				StreamQueueItems: 1,
				StreamQueueBytes: 64,
			})
			local, peer := openTestStreamPair(t, client, server, testCase.spec)

			server.mu.Lock()
			recorded := server.control
			server.mu.Unlock()
			if recorded != peer {
				t.Fatal("mux did not record the peer control stream")
			}

			ctx, cancel := testContext(t)
			defer cancel()

			// The ordinary resource bound is one item. A control stream must use
			// its reserved capacity instead of resetting or blocking the reader.
			const frames = 8
			for index := 0; index < frames; index++ {
				if err := local.Send(ctx, []byte{byte(index)}); err != nil {
					t.Fatalf("control Send(%d): %v", index, err)
				}
			}
			for index := 0; index < frames; index++ {
				got, err := peer.Recv(ctx)
				if err != nil {
					t.Fatalf("control Recv(%d): %v", index, err)
				}
				if !bytes.Equal(got, []byte{byte(index)}) {
					t.Fatalf("control Recv(%d) = %x", index, got)
				}
			}
			select {
			case <-server.Done():
				t.Fatal("control stream burst terminated the session")
			default:
			}
		})
	}
}

func TestMuxSlowResourceDoesNotBlockControl(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{
		MaxFrameBytes:    64,
		StreamQueueItems: 1,
		StreamQueueBytes: 64,
	})
	controlLocal, controlPeer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: ControlResourceKind,
	})
	slowLocal, slowPeer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "slow",
		ResourceKind: "terminal",
	})
	siblingLocal, siblingPeer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "sibling",
		ResourceKind: "files",
	})
	ctx, cancel := testContext(t)
	defer cancel()

	// Flood the slow resource. The reader must retire it rather than wait for
	// the queue to drain. Later sends may already observe the peer reset.
	for index := 0; index < 8; index++ {
		if err := slowLocal.Send(ctx, bytes.Repeat([]byte{byte(index)}, 32)); err != nil {
			if errors.Is(err, transport.ErrStreamReset) || errors.Is(err, transport.ErrStreamClosed) {
				break
			}
			t.Fatalf("slow Send(%d): %v", index, err)
		}
	}

	// Control and the sibling are queued behind the flood on the raw pipe; if
	// the reader blocked on the full slow queue neither could arrive.
	if err := controlLocal.Send(ctx, []byte("control-alive")); err != nil {
		t.Fatalf("control Send after flood: %v", err)
	}
	if err := siblingLocal.Send(ctx, []byte("sibling-alive")); err != nil {
		t.Fatalf("sibling Send after flood: %v", err)
	}

	got, err := controlPeer.Recv(ctx)
	if err != nil {
		t.Fatalf("control Recv after flood: %v", err)
	}
	if !bytes.Equal(got, []byte("control-alive")) {
		t.Fatalf("control Recv = %q", got)
	}
	got, err = siblingPeer.Recv(ctx)
	if err != nil {
		t.Fatalf("sibling Recv after flood: %v", err)
	}
	if !bytes.Equal(got, []byte("sibling-alive")) {
		t.Fatalf("sibling Recv = %q", got)
	}
	waitStreamOverflow(t, slowPeer)
	if _, err := slowPeer.Recv(ctx); !errors.Is(err, ErrStreamOverflow) || !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("slow Recv = %v, want overflow reset", err)
	}
	select {
	case <-server.Done():
		t.Fatal("slow stream overflow terminated the session")
	default:
	}
}

func TestMuxDefaultQueuePreservesPhase1Burst(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{MaxFrameBytes: 1 << 20})
	local, peer := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "contract-burst",
		ResourceKind: "files",
	})
	ctx, cancel := testContext(t)
	defer cancel()

	payloads := make([][]byte, 0, defaultStreamQueueItems)
	payloads = append(payloads, bytes.Repeat([]byte{0x42}, 64<<10))
	for index := 1; index < defaultStreamQueueItems; index++ {
		payloads = append(payloads, []byte(fmt.Sprintf("frame-%02d", index)))
	}
	for index, payload := range payloads {
		if err := local.Send(ctx, payload); err != nil {
			t.Fatalf("default Send(%d): %v", index, err)
		}
	}
	for index, want := range payloads {
		got, err := peer.Recv(ctx)
		if err != nil {
			t.Fatalf("default Recv(%d): %v", index, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("default Recv(%d) length %d, want %d", index, len(got), len(want))
		}
	}
}

func TestMuxControlQueueOverflowTerminatesSession(t *testing.T) {
	client, server, _, _ := newTestMuxPair(t, Config{
		MaxFrameBytes:     64,
		StreamQueueItems:  1,
		StreamQueueBytes:  64,
		ControlQueueItems: 1,
		ControlQueueBytes: 64,
	})
	local, _ := openTestStreamPair(t, client, server, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: ControlResourceKind,
	})
	ctx, cancel := testContext(t)
	defer cancel()

	for index := 0; index < 3; index++ {
		if err := local.Send(ctx, []byte{byte(index)}); err != nil {
			break
		}
	}
	waitMuxDone(t, server)
	waitMuxDone(t, client)
}
