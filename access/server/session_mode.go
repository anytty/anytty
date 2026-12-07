package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/anytty/anytty/access/sessions"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
)

// resourceKindTerminal etc. are the stable StreamSpec.ResourceKind values a
// client uses when it binds a resource stream to an access-issued token. They
// intentionally mirror the apipb.ResourceKind names in lowercase; they are not
// a new protocol field and do not change the wire format.
const (
	resourceKindTerminalAttachment = "terminal_attachment"
	resourceKindFileTransfer       = "file_transfer"
	resourceKindBrowserProxy       = "browser_proxy"
	resourceKindDesktopSession     = "desktop_session"
)

// resourceReaderDrainTimeout bounds how long session shutdown waits for
// per-resource readers before releasing their streams. A reader must never
// keep the control path or the serverSession alive after cancellation.
const resourceReaderDrainTimeout = 5 * time.Second

// controlStreamResourceKind is the recommended StreamSpec.ResourceKind for the
// first stream of a transport.Session. An empty kind is accepted for test
// compatibility and logged; any other non-empty kind is a protocol error.
const controlStreamResourceKind = "control"

var (
	errSessionAuthenticationRequired = errors.New("access/server: remote session requires authenticated RemoteSessionInfo")
	errSessionControlStreamMissing   = errors.New("access/server: session control stream is required")
)

// sessionCarrier hides whether access frames are written to a legacy raw
// transport or to a control MessageStream. Business code keeps calling
// session.sendFrame and never learns which path is active.
type sessionCarrier interface {
	SendFrame(channel uint16, typ uint8, payload []byte) error
	SendFrameClass(channel uint16, typ uint8, payload []byte, priority datachannel.Priority) error
	OutboundBuffered() uint64
	Close() error
}

// legacyCarrier preserves the exact Phase 1 raw Transport behavior: one wire
// frame per raw Send, with the existing datachannel priority hint when the
// transport supports it.
type legacyCarrier struct {
	conn transport.Transport
}

func (carrier *legacyCarrier) SendFrame(channel uint16, typ uint8, payload []byte) error {
	return carrier.SendFrameClass(channel, typ, payload, framePriority(typ, payload))
}

func (carrier *legacyCarrier) SendFrameClass(channel uint16, typ uint8, payload []byte, priority datachannel.Priority) error {
	if carrier == nil || carrier.conn == nil {
		return errors.New("access/server: legacy carrier has no transport")
	}
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		return err
	}
	// transport 自己串行化整帧写入（datachannel 的 sendMu / unix 的 sendQ），
	// session 级别再加一把锁只会让一个大帧的 drain 等待拖住其它所有帧。
	if sender, ok := carrier.conn.(priorityTransport); ok {
		return sender.SendWithPriority(frame, priority)
	}
	return carrier.conn.Send(frame)
}

func (carrier *legacyCarrier) OutboundBuffered() uint64 {
	if carrier == nil || carrier.conn == nil {
		return 0
	}
	if reporter, ok := carrier.conn.(transport.OutboundBufferReporter); ok {
		return reporter.OutboundBufferedAmount()
	}
	return 0
}

func (carrier *legacyCarrier) Close() error {
	if carrier == nil || carrier.conn == nil {
		return nil
	}
	return carrier.conn.Close()
}

// muxCarrier writes channel 0 to the control MessageStream and resource
// channels to their bound stream. Resource streams are attached by
// claimResourceStream only after token/kind validation.
type muxCarrier struct {
	session transport.Session
	control transport.MessageStream

	mu      sync.RWMutex
	streams map[uint16]transport.MessageStream
}

func newMuxCarrier(session transport.Session, control transport.MessageStream) *muxCarrier {
	return &muxCarrier{
		session: session,
		control: control,
		streams: make(map[uint16]transport.MessageStream),
	}
}

func (carrier *muxCarrier) bindStream(channel uint16, stream transport.MessageStream) {
	if carrier == nil || channel == 0 || stream == nil {
		return
	}
	carrier.mu.Lock()
	carrier.streams[channel] = stream
	carrier.mu.Unlock()
}

func (carrier *muxCarrier) unbindStream(channel uint16) {
	if carrier == nil {
		return
	}
	carrier.mu.Lock()
	delete(carrier.streams, channel)
	carrier.mu.Unlock()
}

func (carrier *muxCarrier) boundStream(channel uint16) transport.MessageStream {
	if carrier == nil {
		return nil
	}
	carrier.mu.RLock()
	stream := carrier.streams[channel]
	carrier.mu.RUnlock()
	return stream
}

