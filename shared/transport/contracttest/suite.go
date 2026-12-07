package contracttest

import (
	"bytes"
	"context"
	"maps"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

// Factory creates a connected client/server Session pair for one test.
// cleanup releases resources owned by the pair and must be safe to call after
// both sessions have been closed.
type Factory interface {
	NewPair(ctx context.Context) (client, server transport.Session, cleanup func(), err error)
}

// MediaFeedbackProbe is an optional capability implemented by a reference
// transport's MediaSession. It lets the suite drive feedback that a real
// adapter receives from its network. Production adapters that cannot produce
// deterministic feedback may omit it; the feedback case is then skipped.
type MediaFeedbackProbe interface {
	EmitBackpressure(congested bool)
	EmitTargetBitrate(bps int64)
	KeyframeRequestCount() uint64
}

// Run executes the transport contract suite against factory.
func Run(t *testing.T, factory Factory) {
	t.Helper()
	if factory == nil {
		t.Fatal("contracttest: factory is nil")
	}
	cases := []struct {
		name string
		run  func(*testing.T)
	}{
		{"CloseReason", testCloseReasonValues},
		{"ChannelBinding", testChannelBindingValues},
		{"Lifecycle", func(t *testing.T) { testLifecycle(t, factory) }},
		{"CloseWithReason", func(t *testing.T) { testCloseWithReason(t, factory) }},
		{"Close", func(t *testing.T) { testCloseNormal(t, factory) }},
		{"StreamRoundTrip", func(t *testing.T) { testStreamRoundTrip(t, factory) }},
		{"StreamMultiIsolation", func(t *testing.T) { testStreamMultiIsolation(t, factory) }},
		{"StreamLargeFrame", func(t *testing.T) { testStreamLargeFrame(t, factory) }},
		{"StreamCloseWrite", func(t *testing.T) { testStreamCloseWrite(t, factory) }},
		{"StreamReset", func(t *testing.T) { testStreamReset(t, factory) }},
		{"StreamContextCancel", func(t *testing.T) { testStreamContextCancel(t, factory) }},
		{"StreamPeerClose", func(t *testing.T) { testStreamPeerClose(t, factory) }},
		{"MediaCompleteFrame", func(t *testing.T) { testMediaCompleteFrame(t, factory) }},
		{"MediaFeedback", func(t *testing.T) { testMediaFeedback(t, factory) }},
		{"MediaStats", func(t *testing.T) { testMediaStats(t, factory) }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, testCase.run)
	}
}

const (
	opTimeout      = 5 * time.Second
	largeFrameCap  = 16 << 20
	callbackBuffer = 4
)

func newPair(t *testing.T, factory Factory) (transport.Session, transport.Session) {
	t.Helper()
	client, server, cleanup, err := factory.NewPair(context.Background())
	if err != nil {
		t.Fatalf("contracttest: new pair: %v", err)
	}
	if client == nil || server == nil {
		t.Fatal("contracttest: factory returned a nil session")
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		if cleanup != nil {
			cleanup()
		}
	})
	return client, server
}

func opContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), opTimeout)
}

func requireReliable(t *testing.T, sessions ...transport.Session) {
	t.Helper()
	for _, session := range sessions {
		caps := session.Capabilities()
		if !caps.ReliableStreams {
			t.Fatalf("contracttest: session %q does not advertise reliable streams", caps.TransportKind)
		}
		if caps.MaxFrameBytes <= 0 {
			t.Fatalf("contracttest: session %q has non-positive MaxFrameBytes", caps.TransportKind)
		}
	}
}

func requireMedia(t *testing.T, sessions ...transport.Session) {
	t.Helper()
	for _, session := range sessions {
		if !session.Capabilities().UnreliableMedia {
			t.Skipf("contracttest: session %q does not advertise media", session.Capabilities().TransportKind)
		}
	}
}

func requireOpen(t *testing.T, session transport.Session) {
	t.Helper()
	select {
	case <-session.Done():
		t.Fatal("contracttest: session is already closed")
	default:
	}
	if reason := session.CloseReason(); reason != transport.CloseReasonUnspecified {
		t.Fatalf("contracttest: open session CloseReason = %s, want unspecified", reason)
	}
}

func waitDone(t *testing.T, session transport.Session) {
	t.Helper()
	select {
	case <-session.Done():
	case <-time.After(opTimeout):
		t.Fatalf("contracttest: session Done did not close within %s", opTimeout)
	}
}

func eventually(t *testing.T, timeout time.Duration, check func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func cloneStreamSpec(spec transport.StreamSpec) transport.StreamSpec {
	clone := spec
	clone.OpaqueToken = append([]byte(nil), spec.OpaqueToken...)
	if spec.Metadata != nil {
		clone.Metadata = make(map[string]string, len(spec.Metadata))
		for key, value := range spec.Metadata {
			clone.Metadata[key] = value
		}
	}
	return clone
}

func assertSpecEqual(t *testing.T, got, want transport.StreamSpec) {
	t.Helper()
	if got.StreamID != want.StreamID {
		t.Errorf("contracttest: StreamID = %q, want %q", got.StreamID, want.StreamID)
	}
	if got.ResourceKind != want.ResourceKind {
		t.Errorf("contracttest: ResourceKind = %q, want %q", got.ResourceKind, want.ResourceKind)
	}
	if !bytes.Equal(got.OpaqueToken, want.OpaqueToken) {
		t.Errorf("contracttest: OpaqueToken = %x, want %x", got.OpaqueToken, want.OpaqueToken)
	}
	if got.Priority != want.Priority {
		t.Errorf("contracttest: Priority = %d, want %d", got.Priority, want.Priority)
	}
	if !maps.Equal(got.Metadata, want.Metadata) {
		t.Errorf("contracttest: Metadata = %v, want %v", got.Metadata, want.Metadata)
	}
}

func assertMediaFrameEqual(t *testing.T, got, want transport.MediaFrame) {
	t.Helper()
	if got.Track != want.Track {
		t.Errorf("contracttest: media Track = %d, want %d", got.Track, want.Track)
	}
	if got.FrameID != want.FrameID {
		t.Errorf("contracttest: media FrameID = %d, want %d", got.FrameID, want.FrameID)
	}
	if got.Codec != want.Codec {
		t.Errorf("contracttest: media Codec = %q, want %q", got.Codec, want.Codec)
	}
	if got.IsKeyframe != want.IsKeyframe {
		t.Errorf("contracttest: media IsKeyframe = %t, want %t", got.IsKeyframe, want.IsKeyframe)
	}
	if got.Flags != want.Flags {
		t.Errorf("contracttest: media Flags = %d, want %d", got.Flags, want.Flags)
	}
	if !got.Timestamp.Equal(want.Timestamp) {
		t.Errorf("contracttest: media Timestamp = %s, want %s", got.Timestamp, want.Timestamp)
	}
	if !bytes.Equal(got.Data, want.Data) {
		t.Errorf("contracttest: media Data length = %d, want %d", len(got.Data), len(want.Data))
	}
}
