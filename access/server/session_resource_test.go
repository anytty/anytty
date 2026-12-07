package server

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

const sessionResourceTimeout = 2 * time.Second

type sessionTestFrame struct {
	typ     uint8
	payload []byte
}

// sessionTestResource is a localResource stub used to prove token binding and
// lifecycle dispatch without dialing a provider. The half-close and reset
// variants add the optional resource capabilities.
type sessionTestResource struct {
	done chan struct{}

	closeOnce  sync.Once
	closeCalls atomic.Int32
	frames     chan sessionTestFrame

	closeWriteCalls atomic.Int32
	resetCalls      atomic.Int32
	resetErr        atomic.Value
}

func newSessionTestResource() *sessionTestResource {
	return &sessionTestResource{
		done:   make(chan struct{}),
		frames: make(chan sessionTestFrame, 16),
	}
}

func (resource *sessionTestResource) HandleFrame(_ context.Context, typ uint8, payload []byte) (bool, error) {
	select {
	case resource.frames <- sessionTestFrame{typ: typ, payload: append([]byte(nil), payload...)}:
	default:
	}
	return false, nil
}

func (resource *sessionTestResource) Done() <-chan struct{} { return resource.done }

func (resource *sessionTestResource) Close() error {
	resource.closeCalls.Add(1)
	resource.closeOnce.Do(func() { close(resource.done) })
	return nil
}

type sessionHalfCloseResource struct{ *sessionTestResource }

func (resource *sessionHalfCloseResource) CloseWrite() error {
	resource.closeWriteCalls.Add(1)
	return nil
}

type sessionResetResource struct{ *sessionTestResource }

func (resource *sessionResetResource) Reset(cause error) error {
	resource.resetCalls.Add(1)
	resource.resetErr.Store(cause)
	return resource.Close()
}

type sessionResourceHarness struct {
	t       *testing.T
	access  *session
	client  transport.Session
	control transport.MessageStream
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan error
}

func newSessionResourceHarness(t *testing.T) *sessionResourceHarness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	control, err := client.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: controlStreamResourceKind,
	})
	if err != nil {
		t.Fatalf("open control stream: %v", err)
	}
	serverControl, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("accept control stream: %v", err)
	}
	carrier := newMuxCarrier(serverSession, serverControl)
	access, err := newSessionWithCarrier(newSessionModeServer(), nil, carrier)
	if err != nil {
		t.Fatalf("newSessionWithCarrier: %v", err)
	}
	access.transportSession = serverSession
	access.control = serverControl

	done := make(chan error, 1)
	go func() { done <- access.runSession(ctx) }()
	helloOverControl(t, ctx, control)
	harness := &sessionResourceHarness{
		t:       t,
		access:  access,
		client:  client,
		control: control,
		ctx:     ctx,
		cancel:  cancel,
		done:    done,
	}
	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(sessionResourceTimeout):
			t.Error("runSession did not stop after cancellation")
		}
	})
	return harness
}

func (harness *sessionResourceHarness) publish(kind apipb.ResourceKind, resource localResource) *streamBinding {
	channel, err := harness.access.allocateLocalChannel()
	if err != nil {
		harness.t.Fatal(err)
	}
	token := make([]byte, 34)
	binary.BigEndian.PutUint16(token[:2], channel)
	if _, err := rand.Read(token[2:]); err != nil {
		harness.t.Fatal(err)
	}
	return harness.access.registerLocalBinding(kind, token, channel, "", resource)
}

func (harness *sessionResourceHarness) open(streamID, resourceKind string, token []byte) transport.MessageStream {
	stream, err := harness.client.OpenStream(harness.ctx, transport.StreamSpec{
		StreamID:     streamID,
		ResourceKind: resourceKind,
		OpaqueToken:  token,
	})
	if err != nil {
		harness.t.Fatalf("open resource stream: %v", err)
	}
	return stream
}

func (harness *sessionResourceHarness) sendFrame(t *testing.T, stream transport.MessageStream, channel uint16, typ uint8, payload []byte) {
	t.Helper()
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		t.Fatalf("encode resource frame: %v", err)
	}
	if err := stream.Send(harness.ctx, frame); err != nil {
		t.Fatalf("send resource frame: %v", err)
	}
}

