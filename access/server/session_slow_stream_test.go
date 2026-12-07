package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

// captureSessionTracker captures the access *session published by ServeSession
// so the test can inject a deterministic slow resource without a provider or a
// second production test hook.
type captureSessionTracker struct {
	control chan sessions.SessionControl
}

func newCaptureSessionTracker() *captureSessionTracker {
	return &captureSessionTracker{control: make(chan sessions.SessionControl, 1)}
}

func (tracker *captureSessionTracker) Track(control sessions.SessionControl, _ func(string)) func() {
	select {
	case tracker.control <- control:
	default:
	}
	return func() {}
}

func (tracker *captureSessionTracker) wait(t *testing.T) *session {
	t.Helper()
	select {
	case control := <-tracker.control:
		access, ok := control.(*session)
		if !ok {
			t.Fatalf("tracked session control is %T, want *session", control)
		}
		return access
	case <-time.After(sessionModeTimeout):
		t.Fatal("ServeSession did not register the access session")
		return nil
	}
}

// blockingSessionResource simulates a resource whose consumer is stuck in
// resource I/O. It only unblocks when its reader context is cancelled, which is
// exactly the lifecycle access/server must drive on close.
type blockingSessionResource struct {
	entered    chan struct{}
	done       chan struct{}
	closeOnce  sync.Once
	closeCalls atomic.Int32
}

func newBlockingSessionResource() *blockingSessionResource {
	return &blockingSessionResource{
		entered: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
}

func (resource *blockingSessionResource) HandleFrame(ctx context.Context, _ uint8, _ []byte) (bool, error) {
	select {
	case resource.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return false, ctx.Err()
}

func (resource *blockingSessionResource) Done() <-chan struct{} { return resource.done }

func (resource *blockingSessionResource) Close() error {
	resource.closeCalls.Add(1)
	resource.closeOnce.Do(func() { close(resource.done) })
	return nil
}

func publishTestResource(t *testing.T, access *session, kind apipb.ResourceKind, resource localResource) *streamBinding {
	t.Helper()
	channel, err := access.allocateLocalChannel()
	if err != nil {
		t.Fatalf("allocateLocalChannel: %v", err)
	}
	token := make([]byte, 34)
	binary.BigEndian.PutUint16(token[:2], channel)
	if _, err := rand.Read(token[2:]); err != nil {
		t.Fatalf("generate resource token: %v", err)
	}
	return access.registerLocalBinding(kind, token, channel, "", resource)
}

func sendResourceFrame(t *testing.T, ctx context.Context, stream transport.MessageStream, channel uint16, typ uint8, payload []byte) {
	t.Helper()
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		t.Fatalf("encode resource frame: %v", err)
	}
	if err := stream.Send(ctx, frame); err != nil {
		t.Fatalf("send resource frame: %v", err)
	}
}

func requestControlIdentity(t *testing.T, ctx context.Context, control transport.MessageStream) {
	t.Helper()
	commandPayload, err := internalprotocol.EncodeApplicationCommand(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_ClientAccessIdentity{
			ClientAccessIdentity: &apipb.ClientAccessIdentityCommand{},
		},
	})
	if err != nil {
		t.Fatalf("encode command: %v", err)
	}
	requestPayload, err := internalprotocol.EncodeRequestPayload(internalprotocol.Request{
		ID:     9001,
		Method: "api.execute",
		Params: commandPayload,
	})
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeRequest, requestPayload)
	channel, typ, responsePayload := recvControlFrame(t, ctx, control)
	if channel != 0 || typ != wire.TypeResponse {
		t.Fatalf("api.execute response channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeResponse)
	}
	if _, err := internalprotocol.DecodeResponsePayload(responsePayload); err != nil {
		t.Fatalf("decode api.execute response: %v", err)
	}
}