func (carrier *muxCarrier) SendFrame(channel uint16, typ uint8, payload []byte) error {
	return carrier.SendFrameClass(channel, typ, payload, framePriority(typ, payload))
}

func (carrier *muxCarrier) SendFrameClass(channel uint16, typ uint8, payload []byte, _ datachannel.Priority) error {
	if carrier == nil {
		return errors.New("access/server: mux carrier is nil")
	}
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		return err
	}
	if channel == 0 {
		if carrier.control == nil {
			return transport.ErrStreamClosed
		}
		// The control MessageStream carries complete wire frames as opaque
		// payloads; streammux gives it reserved inbound capacity and never lets
		// a slow resource stream block it.
		return carrier.control.Send(context.Background(), frame)
	}
	stream := carrier.boundStream(channel)
	if stream == nil {
		return fmt.Errorf("access/server: no session stream is bound to channel %d", channel)
	}
	return stream.Send(context.Background(), frame)
}

func (carrier *muxCarrier) OutboundBuffered() uint64 {
	if carrier == nil || carrier.session == nil {
		return 0
	}
	return carrier.session.Stats().QueueBytes
}

func (carrier *muxCarrier) Close() error {
	if carrier == nil {
		return nil
	}
	carrier.mu.Lock()
	streams := make([]transport.MessageStream, 0, len(carrier.streams))
	for _, stream := range carrier.streams {
		streams = append(streams, stream)
	}
	carrier.streams = make(map[uint16]transport.MessageStream)
	carrier.mu.Unlock()

	var errs []error
	if carrier.control != nil {
		errs = append(errs, carrier.control.Close())
	}
	for _, stream := range streams {
		errs = append(errs, stream.Close())
	}
	return errors.Join(errs...)
}

