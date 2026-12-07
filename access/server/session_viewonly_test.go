package server

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

// viewOnlyTestCapture is a desktop.EndpointSession stub that records the
// server-enforced view-only transitions without starting any capture.
type viewOnlyTestCapture struct {
	mu        sync.Mutex
	viewOnly  []bool
	setErr    error
	done      chan struct{}
	closeOnce sync.Once
}

func newViewOnlyTestCapture() *viewOnlyTestCapture {
	return &viewOnlyTestCapture{done: make(chan struct{})}
}

func (capture *viewOnlyTestCapture) SetAnswer(context.Context, string) error { return nil }

func (capture *viewOnlyTestCapture) SetViewOnly(viewOnly bool) error {
	capture.mu.Lock()
	capture.viewOnly = append(capture.viewOnly, viewOnly)
	err := capture.setErr
	capture.mu.Unlock()
	return err
}

func (capture *viewOnlyTestCapture) Done() <-chan struct{} { return capture.done }

func (capture *viewOnlyTestCapture) Close() error {
	capture.closeOnce.Do(func() { close(capture.done) })
	return nil
}

func (capture *viewOnlyTestCapture) viewOnlyCalls() []bool {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return append([]bool(nil), capture.viewOnly...)
}

func publishDesktopTestBinding(harness *sessionResourceHarness, capture *viewOnlyTestCapture) *streamBinding {
	resource := &desktopResource{owner: harness.access, session: capture}
	return harness.publish(apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION, resource)
}

func expectStreamEOF(t *testing.T, ctx context.Context, stream transport.MessageStream) {
	t.Helper()
	recvCtx, cancel := context.WithTimeout(ctx, sessionResourceTimeout)
	defer cancel()
	if _, err := stream.Recv(recvCtx); !errors.Is(err, io.EOF) {
		t.Fatalf("resource stream Recv = %v, want io.EOF", err)
	}
}

// waitResourceBound proves the server's resource acceptor has bound the stream
// and started its reader, so a following SetViewOnly/CloseWithReason cannot
// race the Open frame and legitimately reset an unbound stream.
func waitResourceBound(t *testing.T, harness *sessionResourceHarness, stream transport.MessageStream, binding *streamBinding, typ uint8, payload []byte, frames <-chan sessionTestFrame) {
	t.Helper()
	harness.sendFrame(t, stream, binding.clientChannel, typ, payload)
	select {
	case frame := <-frames:
		if frame.typ != typ {
			t.Fatalf("bound probe frame type = %d, want %d", frame.typ, typ)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("server did not bind and dispatch on the resource stream")
	}
}

// TestSessionSetViewOnlyKeepsDesktopAndRetiresOtherStreams covers the
// multi-stream downgrade: desktop resources stay alive and switch to view-only,
// while every non-desktop stream/resource is retired exactly once.
func TestSessionSetViewOnlyKeepsDesktopAndRetiresOtherStreams(t *testing.T) {
	harness := newSessionResourceHarness(t)
	capture := newViewOnlyTestCapture()
	desktopBinding := publishDesktopTestBinding(harness, capture)

	fileResource := newSessionTestResource()
	fileBinding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, fileResource)
	fileStream := harness.open("view-only-file", resourceKindFileTransfer, fileBinding.accessToken)

	browserResource := newSessionTestResource()
	browserBinding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY, browserResource)
	browserStream := harness.open("view-only-browser", resourceKindBrowserProxy, browserBinding.accessToken)

	waitResourceBound(t, harness, fileStream, fileBinding, wire.TypeFileAck, []byte("bound"), fileResource.frames)
	waitResourceBound(t, harness, browserStream, browserBinding, wire.TypeBrowserData, []byte("bound"), browserResource.frames)

	if err := harness.access.SetViewOnly(true); err != nil {
		t.Fatalf("SetViewOnly(true): %v", err)
	}
	if !harness.access.isViewOnly() {
		t.Fatal("session did not enter view-only mode")
	}
	if got := capture.viewOnlyCalls(); len(got) != 1 || !got[0] {
		t.Fatalf("desktop capture view-only calls = %v, want [true]", got)
	}
	if harness.access.bindingForToken(desktopBinding.accessToken) == nil {
		t.Fatal("SetViewOnly retired the desktop binding")
	}
	if harness.access.bindingForToken(fileBinding.accessToken) != nil || harness.access.bindingForToken(browserBinding.accessToken) != nil {
		t.Fatal("SetViewOnly left a non-desktop binding published")
	}
	waitForCondition(t, "non-desktop resources closed", func() bool {
		return fileResource.closeCalls.Load() == 1 && browserResource.closeCalls.Load() == 1
	})
	expectStreamEOF(t, harness.ctx, fileStream)
	expectStreamEOF(t, harness.ctx, browserStream)

	// Idempotent: the desktop capture is updated again; already-retired
	// resources are neither re-closed nor re-published.
	if err := harness.access.SetViewOnly(true); err != nil {
		t.Fatalf("second SetViewOnly(true): %v", err)
	}
	if got := capture.viewOnlyCalls(); len(got) != 2 || !got[0] || !got[1] {
		t.Fatalf("desktop capture view-only calls = %v, want [true true]", got)
	}
	if fileResource.closeCalls.Load() != 1 || browserResource.closeCalls.Load() != 1 {
		t.Fatalf("non-desktop resources were closed twice: file=%d browser=%d",
			fileResource.closeCalls.Load(), browserResource.closeCalls.Load())
	}
	if harness.access.bindingForToken(desktopBinding.accessToken) == nil {
		t.Fatal("second SetViewOnly retired the desktop binding")
	}

	// A token issued just before the downgrade but bound afterwards must not
	// outlive SetViewOnly's snapshot.
	lateResource := newSessionTestResource()
	lateBinding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, lateResource)
	lateStream := harness.open("late-view-only-file", resourceKindFileTransfer, lateBinding.accessToken)
	lateCtx, lateCancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer lateCancel()
	if _, err := lateStream.Recv(lateCtx); !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("late view-only resource Recv = %v, want ErrStreamReset", err)
	}
	waitForCondition(t, "late view-only resource closed", func() bool {
		return lateResource.closeCalls.Load() == 1
	})
}