func (harness *sessionResourceHarness) expectControlUsable(t *testing.T) {
	t.Helper()
	payload, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
	if err != nil {
		t.Fatalf("encode hello: %v", err)
	}
	sendControlFrame(t, harness.ctx, harness.control, 0, wire.TypeHello, payload)
	channel, typ, _ := recvControlFrame(t, harness.ctx, harness.control)
	if channel != 0 || typ != wire.TypeError {
		t.Fatalf("control after resource error channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeError)
	}
}

func TestSessionResourceValidTokenDispatchesAndCloses(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)
	stream := harness.open("file-stream", resourceKindFileTransfer, binding.accessToken)

	harness.sendFrame(t, stream, binding.clientChannel, wire.TypeFileAck, []byte("ack"))
	select {
	case frame := <-resource.frames:
		if frame.typ != wire.TypeFileAck || string(frame.payload) != "ack" {
			t.Fatalf("resource frame type=%d payload=%q", frame.typ, frame.payload)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("valid token did not dispatch the frame")
	}

	if err := stream.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}
	waitForCondition(t, "resource close after EOF", func() bool {
		return resource.closeCalls.Load() > 0
	})
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer cancel()
	if _, err := stream.Recv(recvCtx); !errors.Is(err, io.EOF) {
		t.Fatalf("resource Recv after server close = %v, want io.EOF", err)
	}
	if harness.access.bindingForToken(binding.accessToken) != nil {
		t.Fatal("binding was not removed after EOF")
	}
	if err := harness.access.sendFrame(binding.clientChannel, wire.TypeFileAck, nil); err == nil {
		t.Fatal("carrier still accepted frames for a retired resource channel")
	}
	harness.expectControlUsable(t)
}

func TestSessionResourceHalfCloseKeepsBindingUntilResourceDone(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := &sessionHalfCloseResource{sessionTestResource: newSessionTestResource()}
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY, resource)
	stream := harness.open("browser-stream", resourceKindBrowserProxy, binding.accessToken)

	harness.sendFrame(t, stream, binding.clientChannel, wire.TypeBrowserData, []byte("request"))
	select {
	case <-resource.frames:
	case <-time.After(sessionResourceTimeout):
		t.Fatal("browser frame was not dispatched")
	}
	if err := stream.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}
	waitForCondition(t, "resource half-close", func() bool {
		return resource.closeWriteCalls.Load() > 0
	})
	if harness.access.bindingForToken(binding.accessToken) == nil {
		t.Fatal("half-close retired the binding before the resource finished")
	}
	if resource.closeCalls.Load() != 0 {
		t.Fatal("half-close closed the resource instead of only its write direction")
	}

	// The resource finishing its reverse direction retires the binding and
	// half-closes the MessageStream; the client observes a clean EOF.
	_ = resource.Close()
	waitForCondition(t, "binding retirement after resource done", func() bool {
		return harness.access.bindingForToken(binding.accessToken) == nil
	})
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer cancel()
	if _, err := stream.Recv(recvCtx); !errors.Is(err, io.EOF) {
		t.Fatalf("resource Recv after resource done = %v, want io.EOF", err)
	}
	harness.expectControlUsable(t)
}

func TestSessionResourceResetMapsToResetter(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := &sessionResetResource{sessionTestResource: newSessionTestResource()}
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY, resource)
	stream := harness.open("browser-reset", resourceKindBrowserProxy, binding.accessToken)

	harness.sendFrame(t, stream, binding.clientChannel, wire.TypeBrowserData, []byte("request"))
	select {
	case <-resource.frames:
	case <-time.After(sessionResourceTimeout):
		t.Fatal("browser frame was not dispatched")
	}
	cause := errors.New("peer aborted the resource")
	if err := stream.Reset(cause); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	waitForCondition(t, "resource reset", func() bool {
		return resource.resetCalls.Load() > 0
	})
	if stored := resource.resetErr.Load(); stored == nil {
		t.Fatal("resource Reset received a nil cause")
	}
	waitForCondition(t, "binding retirement after reset", func() bool {
		return harness.access.bindingForToken(binding.accessToken) == nil
	})
	harness.expectControlUsable(t)
}

func TestSessionResourceUnknownAndExpiredTokensResetOnlyTheirStream(t *testing.T) {
	harness := newSessionResourceHarness(t)

	unknown := harness.open("unknown-token", resourceKindFileTransfer, []byte("unknown-token-value"))
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	if _, err := unknown.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		cancel()
		t.Fatalf("unknown token Recv = %v, want ErrStreamReset", err)
	}
	cancel()
	harness.expectControlUsable(t)

	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)
	harness.access.retireBinding(binding)
	expired := harness.open("expired-token", resourceKindFileTransfer, binding.accessToken)
	recvCtx, cancel = context.WithTimeout(harness.ctx, sessionResourceTimeout)
	if _, err := expired.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		cancel()
		t.Fatalf("expired token Recv = %v, want ErrStreamReset", err)
	}
	cancel()
	harness.expectControlUsable(t)
}

