package unix_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

func newUnixPair(t *testing.T) (transport.Session, transport.Session, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, server, cleanup, err := (unixFactory{}).NewPair(ctx)
	if err != nil {
		t.Fatalf("NewPair: %v", err)
	}
	return client, server, cleanup
}

func TestSessionCapabilitiesAndBinding(t *testing.T) {
	client, server, cleanup := newUnixPair(t)
	defer cleanup()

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
		if caps.TransportKind != "unix" {
			t.Errorf("%s TransportKind = %q", name, caps.TransportKind)
		}
		binding, err := session.PeerBinding()
		if err != nil {
			t.Fatalf("%s PeerBinding: %v", name, err)
		}
		if err := binding.Validate(); err != nil {
			t.Errorf("%s PeerBinding invalid: %v", name, err)
		}
		if binding.Kind != transport.ChannelBindingLocalUnix {
			t.Errorf("%s binding kind = %q", name, binding.Kind)
		}
		if session.CloseReason() != transport.CloseReasonUnspecified {
			t.Errorf("%s open CloseReason = %s", name, session.CloseReason())
		}
		if session.Stats().Transport != "unix" {
			t.Errorf("%s Stats.Transport = %q", name, session.Stats().Transport)
		}
	}

	clientBinding, _ := client.PeerBinding()
	serverBinding, _ := server.PeerBinding()
	if clientBinding != serverBinding {
		t.Fatal("both ends of one unix socket must derive the same binding")
	}
}

func TestSessionBindingVariesWithSocketPath(t *testing.T) {
	firstClient, _, firstCleanup := newUnixPair(t)
	defer firstCleanup()
	secondClient, _, secondCleanup := newUnixPair(t)
	defer secondCleanup()

	first, _ := firstClient.PeerBinding()
	second, _ := secondClient.PeerBinding()
	if first.Hash == second.Hash {
		t.Fatal("different socket paths produced the same binding hash")
	}
}

func TestSessionMediaUnsupported(t *testing.T) {
	client, server, cleanup := newUnixPair(t)
	defer cleanup()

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