// TestSessionSetViewOnlyCannotUpgradeViewOnlyGrant verifies that a live
// SetViewOnly(false) cannot upgrade a grant that is view-only by policy; the
// non-desktop resource still gets reclaimed.
func TestSessionSetViewOnlyCannotUpgradeViewOnlyGrant(t *testing.T) {
	harness := newSessionResourceHarness(t)
	capture := newViewOnlyTestCapture()
	desktopBinding := publishDesktopTestBinding(harness, capture)
	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)
	stream := harness.open("view-only-grant-file", resourceKindFileTransfer, binding.accessToken)
	waitResourceBound(t, harness, stream, binding, wire.TypeFileAck, []byte("bound"), resource.frames)
	// The grant becomes view-only after the resource was already admitted; a
	// live upgrade command must still keep it view-only and reclaim the stream.
	harness.access.applyRemoteInfo(sessions.RemoteSessionInfo{
		SessionID: "view-only-grant-session",
		GrantID:   "view-only-grant",
		Level:     remoteauth.AccessLevelViewOnly,
	})

	if err := harness.access.SetViewOnly(false); err != nil {
		t.Fatalf("SetViewOnly(false): %v", err)
	}
	if !harness.access.isViewOnly() || harness.access.EffectiveLevel() != remoteauth.AccessLevelViewOnly {
		t.Fatal("SetViewOnly(false) upgraded a view-only grant")
	}
	if got := capture.viewOnlyCalls(); len(got) != 1 || !got[0] {
		t.Fatalf("desktop capture view-only calls = %v, want [true]", got)
	}
	if harness.access.bindingForToken(binding.accessToken) != nil {
		t.Fatal("SetViewOnly(false) did not reclaim the non-desktop resource")
	}
	waitForCondition(t, "view-only grant resource closed", func() bool {
		return resource.closeCalls.Load() == 1
	})
	expectStreamEOF(t, harness.ctx, stream)
	if harness.access.bindingForToken(desktopBinding.accessToken) == nil {
		t.Fatal("view-only grant update retired the desktop binding")
	}
}

