package memory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestSessionCapabilitiesAndBinding(t *testing.T) {
	client, server, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()
	defer server.Close()

	for name, session := range map[string]transport.Session{"client": client, "server": server} {
		caps := session.Capabilities()
		if !caps.ReliableStreams {
			t.Errorf("%s ReliableStreams = false", name)
		}
		if !caps.HalfClose {
			t.Errorf("%s HalfClose = false", name)
		}
		if caps.UnreliableMedia {
			t.Errorf("%s UnreliableMedia = true", name)
		}
		if caps.MaxFrameBytes <= 0 {
			t.Errorf("%s MaxFrameBytes = %d", name, caps.MaxFrameBytes)
		}
		if caps.TransportKind != "memory" {
			t.Errorf("%s TransportKind = %q", name, caps.TransportKind)
		}
		binding, err := session.PeerBinding()
		if err != nil {
			t.Fatalf("%s PeerBinding: %v", name, err)
		}
		if err := binding.Validate(); err != nil {
			t.Errorf("%s PeerBinding invalid: %v", name, err)
		}
		if session.CloseReason() != transport.CloseReasonUnspecified {
			t.Errorf("%s open CloseReason = %s", name, session.CloseReason())
		}
		if session.Stats().Transport != "memory" {
			t.Errorf("%s Stats.Transport = %q", name, session.Stats().Transport)
		}
	}

	clientBinding, _ := client.PeerBinding()
	serverBinding, _ := server.PeerBinding()
	if clientBinding != serverBinding {
		t.Fatal("memory pair binding is not deterministic")
	}
}

func TestSessionMediaUnsupported(t *testing.T) {
	client, server, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()
	defer server.Close()

	ctx := context.Background()
	spec := transport.MediaSpec{Track: transport.MediaTrackVideo, Codec: "h264"}
	for name, session := range map[string]transport.Session{"client": client, "server": server} {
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
		t.Errorf("OpenMedia canceled = %v, want context.Canceled", err)
	}
	if _, err := client.AcceptMedia(canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("AcceptMedia canceled = %v, want context.Canceled", err)
	}
}