// TestServeSessionSlowResourceOverflowKeepsControlAndSibling is the Phase 2C
// end-to-end isolation check: the server resource reader is blocked in resource
// I/O, its inbound streammux queue overflows, only that stream is reset, and
// both control Hello/api.execute and a sibling resource stay usable.
func TestServeSessionSlowResourceOverflowKeepsControlAndSibling(t *testing.T) {
	tracker := newCaptureSessionTracker()
	server := &Server{cfg: Config{
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Tracker: tracker,
	}}
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(sessions.WithRemoteSessionInfo(context.Background(), sessions.RemoteSessionInfo{
		SessionID: "slow-stream-session",
		GrantID:   "slow-stream-grant",
	}))
	defer cancel()
	done := startServeSession(t, server, ctx, serverSession)

	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)
	access := tracker.wait(t)

	slowResource := newBlockingSessionResource()
	slowBinding := publishTestResource(t, access, apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, slowResource)
	slowStream := openSessionTestStream(t, ctx, client, "slow-resource", resourceKindFileTransfer, slowBinding.accessToken)

	siblingResource := newSessionTestResource()
	siblingBinding := publishTestResource(t, access, apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, siblingResource)
	siblingStream := openSessionTestStream(t, ctx, client, "sibling-resource", resourceKindFileTransfer, siblingBinding.accessToken)

	// The sibling is healthy before the flood.
	sendResourceFrame(t, ctx, siblingStream, siblingBinding.clientChannel, wire.TypeFileAck, []byte("before"))
	select {
	case frame := <-siblingResource.frames:
		if string(frame.payload) != "before" {
			t.Fatalf("sibling frame before flood = %q", frame.payload)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("sibling resource did not receive its frame before the flood")
	}

	// Prime the slow resource reader and wait until it is blocked in resource
	// I/O. Then the next 64 frames fill the resource stream's streammux queue
	// and the following frame overflows only that stream.
	sendResourceFrame(t, ctx, slowStream, slowBinding.clientChannel, wire.TypeFileAck, []byte("prime"))
	select {
	case <-slowResource.entered:
	case <-time.After(sessionResourceTimeout):
		t.Fatal("slow resource handler never started")
	}
	payload := bytes.Repeat([]byte{'x'}, 1024)
	frame, err := wire.EncodeFrame(slowBinding.clientChannel, wire.TypeFileAck, payload)
	if err != nil {
		t.Fatalf("encode slow frame: %v", err)
	}
	for index := 0; index < 160; index++ {
		if err := slowStream.Send(ctx, frame); err != nil {
			if errors.Is(err, transport.ErrStreamReset) || errors.Is(err, transport.ErrStreamClosed) {
				break
			}
			t.Fatalf("slow stream Send(%d): %v", index, err)
		}
	}

	recvCtx, recvCancel := context.WithTimeout(ctx, sessionResourceTimeout)
	defer recvCancel()
	if _, err := slowStream.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("slow resource Recv = %v, want ErrStreamReset", err)
	}

	// Control must still complete a real api.execute round-trip.
	requestControlIdentity(t, recvCtx, control)

	// The sibling resource is untouched by the slow stream's reset.
	sendResourceFrame(t, ctx, siblingStream, siblingBinding.clientChannel, wire.TypeFileAck, []byte("after"))
	select {
	case frame := <-siblingResource.frames:
		if string(frame.payload) != "after" {
			t.Fatalf("sibling frame after flood = %q", frame.payload)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("sibling resource was affected by the slow stream reset")
	}

	// Only the resource stream was reset; the transport Session stays open.
	select {
	case <-serverSession.Done():
		t.Fatal("slow resource overflow terminated the transport Session")
	default:
	}

	cancel()
	_ = client.Close()
	if err := waitServeSession(t, done); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, transport.ErrSessionClosed) {
		t.Fatalf("ServeSession after cleanup = %v", err)
	}
}

func openSessionTestStream(t *testing.T, ctx context.Context, client transport.Session, streamID, resourceKind string, token []byte) transport.MessageStream {
	t.Helper()
	stream, err := client.OpenStream(ctx, transport.StreamSpec{
		StreamID:     streamID,
		ResourceKind: resourceKind,
		OpaqueToken:  token,
	})
	if err != nil {
		t.Fatalf("open %s stream: %v", streamID, err)
	}
	return stream
}