// ServeSession serves access wire over a transport.Session. It must never be
// called for a connection already owned by ServeTransport: a Session already
// owns the single streammux reader and deliberately exposes no raw Send/Recv.
func (server *Server) ServeSession(ctx context.Context, session transport.Session) error {
	if server == nil {
		return errors.New("access/server: server is required")
	}
	if session == nil {
		return errors.New("access/server: session is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// The security check happens before AcceptStream: an unauthenticated
	// remote Session must not be able to open even the control stream.
	binding, err := session.PeerBinding()
	if err != nil {
		_ = session.CloseWithReason(transport.CloseReasonHostDenied)
		return fmt.Errorf("access/server: read session peer binding: %w", err)
	}
	if err := binding.Validate(); err != nil {
		_ = session.CloseWithReason(transport.CloseReasonHostDenied)
		return fmt.Errorf("access/server: invalid session peer binding: %w", err)
	}
	info, hasInfo := sessions.RemoteSessionInfoFromContext(ctx)
	if !hasInfo && binding.Kind != transport.ChannelBindingLocalUnix {
		_ = session.CloseWithReason(transport.CloseReasonHostDenied)
		return fmt.Errorf("%w: peer binding %s", errSessionAuthenticationRequired, binding.Kind)
	}

	control, err := session.AcceptStream(ctx)
	if err != nil {
		_ = session.Close()
		return fmt.Errorf("access/server: accept session control stream: %w", err)
	}
	if control == nil {
		_ = session.Close()
		return errSessionControlStreamMissing
	}
	spec := control.Spec()
	switch spec.ResourceKind {
	case controlStreamResourceKind:
	case "":
		sessionLogger(server).Warn("access session control stream has no ResourceKind",
			"stream_id", spec.StreamID)
	default:
		_ = control.Reset(fmt.Errorf("access/server: first stream resource kind %q is not %q", spec.ResourceKind, controlStreamResourceKind))
		_ = session.Close()
		return fmt.Errorf("access/server: first session stream has resource kind %q, want %q", spec.ResourceKind, controlStreamResourceKind)
	}

	carrier := newMuxCarrier(session, control)
	accessSession, err := newSessionWithCarrier(server, nil, carrier)
	if err != nil {
		_ = session.Close()
		return err
	}
	accessSession.transportSession = session
	accessSession.control = control
	if hasInfo {
		accessSession.applyRemoteInfo(info)
	}
	if server.cfg.Tracker != nil && accessSession.info.GrantID != "" {
		release := server.cfg.Tracker.Track(accessSession, server.cfg.EphemeralEnd)
		defer release()
	}
	defer func() {
		// The Session is the lifecycle owner. runSession already released
		// resources and waited for readers; this final close only needs to
		// preserve the first terminal reason reserved by CloseWithReason.
		accessSession.finishTransport()
	}()

	return accessSession.runSession(ctx)
}

func sessionLogger(server *Server) *slog.Logger {
	if server != nil && server.cfg.Logger != nil {
		return server.cfg.Logger
	}
	return slog.Default()
}

// runSession is the Session-mode counterpart of session.run. It owns the
// control loop and the resource acceptor, and performs the same provider/stream
// cleanup as the legacy path.
func (session *session) runSession(ctx context.Context) error {
	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	session.stateMu.Lock()
	session.sessionCtx = sessionCtx
	session.sessionCancel = cancel
	session.stateMu.Unlock()

	session.acceptorWG.Add(1)
	go func() {
		defer session.acceptorWG.Done()
		session.acceptResourceStreams(sessionCtx)
	}()

	defer func() {
		cancel()
		session.acceptorWG.Wait()
		// Force-close every stream/resource first so a reader blocked in
		// resource I/O has the best chance to unblock; then wait a bounded time
		// so a resource that ignores both ctx and Close cannot hold cleanup.
		session.releaseAllStreams()
		session.waitResourceReaders(resourceReaderDrainTimeout)
		session.requests.Wait()
		session.stopEventRelay()
		session.releaseAllLocalSubscriptions()
		session.closeProvider()
	}()

	return session.runControlStream(sessionCtx)
}

// runControlStream reads complete wire frames from the control MessageStream.
// Only channel 0 is legal here; the control stream is never a resource channel.
func (session *session) runControlStream(ctx context.Context) error {
	if session.control == nil {
		return errSessionControlStreamMissing
	}
	for {
		frame, err := session.control.Recv(ctx)
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if errors.Is(err, io.EOF) {
				// CloseWrite on the control stream is a graceful control EOF.
				return nil
			}
			return err
		}
		channel, typ, payload, err := wire.DecodeFrame(frame)
		if err != nil {
			return fmt.Errorf("access/server: decode control stream frame: %w", err)
		}
		if channel != 0 {
			return fmt.Errorf("access/server: control stream carried channel %d, want 0", channel)
		}
		if err := session.handleControlFrame(ctx, typ, payload); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// acceptResourceStreams accepts resource streams and binds each one to the
// access-issued token published by an open command. A rejected stream is reset
// in isolation; the control stream that carries Hello/api.execute is never
// touched by token failures.
func (session *session) acceptResourceStreams(ctx context.Context) {
	if session.transportSession == nil {
		return
	}
	for {
		stream, err := session.transportSession.AcceptStream(ctx)
		if err != nil {
			return
		}
		if stream == nil {
			continue
		}
		session.acceptResourceStream(ctx, stream)
	}
}

// acceptResourceStream validates one resource stream's spec and starts its
// reader. Validation errors reset only this stream.
func (session *session) acceptResourceStream(ctx context.Context, stream transport.MessageStream) {
	spec := stream.Spec()
	if len(spec.OpaqueToken) == 0 {
		session.logger.Warn("access session rejected resource stream without a token",
			"stream_id", spec.StreamID,
			"resource_kind", spec.ResourceKind)
		_ = stream.Reset(transport.ErrStreamReset)
		return
	}
	kind, ok := streamSpecResourceKind(spec.ResourceKind)
	if !ok {
		session.logger.Warn("access session rejected resource stream with an unknown kind",
			"stream_id", spec.StreamID,
			"resource_kind", spec.ResourceKind)
		_ = stream.Reset(transport.ErrStreamReset)
		return
	}
	binding := session.claimResourceStream(spec, stream)
	if binding == nil {
		session.logger.Warn("access session rejected resource stream with an invalid or duplicate token",
			"stream_id", spec.StreamID,
			"resource_kind", spec.ResourceKind)
		_ = stream.Reset(transport.ErrStreamReset)
		return
	}
	isDesktop := kind == apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION
	// Desktop resources stay available in view-only mode: the capture session
	// is already forced read-only and its media stream must keep running.
	// Every other resource is reclaimed so a token issued before the downgrade
	// cannot outlive SetViewOnly.
	if !isDesktop && session.isViewOnly() {
		session.logger.Warn("access session rejected a resource stream in view-only mode",
			"stream_id", spec.StreamID,
			"resource_kind", spec.ResourceKind,
			"channel", binding.clientChannel)
		session.retireBindingWithCause(binding, errors.New("access/server: resource stream is not allowed in view-only mode"))
		return
	}
	session.logger.Debug("access session resource stream bound",
		"stream_id", spec.StreamID,
		"resource_kind", spec.ResourceKind,
		"channel", binding.clientChannel)
	readerCtx, readerCancel := context.WithCancel(ctx)
	if !binding.setReaderCancel(stream, readerCancel) {
		// A concurrent retire detached the stream after claimResourceStream.
		readerCancel()
		return
	}
	if isDesktop {
		resource, ok := binding.local.(*desktopResource)
		if !ok || resource == nil {
			session.retireBindingWithCause(binding, errors.New("access/server: desktop binding has no desktop resource"))
			return
		}
		// AcceptMedia is transport I/O and must never block the acceptor: the
		// control stream is on the same Session and a slow media negotiation
		// would otherwise stall every resource. The goroutine shares the
		// resource reader's cancellation so session close/reset releases it.
		resource.beginMediaAttach()
		session.resourceWG.Add(1)
		go func() {
			defer session.resourceWG.Done()
			session.acceptDesktopMedia(readerCtx, binding, resource)
		}()
	}
	session.resourceWG.Add(1)
	go func() {
		defer session.resourceWG.Done()
		defer readerCancel()
		session.readResourceStream(readerCtx, binding, stream)
	}()
}

// acceptDesktopMedia attaches the Session media endpoint to one desktop
// resource. A media failure is scoped to that binding: the resource stream is
// reset, capture is closed, and the control stream continues to serve the
// session. Success only publishes the handle; callbacks are installed once.
func (session *session) acceptDesktopMedia(ctx context.Context, binding *streamBinding, resource *desktopResource) {
	if binding == nil || resource == nil {
		return
	}
	if session.transportSession == nil {
		err := transport.ErrMediaUnsupported
		resource.failMedia(err)
		session.retireBindingWithCause(binding, err)
		return
	}
	media, err := session.transportSession.AcceptMedia(ctx)
	if err != nil {
		resource.failMedia(err)
		if media != nil {
			// The contract returns a nil media on failure, but a defensive
			// close keeps a misbehaving adapter from leaking its endpoint.
			_ = media.Close()
		}
		if ctx.Err() != nil {
			// Session/stream teardown owns the resource close path.
			return
		}
		session.logger.Warn("access session desktop media attach failed",
			"channel", binding.clientChannel, "error", err)
		session.retireBindingWithCause(binding, fmt.Errorf("access/server: accept desktop media: %w", err))
		return
	}
	if media == nil {
		err := errors.New("access/server: desktop media session is nil")
		resource.failMedia(err)
		session.retireBindingWithCause(binding, err)
		return
	}
	resource.attachMedia(media)
}

// streamSpecResourceKind maps the stable StreamSpec.ResourceKind string to the
// access resource kind it must match. Only resources with an access-issued
// stream token are accepted.
func streamSpecResourceKind(kind string) (apipb.ResourceKind, bool) {
	switch kind {
	case resourceKindTerminalAttachment:
		return apipb.ResourceKind_RESOURCE_KIND_TERMINAL_ATTACHMENT, true
	case resourceKindFileTransfer:
		return apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER, true
	case resourceKindBrowserProxy:
		return apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY, true
	case resourceKindDesktopSession:
		return apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION, true
	default:
		return apipb.ResourceKind_RESOURCE_KIND_UNSPECIFIED, false
	}
}

// claimResourceStream validates the token, kind and single-use rule atomically
// with binding publication. The carrier map is updated under the same lock so a
// concurrent retire cannot leave a stale stream bound to a retired channel.
func (session *session) claimResourceStream(spec transport.StreamSpec, stream transport.MessageStream) *streamBinding {
	if stream == nil || len(spec.OpaqueToken) == 0 {
		return nil
	}
	kind, ok := streamSpecResourceKind(spec.ResourceKind)
	if !ok {
		return nil
	}
	session.streamsMu.Lock()
	defer session.streamsMu.Unlock()
	binding := session.tokens[string(spec.OpaqueToken)]
	if binding == nil || binding.kind != kind {
		return nil
	}
	if _, retired := session.retired[binding.clientChannel]; retired {
		return nil
	}
	if !binding.bindStream(stream) {
		return nil
	}
	if carrier, ok := session.carrier.(*muxCarrier); ok {
		carrier.bindStream(binding.clientChannel, stream)
	}
	return binding
}

// readResourceStream decodes complete wire frames from one resource stream and
// dispatches them through the binding-scoped handler. The wire channel remains
// an internal framing detail; callers only see resource frame payloads.
func (session *session) readResourceStream(ctx context.Context, binding *streamBinding, stream transport.MessageStream) {
	for {
		frame, err := stream.Recv(ctx)
		if err != nil {
			session.finishResourceStream(binding, stream, err)
			return
		}
		channel, typ, payload, err := wire.DecodeFrame(frame)
		if err != nil {
			session.logger.Warn("access resource stream frame decode failed",
				"channel", binding.clientChannel, "error", err)
			session.retireBindingWithCause(binding, fmt.Errorf("access/server: decode resource stream frame: %w", err))
			return
		}
		if channel != binding.clientChannel {
			session.logger.Warn("access resource stream carried the wrong channel",
				"channel", binding.clientChannel, "frame_channel", channel)
			session.retireBindingWithCause(binding, fmt.Errorf("access/server: resource stream channel %d does not match binding channel %d", channel, binding.clientChannel))
			return
		}
		if err := session.handleBindingFrame(ctx, binding, typ, payload); err != nil {
			if !binding.holdsStream(stream) {
				// The handler already reached a terminal state and retired the
				// binding; nothing is left to report on this stream.
				return
			}
			// Mirror the legacy raw loop: a resource frame error is reported on
			// that resource only and the control stream keeps running.
			if sendErr := session.sendStreamError(binding.clientChannel, protocolErrorBadRequest, err.Error()); sendErr != nil {
				session.retireBindingWithCause(binding, sendErr)
				return
			}
		}
		if !binding.holdsStream(stream) {
			return
		}
	}
}

// finishResourceStream maps a resource stream terminal condition to its
// resource lifecycle. Recv always drains queued frames before returning EOF, so
// a CloseWrite reaches the resource only after all already-queued frames have
// been handled.
func (session *session) finishResourceStream(binding *streamBinding, stream transport.MessageStream, err error) {
	if binding == nil || !binding.holdsStream(stream) {
		// Another path (control command, resource Done watcher, session
		// cleanup) already retired the binding; it owns the resource close.
		return
	}
	switch {
	case errors.Is(err, io.EOF):
		if halfCloser, ok := binding.local.(resourceHalfCloser); ok {
			if closeErr := halfCloser.CloseWrite(); closeErr != nil {
				session.logger.Warn("access resource half-close failed",
					"channel", binding.clientChannel, "error", closeErr)
				session.retireBindingWithCause(binding, closeErr)
			}
			// Keep the binding alive: the resource may still send its response
			// in the opposite direction. Its Done watcher retires the binding
			// when the target closes.
			return
		}
		session.retireBinding(binding)
	case errors.Is(err, transport.ErrStreamReset):
		session.logger.Debug("access resource stream reset by peer",
			"channel", binding.clientChannel, "error", err)
		session.retireBindingWithCause(binding, err)
	case errors.Is(err, transport.ErrStreamClosed),
		errors.Is(err, transport.ErrSessionClosed),
		errors.Is(err, context.Canceled):
		session.retireBinding(binding)
	default:
		session.logger.Warn("access resource stream failed",
			"channel", binding.clientChannel, "error", err)
		session.retireBindingWithCause(binding, err)
	}
}

// waitSessionGoroutines waits for the resource acceptor and then for all
// resource readers. The acceptor is waited first so it cannot add a new reader
// while resourceWG is being observed. The total wait is bounded by timeout.
func (session *session) waitSessionGoroutines(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	remaining := time.Until(deadline)
	if remaining < 0 {
		remaining = 0
	}
	session.waitGroupUntil(&session.acceptorWG, remaining, "acceptor")
	remaining = time.Until(deadline)
	if remaining < 0 {
		remaining = 0
	}
	session.waitGroupUntil(&session.resourceWG, remaining, "resource readers")
}

func (session *session) waitResourceReaders(timeout time.Duration) {
	session.waitGroupUntil(&session.resourceWG, timeout, "resource readers")
}

func (session *session) waitGroupUntil(wg *sync.WaitGroup, timeout time.Duration, label string) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		if session.logger != nil {
			session.logger.Warn("access session goroutines did not stop before timeout",
				"group", label, "timeout", timeout)
		}
	}
}