func TestSessionResourceKindMismatchDoesNotConsumeBinding(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)

	mismatched := harness.open("wrong-kind", resourceKindTerminalAttachment, binding.accessToken)
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	if _, err := mismatched.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		cancel()
		t.Fatalf("kind mismatch Recv = %v, want ErrStreamReset", err)
	}
	cancel()
	if harness.access.bindingForToken(binding.accessToken) == nil {
		t.Fatal("kind mismatch consumed the token binding")
	}

	valid := harness.open("right-kind", resourceKindFileTransfer, binding.accessToken)
	harness.sendFrame(t, valid, binding.clientChannel, wire.TypeFileAck, []byte("ack"))
	select {
	case frame := <-resource.frames:
		if frame.typ != wire.TypeFileAck {
			t.Fatalf("valid stream frame type = %d", frame.typ)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("valid stream did not dispatch after a kind mismatch")
	}
	harness.expectControlUsable(t)
}

func TestSessionResourceDuplicateTokenResetsSecondStreamOnly(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)

	first := harness.open("first-stream", resourceKindFileTransfer, binding.accessToken)
	harness.sendFrame(t, first, binding.clientChannel, wire.TypeFileAck, []byte("first"))
	select {
	case <-resource.frames:
	case <-time.After(sessionResourceTimeout):
		t.Fatal("first stream was not bound")
	}

	duplicate := harness.open("duplicate-stream", resourceKindFileTransfer, binding.accessToken)
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	if _, err := duplicate.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		cancel()
		t.Fatalf("duplicate token Recv = %v, want ErrStreamReset", err)
	}
	cancel()

	harness.sendFrame(t, first, binding.clientChannel, wire.TypeFileAck, []byte("second"))
	select {
	case frame := <-resource.frames:
		if string(frame.payload) != "second" {
			t.Fatalf("first stream frame payload = %q", frame.payload)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("duplicate rejection broke the first stream")
	}
	harness.expectControlUsable(t)
}

func TestSessionResourceChannelMismatchRetiresBinding(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)
	stream := harness.open("wrong-channel", resourceKindFileTransfer, binding.accessToken)

	harness.sendFrame(t, stream, binding.clientChannel+1, wire.TypeFileAck, []byte("ack"))
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	if _, err := stream.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		cancel()
		t.Fatalf("channel mismatch Recv = %v, want ErrStreamReset", err)
	}
	cancel()
	select {
	case frame := <-resource.frames:
		t.Fatalf("channel mismatch reached the resource: type=%d payload=%q", frame.typ, frame.payload)
	default:
	}
	waitForCondition(t, "binding retirement after channel mismatch", func() bool {
		return harness.access.bindingForToken(binding.accessToken) == nil
	})
	harness.expectControlUsable(t)
}

func TestSessionReleaseAllStreamsClosesBoundAndUnboundResources(t *testing.T) {
	harness := newSessionResourceHarness(t)
	boundResource := newSessionTestResource()
	bound := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, boundResource)
	unboundResource := newSessionTestResource()
	unbound := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, unboundResource)
	stream := harness.open("release-bound", resourceKindFileTransfer, bound.accessToken)
	harness.sendFrame(t, stream, bound.clientChannel, wire.TypeFileAck, []byte("ack"))
	select {
	case <-boundResource.frames:
	case <-time.After(sessionResourceTimeout):
		t.Fatal("bound resource did not receive its frame")
	}

	harness.access.releaseAllStreams()
	if harness.access.bindingForToken(bound.accessToken) != nil || harness.access.bindingForToken(unbound.accessToken) != nil {
		t.Fatal("releaseAllStreams left token bindings published")
	}
	if boundResource.closeCalls.Load() == 0 || unboundResource.closeCalls.Load() == 0 {
		t.Fatal("releaseAllStreams did not close every resource")
	}
	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer cancel()
	if _, err := stream.Recv(recvCtx); !errors.Is(err, io.EOF) {
		t.Fatalf("bound stream after releaseAllStreams = %v, want io.EOF", err)
	}
	if err := harness.access.sendFrame(bound.clientChannel, wire.TypeFileAck, nil); err == nil {
		t.Fatal("carrier still accepted frames for a released channel")
	}
}

func TestSessionDesktopResourceStreamIsDeferredToPhase3(t *testing.T) {
	harness := newSessionResourceHarness(t)
	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION, resource)
	stream := harness.open("desktop-stream", resourceKindDesktopSession, binding.accessToken)

	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	if _, err := stream.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		cancel()
		t.Fatalf("desktop resource Recv = %v, want ErrStreamReset", err)
	}
	cancel()
	waitForCondition(t, "desktop binding release", func() bool {
		return harness.access.bindingForToken(binding.accessToken) == nil
	})
	if resource.closeCalls.Load() == 0 {
		t.Fatal("desktop capture was not released after the Phase 3 rejection")
	}
	harness.expectControlUsable(t)
}

func waitForCondition(t *testing.T, label string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(sessionResourceTimeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", label)
}