// TestSessionSetViewOnlyAggregatesDesktopErrorsAndStillRetiresStreams verifies
// that one desktop capture failure does not leave a partially processed
// multi-stream downgrade.
func TestSessionSetViewOnlyAggregatesDesktopErrorsAndStillRetiresStreams(t *testing.T) {
	harness := newSessionResourceHarness(t)
	brokenCapture := newViewOnlyTestCapture()
	brokenCapture.setErr = errors.New("desktop view-only failed")
	brokenBinding := publishDesktopTestBinding(harness, brokenCapture)
	healthyCapture := newViewOnlyTestCapture()
	healthyBinding := publishDesktopTestBinding(harness, healthyCapture)

	resource := newSessionTestResource()
	binding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, resource)
	stream := harness.open("view-only-error-file", resourceKindFileTransfer, binding.accessToken)
	waitResourceBound(t, harness, stream, binding, wire.TypeFileAck, []byte("bound"), resource.frames)

	if err := harness.access.SetViewOnly(true); err == nil {
		t.Fatal("SetViewOnly swallowed the desktop capture error")
	}
	if got := brokenCapture.viewOnlyCalls(); len(got) != 1 || !got[0] {
		t.Fatalf("broken desktop capture calls = %v, want [true]", got)
	}
	if got := healthyCapture.viewOnlyCalls(); len(got) != 1 || !got[0] {
		t.Fatalf("healthy desktop capture calls = %v, want [true]", got)
	}
	if harness.access.bindingForToken(brokenBinding.accessToken) == nil || harness.access.bindingForToken(healthyBinding.accessToken) == nil {
		t.Fatal("desktop bindings were retired after a capture error")
	}
	if harness.access.bindingForToken(binding.accessToken) != nil {
		t.Fatal("non-desktop binding survived an aggregated desktop error")
	}
	waitForCondition(t, "resource closed after aggregated error", func() bool {
		return resource.closeCalls.Load() == 1
	})
	expectStreamEOF(t, harness.ctx, stream)
}

// TestSessionCloseWithReasonClosesAllStreamsAndReaders covers the multi-stream
// Session shutdown ordering: wire SessionClose, all resource streams/resources,
// control stream, then the transport Session with the reserved reason.
func TestSessionCloseWithReasonClosesAllStreamsAndReaders(t *testing.T) {
	harness := newSessionResourceHarness(t)

	fileResource := newSessionTestResource()
	fileBinding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, fileResource)
	fileStream := harness.open("close-file", resourceKindFileTransfer, fileBinding.accessToken)

	browserResource := newSessionTestResource()
	browserBinding := harness.publish(apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY, browserResource)
	browserStream := harness.open("close-browser", resourceKindBrowserProxy, browserBinding.accessToken)
	waitResourceBound(t, harness, fileStream, fileBinding, wire.TypeFileAck, []byte("bound"), fileResource.frames)
	waitResourceBound(t, harness, browserStream, browserBinding, wire.TypeBrowserData, []byte("bound"), browserResource.frames)

	closed := make(chan error, 1)
	go func() {
		closed <- harness.access.CloseWithReason(sessions.CloseReasonAuthRevoked)
	}()

	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer cancel()
	channel, typ, payload := recvControlFrame(t, recvCtx, harness.control)
	if channel != 0 || typ != wire.TypeSessionClose {
		t.Fatalf("close frame channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeSessionClose)
	}
	reason, err := internalprotocol.DecodeSessionClosePayloadReason(payload)
	if err != nil {
		t.Fatalf("decode close reason: %v", err)
	}
	if reason != remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED {
		t.Fatalf("close reason = %s, want AUTH_REVOKED", reason)
	}
	if _, err := harness.control.Recv(recvCtx); !errors.Is(err, io.EOF) {
		t.Fatalf("control after SessionClose = %v, want io.EOF", err)
	}
	expectStreamEOF(t, harness.ctx, fileStream)
	expectStreamEOF(t, harness.ctx, browserStream)

	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("CloseWithReason: %v", err)
		}
	case <-time.After(sessionModeTimeout):
		t.Fatal("CloseWithReason did not finish its bounded reader wait")
	}
	if got := harness.access.transportSession.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("transport Session close reason = %s, want auth_revoked", got)
	}
	select {
	case <-harness.client.Done():
	case <-time.After(sessionResourceTimeout):
		t.Fatal("peer did not observe the transport Session close")
	}
	if got := harness.client.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("peer transport Session close reason = %s, want auth_revoked", got)
	}
	if harness.access.bindingForToken(fileBinding.accessToken) != nil || harness.access.bindingForToken(browserBinding.accessToken) != nil {
		t.Fatal("CloseWithReason left resource bindings published")
	}
	waitForCondition(t, "resources closed on session close", func() bool {
		return fileResource.closeCalls.Load() == 1 && browserResource.closeCalls.Load() == 1
	})

	// Repeated close must be a no-op and must not overwrite the first reason.
	if err := harness.access.CloseWithReason(sessions.CloseReasonNormal); err != nil {
		t.Fatalf("second CloseWithReason: %v", err)
	}
	if got := harness.access.transportSession.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("second close overwrote reason: %s", got)
	}
	if fileResource.closeCalls.Load() != 1 || browserResource.closeCalls.Load() != 1 {
		t.Fatalf("resources were closed twice: file=%d browser=%d",
			fileResource.closeCalls.Load(), browserResource.closeCalls.Load())
	}
}
