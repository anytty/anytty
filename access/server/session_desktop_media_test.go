package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

// desktopAcceptMediaSession overrides only AcceptMedia so the rest of the
// memory Session (control stream, resource streams, close reasons) stays the
// real transport.Session behavior.
type desktopAcceptMediaSession struct {
	transport.Session
	accept func(context.Context) (transport.MediaSession, error)
}

func (session *desktopAcceptMediaSession) AcceptMedia(ctx context.Context) (transport.MediaSession, error) {
	if session.accept == nil {
		return nil, transport.ErrMediaUnsupported
	}
	return session.accept(ctx)
}

// sessionDesktopTestMedia is a recording transport.MediaSession. It proves the
// access server forwards complete neutral frames and the encoder feedback
// callbacks without importing any Pion type.
type sessionDesktopTestMedia struct {
	mu sync.Mutex

	frames    []transport.MediaFrame
	bitrates  []int64
	keyframes int

	onTargetBitrateCalls int
	onBackpressureCalls  int
	onTargetBitrate      func(int64)
	onBackpressure       func(bool)
	onKeyframeRequest    func()

	closeCalls int
	closed     bool
}

func (media *sessionDesktopTestMedia) SendFrame(ctx context.Context, frame transport.MediaFrame) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	media.mu.Lock()
	defer media.mu.Unlock()
	if media.closed {
		return transport.ErrStreamClosed
	}
	recorded := frame
	recorded.Data = append([]byte(nil), frame.Data...)
	media.frames = append(media.frames, recorded)
	return nil
}

func (media *sessionDesktopTestMedia) RecvFrame(ctx context.Context) (transport.MediaFrame, error) {
	return transport.MediaFrame{}, transport.ErrMediaUnsupported
}

func (media *sessionDesktopTestMedia) RequestKeyframe() {
	media.mu.Lock()
	media.keyframes++
	media.mu.Unlock()
}

func (media *sessionDesktopTestMedia) SetBitrate(bps int64) {
	media.mu.Lock()
	media.bitrates = append(media.bitrates, bps)
	media.mu.Unlock()
}

func (media *sessionDesktopTestMedia) OnTargetBitrate(callback func(bps int64)) {
	media.mu.Lock()
	media.onTargetBitrateCalls++
	media.onTargetBitrate = callback
	media.mu.Unlock()
}

func (media *sessionDesktopTestMedia) OnBackpressure(callback func(congested bool)) {
	media.mu.Lock()
	media.onBackpressureCalls++
	media.onBackpressure = callback
	media.mu.Unlock()
}

// OnKeyframeRequest is the optional concrete hook the access server registers
// to forward peer recovery requests to capture.
func (media *sessionDesktopTestMedia) OnKeyframeRequest(callback func()) {
	media.mu.Lock()
	media.onKeyframeRequest = callback
	media.mu.Unlock()
}

func (media *sessionDesktopTestMedia) emitKeyframeRequest() {
	media.mu.Lock()
	callback := media.onKeyframeRequest
	media.mu.Unlock()
	if callback != nil {
		callback()
	}
}

func (media *sessionDesktopTestMedia) Stats() transport.MediaStats {
	media.mu.Lock()
	defer media.mu.Unlock()
	return transport.MediaStats{FramesSent: uint64(len(media.frames))}
}

func (media *sessionDesktopTestMedia) Close() error {
	media.mu.Lock()
	media.closeCalls++
	media.closed = true
	media.mu.Unlock()
	return nil
}

func (media *sessionDesktopTestMedia) emitTargetBitrate(bps int64) {
	media.mu.Lock()
	callback := media.onTargetBitrate
	media.mu.Unlock()
	if callback != nil {
		callback(bps)
	}
}

func (media *sessionDesktopTestMedia) emitBackpressure(congested bool) {
	media.mu.Lock()
	callback := media.onBackpressure
	media.mu.Unlock()
	if callback != nil {
		callback(congested)
	}
}

func (media *sessionDesktopTestMedia) framesSnapshot() []transport.MediaFrame {
	media.mu.Lock()
	defer media.mu.Unlock()
	frames := make([]transport.MediaFrame, len(media.frames))
	for index, frame := range media.frames {
		frames[index] = frame
		frames[index].Data = append([]byte(nil), frame.Data...)
	}
	return frames
}

func (media *sessionDesktopTestMedia) bitratesSnapshot() []int64 {
	media.mu.Lock()
	defer media.mu.Unlock()
	return append([]int64(nil), media.bitrates...)
}

func (media *sessionDesktopTestMedia) closeCount() int {
	media.mu.Lock()
	defer media.mu.Unlock()
	return media.closeCalls
}

func (media *sessionDesktopTestMedia) keyframeCount() int {
	media.mu.Lock()
	defer media.mu.Unlock()
	return media.keyframes
}

func (media *sessionDesktopTestMedia) callbackRegistrations() (int, int) {
	media.mu.Lock()
	defer media.mu.Unlock()
	return media.onTargetBitrateCalls, media.onBackpressureCalls
}

// sessionDesktopTestCapture is the endpoint capture stub. It implements the
// optional EndpointCongestion hooks so the test can prove target-bitrate,
// backpressure and keyframe delegation.
type sessionDesktopTestCapture struct {
	mu   sync.Mutex
	sink desktop.MediaSink

	startErr  error
	startedCh chan struct{}
	startOnce sync.Once

	viewOnly       []bool
	keyframes      int
	targetBitrates []int64
	backpressure   []bool

	closeCalls int
	done       chan struct{}
	closeOnce  sync.Once
}

func newSessionDesktopTestCapture(sink desktop.MediaSink) *sessionDesktopTestCapture {
	return &sessionDesktopTestCapture{
		sink:      sink,
		startedCh: make(chan struct{}),
		done:      make(chan struct{}),
	}
}

func (capture *sessionDesktopTestCapture) Start(ctx context.Context) error {
	capture.mu.Lock()
	sink := capture.sink
	capture.mu.Unlock()

	var err error
	if sink != nil {
		if waiter, ok := sink.(interface {
			WaitReady(context.Context) error
		}); ok {
			err = waiter.WaitReady(ctx)
		}
	}

	capture.mu.Lock()
	capture.startErr = err
	capture.mu.Unlock()
	capture.startOnce.Do(func() { close(capture.startedCh) })
	return err
}

func (capture *sessionDesktopTestCapture) SetViewOnly(viewOnly bool) error {
	capture.mu.Lock()
	capture.viewOnly = append(capture.viewOnly, viewOnly)
	capture.mu.Unlock()
	return nil
}

func (capture *sessionDesktopTestCapture) Done() <-chan struct{} { return capture.done }

func (capture *sessionDesktopTestCapture) Close() error {
	capture.mu.Lock()
	capture.closeCalls++
	capture.mu.Unlock()
	capture.closeOnce.Do(func() { close(capture.done) })
	return nil
}

func (capture *sessionDesktopTestCapture) RequestKeyframe() {
	capture.mu.Lock()
	capture.keyframes++
	capture.mu.Unlock()
}

func (capture *sessionDesktopTestCapture) ReportTransportBackpressure(congested bool) {
	capture.mu.Lock()
	capture.backpressure = append(capture.backpressure, congested)
	capture.mu.Unlock()
}

func (capture *sessionDesktopTestCapture) handleTargetBitrate(bps int64) {
	capture.mu.Lock()
	capture.targetBitrates = append(capture.targetBitrates, bps)
	capture.mu.Unlock()
}

func (capture *sessionDesktopTestCapture) handleBackpressure(congested bool) {
	capture.mu.Lock()
	capture.backpressure = append(capture.backpressure, congested)
	capture.mu.Unlock()
}

func (capture *sessionDesktopTestCapture) waitStarted(ctx context.Context) error {
	select {
	case <-capture.startedCh:
		capture.mu.Lock()
		err := capture.startErr
		capture.mu.Unlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (capture *sessionDesktopTestCapture) viewOnlySnapshot() []bool {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return append([]bool(nil), capture.viewOnly...)
}

func (capture *sessionDesktopTestCapture) keyframeCount() int {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.keyframes
}

func (capture *sessionDesktopTestCapture) targetBitratesSnapshot() []int64 {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return append([]int64(nil), capture.targetBitrates...)
}

func (capture *sessionDesktopTestCapture) backpressureSnapshot() []bool {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return append([]bool(nil), capture.backpressure...)
}

func (capture *sessionDesktopTestCapture) closeCount() int {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.closeCalls
}

// sessionDesktopTestService is the fake desktop.EndpointService. Like the real
// enpointhost it registers capture feedback callbacks while opening.
type sessionDesktopTestService struct {
	mu       sync.Mutex
	requests []desktop.OpenRequest
	capture  *sessionDesktopTestCapture
}

func (service *sessionDesktopTestService) Open(_ context.Context, request desktop.OpenRequest, sink desktop.MediaSink) (desktop.EndpointSession, desktop.OpenResult, error) {
	capture := newSessionDesktopTestCapture(sink)
	service.mu.Lock()
	service.requests = append(service.requests, request)
	service.capture = capture
	service.mu.Unlock()

	sink.OnTargetBitrate(capture.handleTargetBitrate)
	sink.OnBackpressure(capture.handleBackpressure)
	return capture, desktop.OpenResult{
		Width:    1280,
		Height:   832,
		ViewOnly: request.ViewOnly,
		Codec:    desktop.VideoCodecH264,
	}, nil
}

func (service *sessionDesktopTestService) currentCapture() *sessionDesktopTestCapture {
	service.mu.Lock()
	defer service.mu.Unlock()
	return service.capture
}

func (service *sessionDesktopTestService) currentSink() desktop.MediaSink {
	capture := service.currentCapture()
	if capture == nil {
		return nil
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.sink
}

// sessionDesktopMediaHarness serves a real transport.Session with only
// AcceptMedia overridden. The control stream, token binding and lifecycle are
// therefore exercised end to end.
type sessionDesktopMediaHarness struct {
	t         *testing.T
	access    *session
	client    transport.Session
	control   transport.MessageStream
	service   *sessionDesktopTestService
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan error
	serveDone chan struct{}
	nextID    atomic.Uint64
}

func newSessionDesktopMediaHarness(
	t *testing.T,
	service *sessionDesktopTestService,
	accept func(context.Context) (transport.MediaSession, error),
) *sessionDesktopMediaHarness {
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
	server := newSessionModeServer()
	server.cfg.Desktop = service
	access, err := newSessionWithCarrier(server, nil, carrier)
	if err != nil {
		t.Fatalf("newSessionWithCarrier: %v", err)
	}
	access.transportSession = &desktopAcceptMediaSession{Session: serverSession, accept: accept}
	access.control = serverControl

	done := make(chan error, 1)
	serveDone := make(chan struct{})
	go func() {
		done <- access.runSession(ctx)
		close(serveDone)
	}()
	helloOverControl(t, ctx, control)

	harness := &sessionDesktopMediaHarness{
		t:         t,
		access:    access,
		client:    client,
		control:   control,
		service:   service,
		ctx:       ctx,
		cancel:    cancel,
		done:      done,
		serveDone: serveDone,
	}
	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		select {
		case <-serveDone:
		case <-time.After(sessionResourceTimeout):
			t.Error("runSession did not stop after cancellation")
		}
	})
	return harness
}

func (harness *sessionDesktopMediaHarness) execute(command *apipb.CommandEnvelope) *apipb.ResultEnvelope {
	harness.t.Helper()
	id := harness.nextID.Add(1)
	if command.Context == nil {
		command.Context = &apipb.RequestContext{}
	}
	command.Context.RequestId = fmt.Sprintf("desktop-media-%d", id)
	command.Context.ApiVersion = &apipb.ApiVersion{Major: 1}
	params, err := internalprotocol.EncodeApplicationCommand(command)
	if err != nil {
		harness.t.Fatalf("encode desktop command: %v", err)
	}
	request, err := internalprotocol.EncodeRequestPayload(internalprotocol.Request{
		ID:     id,
		Method: "api.execute",
		Params: params,
	})
	if err != nil {
		harness.t.Fatalf("encode request: %v", err)
	}
	sendControlFrame(harness.t, harness.ctx, harness.control, 0, wire.TypeRequest, request)
	channel, typ, payload := recvControlFrame(harness.t, harness.ctx, harness.control)
	if channel != 0 || typ != wire.TypeResponse {
		harness.t.Fatalf("desktop command response channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeResponse)
	}
	response, err := internalprotocol.DecodeResponsePayload(payload)
	if err != nil {
		harness.t.Fatalf("decode response: %v", err)
	}
	result, err := internalprotocol.DecodeApplicationResult(response.Result)
	if err != nil {
		harness.t.Fatalf("decode application result: %v", err)
	}
	return result
}

func (harness *sessionDesktopMediaHarness) openDesktop(viewOnly bool) *apipb.DesktopSessionOpenResult {
	harness.t.Helper()
	result := harness.execute(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_DesktopSessionOpen{DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{
			ViewOnly:    viewOnly,
			Width:       1280,
			Height:      832,
			Fps:         30,
			BitrateKbps: 8000,
			Codecs:      []string{desktop.VideoCodecH264, desktop.VideoCodecH265},
		}},
	})
	if apiError := result.GetError(); apiError != nil {
		harness.t.Fatalf("desktop open failed: code=%s message=%s", apiError.GetCode(), apiError.GetMessage())
	}
	opened := result.GetDesktopSessionOpen()
	if opened == nil || opened.GetResource() == nil || len(opened.GetResource().GetOpaqueToken()) == 0 {
		harness.t.Fatalf("desktop open result = %+v", opened)
	}
	return opened
}

func (harness *sessionDesktopMediaHarness) openStream(token []byte) transport.MessageStream {
	harness.t.Helper()
	stream, err := harness.client.OpenStream(harness.ctx, transport.StreamSpec{
		StreamID:     fmt.Sprintf("desktop-media-stream-%d", harness.nextID.Add(1)),
		ResourceKind: resourceKindDesktopSession,
		OpaqueToken:  append([]byte(nil), token...),
	})
	if err != nil {
		harness.t.Fatalf("open desktop resource stream: %v", err)
	}
	return stream
}

func (harness *sessionDesktopMediaHarness) sendFrame(stream transport.MessageStream, channel uint16, typ uint8, payload []byte) {
	harness.t.Helper()
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		harness.t.Fatalf("encode resource frame: %v", err)
	}
	if err := stream.Send(harness.ctx, frame); err != nil {
		harness.t.Fatalf("send resource frame: %v", err)
	}
}

func (harness *sessionDesktopMediaHarness) expectControlUsable() {
	harness.t.Helper()
	payload, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
	if err != nil {
		harness.t.Fatalf("encode hello: %v", err)
	}
	sendControlFrame(harness.t, harness.ctx, harness.control, 0, wire.TypeHello, payload)
	channel, typ, _ := recvControlFrame(harness.t, harness.ctx, harness.control)
	if channel != 0 || typ != wire.TypeError {
		harness.t.Fatalf("control after desktop media failure channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeError)
	}
}

func assertDesktopMediaFrame(t *testing.T, got, want transport.MediaFrame) {
	t.Helper()
	if got.Track != want.Track ||
		got.FrameID != want.FrameID ||
		got.Codec != want.Codec ||
		got.IsKeyframe != want.IsKeyframe ||
		got.Flags != want.Flags ||
		!got.Timestamp.Equal(want.Timestamp) ||
		string(got.Data) != string(want.Data) {
		t.Fatalf("media frame = %+v, want %+v", got, want)
	}
}

func waitDesktopMediaSinkReady(t *testing.T, sink desktop.MediaSink, ctx context.Context) error {
	t.Helper()
	if sink == nil {
		t.Fatal("desktop media sink is nil")
	}
	waiter, ok := sink.(interface {
		WaitReady(context.Context) error
	})
	if !ok {
		t.Fatalf("desktop media sink %T does not implement WaitReady", sink)
	}
	return waiter.WaitReady(ctx)
}

func TestSessionDesktopMediaForwardsCompleteFramesAndViewOnly(t *testing.T) {
	media := &sessionDesktopTestMedia{}
	service := &sessionDesktopTestService{}
	harness := newSessionDesktopMediaHarness(t, service, func(context.Context) (transport.MediaSession, error) {
		return media, nil
	})

	opened := harness.openDesktop(false)
	if opened.GetOffer() != "" {
		t.Fatalf("Session-mode desktop open returned SDP offer %q", opened.GetOffer())
	}
	token := opened.GetResource().GetOpaqueToken()
	binding := harness.access.bindingForToken(token)
	if binding == nil {
		t.Fatal("desktop open did not publish a binding")
	}
	stream := harness.openStream(token)
	defer stream.Close()

	harness.sendFrame(stream, binding.clientChannel, wire.TypeDesktopReady, []byte("media"))
	capture := service.currentCapture()
	if capture == nil {
		t.Fatal("desktop service did not create a capture session")
	}
	startCtx, startCancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer startCancel()
	if err := capture.waitStarted(startCtx); err != nil {
		t.Fatalf("desktop capture WaitReady: %v", err)
	}
	sink := service.currentSink()
	if sink == nil {
		t.Fatal("desktop service did not retain the media sink")
	}
	readyCtx, readyCancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer readyCancel()
	if err := waitDesktopMediaSinkReady(t, sink, readyCtx); err != nil {
		t.Fatalf("desktop media sink WaitReady: %v", err)
	}
	if targetCalls, backpressureCalls := media.callbackRegistrations(); targetCalls != 1 || backpressureCalls != 1 {
		t.Fatalf("media callbacks registered target=%d backpressure=%d, want 1/1", targetCalls, backpressureCalls)
	}

	h264Frame := transport.MediaFrame{
		Track:      transport.MediaTrackVideo,
		FrameID:    41,
		Codec:      desktop.VideoCodecH264,
		IsKeyframe: true,
		Flags:      0x102,
		Timestamp:  time.Unix(1700000000, 123456789).UTC(),
		Data:       []byte{0x00, 0x00, 0x00, 0x01, 0x67, 0x42, 0x00, 0x1f, 0x00, 0x00, 0x00, 0x01, 0x65, 0x88},
	}
	h265Frame := transport.MediaFrame{
		Track:      transport.MediaTrackVideo,
		FrameID:    42,
		Codec:      desktop.VideoCodecH265,
		IsKeyframe: false,
		Flags:      0x201,
		Timestamp:  time.Unix(1700000001, 987654321).UTC(),
		Data:       []byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01, 0x0c, 0x01, 0x00, 0x00, 0x00, 0x01, 0x02, 0x01, 0xd0},
	}
	audioFrame := transport.MediaFrame{
		Track:     transport.MediaTrackAudio,
		FrameID:   43,
		Codec:     "opus",
		Timestamp: time.Unix(1700000001, 500000000).UTC(),
		Data:      []byte{0xf8, 0xff, 0xfe},
	}
	cursorFrame := transport.MediaFrame{
		Track:     transport.MediaTrackCursor,
		FrameID:   44,
		Codec:     "cursor-json",
		Timestamp: time.Unix(1700000001, 750000000).UTC(),
		Data:      []byte(`{"type":"cursorStyle","style":"arrow"}`),
	}
	if err := sink.SendFrame(harness.ctx, h264Frame); err != nil {
		t.Fatalf("send H.264 frame: %v", err)
	}
	if err := sink.SendFrame(harness.ctx, h265Frame); err != nil {
		t.Fatalf("send H.265 frame: %v", err)
	}
	if err := sink.SendFrame(harness.ctx, audioFrame); err != nil {
		t.Fatalf("send audio frame: %v", err)
	}
	if err := sink.SendFrame(harness.ctx, cursorFrame); err != nil {
		t.Fatalf("send cursor frame: %v", err)
	}
	frames := media.framesSnapshot()
	if len(frames) != 4 {
		t.Fatalf("media frames = %d, want 4", len(frames))
	}
	assertDesktopMediaFrame(t, frames[0], h264Frame)
	assertDesktopMediaFrame(t, frames[1], h265Frame)
	assertDesktopMediaFrame(t, frames[2], audioFrame)
	assertDesktopMediaFrame(t, frames[3], cursorFrame)

	// Capture-side feedback is delegated in both directions.
	resource, ok := binding.local.(*desktopResource)
	if !ok {
		t.Fatalf("desktop binding local = %T, want *desktopResource", binding.local)
	}
	resource.SetBitrate(1_500_000)
	if got := media.bitratesSnapshot(); len(got) != 1 || got[0] != 1_500_000 {
		t.Fatalf("media target bitrates = %v, want [1500000]", got)
	}
	media.emitTargetBitrate(2_500_000)
	if got := capture.targetBitratesSnapshot(); len(got) != 1 || got[0] != 2_500_000 {
		t.Fatalf("capture target bitrates = %v, want [2500000]", got)
	}
	media.emitBackpressure(true)
	if got := capture.backpressureSnapshot(); len(got) != 1 || !got[0] {
		t.Fatalf("capture backpressure = %v, want [true]", got)
	}
	resource.RequestKeyframe()
	if got := capture.keyframeCount(); got != 1 {
		t.Fatalf("capture keyframe requests = %d, want 1", got)
	}
	if got := media.keyframeCount(); got != 0 {
		t.Fatalf("media keyframe requests = %d, want 0 (request goes to capture)", got)
	}
	// Peer keyframe recovery requests arriving on the Session media channel are
	// forwarded to capture as well.
	media.emitKeyframeRequest()
	if got := capture.keyframeCount(); got != 2 {
		t.Fatalf("capture keyframe requests after peer request = %d, want 2", got)
	}

	// Runtime view-only keeps the desktop binding and media stream alive.
	if err := harness.access.SetViewOnly(true); err != nil {
		t.Fatalf("SetViewOnly(true): %v", err)
	}
	if got := capture.viewOnlySnapshot(); len(got) != 1 || !got[0] {
		t.Fatalf("capture view-only calls = %v, want [true]", got)
	}
	if media.closeCount() != 0 {
		t.Fatal("SetViewOnly(true) closed the Session media")
	}
	if harness.access.bindingForToken(token) == nil {
		t.Fatal("SetViewOnly(true) retired the desktop binding")
	}
	postViewOnlyFrame := transport.MediaFrame{
		Track:     transport.MediaTrackVideo,
		FrameID:   45,
		Codec:     desktop.VideoCodecH264,
		Timestamp: time.Unix(1700000002, 0).UTC(),
		Data:      []byte{0x00, 0x00, 0x00, 0x01, 0x41, 0x9a},
	}
	if err := sink.SendFrame(harness.ctx, postViewOnlyFrame); err != nil {
		t.Fatalf("send frame after view-only: %v", err)
	}
	if got := len(media.framesSnapshot()); got != 5 {
		t.Fatalf("media frames after view-only = %d, want 5", got)
	}

	// A grant that is view-only by policy cannot be upgraded by a live command.
	harness.access.applyRemoteInfo(sessions.RemoteSessionInfo{
		SessionID: "desktop-media-view-only",
		GrantID:   "desktop-media-view-only-grant",
		Level:     remoteauth.AccessLevelViewOnly,
	})
	if err := harness.access.SetViewOnly(false); err != nil {
		t.Fatalf("SetViewOnly(false): %v", err)
	}
	if !harness.access.isViewOnly() {
		t.Fatal("SetViewOnly(false) upgraded a view-only grant")
	}
	if got := capture.viewOnlySnapshot(); len(got) != 2 || !got[0] || !got[1] {
		t.Fatalf("capture view-only calls = %v, want [true true]", got)
	}
	if media.closeCount() != 0 {
		t.Fatal("view-only grant update closed the Session media")
	}

	// Resource retirement closes capture and media exactly once.
	if err := harness.access.CloseWithReason(sessions.CloseReasonAuthRevoked); err != nil {
		t.Fatalf("CloseWithReason: %v", err)
	}
	captureCloseDeadline := time.Now().Add(sessionResourceTimeout)
	for capture.closeCount() != 1 && time.Now().Before(captureCloseDeadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := capture.closeCount(); got != 1 {
		t.Fatalf("capture close calls = %d, want 1", got)
	}
	if got := media.closeCount(); got != 1 {
		t.Fatalf("media close calls = %d, want 1", got)
	}
	if got := harness.access.transportSession.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("transport Session close reason = %s, want auth_revoked", got)
	}
	if err := harness.access.CloseWithReason(sessions.CloseReasonNormal); err != nil {
		t.Fatalf("second CloseWithReason: %v", err)
	}
	if capture.closeCount() != 1 || media.closeCount() != 1 {
		t.Fatalf("resources closed twice: capture=%d media=%d", capture.closeCount(), media.closeCount())
	}
	if err := waitServeSession(t, harness.done); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("ServeSession after CloseWithReason = %v", err)
	}
}

func TestSessionDesktopMediaUnsupportedRetiresDesktopOnly(t *testing.T) {
	service := &sessionDesktopTestService{}
	var acceptCalls atomic.Int32
	harness := newSessionDesktopMediaHarness(t, service, func(context.Context) (transport.MediaSession, error) {
		acceptCalls.Add(1)
		return nil, transport.ErrMediaUnsupported
	})

	opened := harness.openDesktop(false)
	token := opened.GetResource().GetOpaqueToken()
	binding := harness.access.bindingForToken(token)
	if binding == nil {
		t.Fatal("desktop open did not publish a binding")
	}
	stream := harness.openStream(token)

	recvCtx, cancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer cancel()
	if _, err := stream.Recv(recvCtx); !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("desktop stream Recv = %v, want ErrStreamReset", err)
	}
	waitForCondition(t, "desktop binding release", func() bool {
		return harness.access.bindingForToken(token) == nil
	})
	capture := service.currentCapture()
	if capture == nil {
		t.Fatal("desktop service did not create a capture session")
	}
	waitForCondition(t, "desktop capture release", func() bool {
		return capture.closeCount() == 1
	})
	if got := acceptCalls.Load(); got != 1 {
		t.Fatalf("AcceptMedia calls = %d, want 1", got)
	}
	readyCtx, readyCancel := context.WithTimeout(harness.ctx, sessionResourceTimeout)
	defer readyCancel()
	if err := waitDesktopMediaSinkReady(t, service.currentSink(), readyCtx); !errors.Is(err, transport.ErrMediaUnsupported) {
		t.Fatalf("desktop media WaitReady = %v, want ErrMediaUnsupported", err)
	}
	harness.expectControlUsable()
}

func TestSessionDesktopMediaAcceptCancelledOnClose(t *testing.T) {
	service := &sessionDesktopTestService{}
	acceptStarted := make(chan struct{})
	var startOnce sync.Once
	harness := newSessionDesktopMediaHarness(t, service, func(ctx context.Context) (transport.MediaSession, error) {
		startOnce.Do(func() { close(acceptStarted) })
		<-ctx.Done()
		return nil, ctx.Err()
	})

	opened := harness.openDesktop(false)
	token := opened.GetResource().GetOpaqueToken()
	_ = harness.openStream(token)
	select {
	case <-acceptStarted:
	case <-time.After(sessionResourceTimeout):
		t.Fatal("AcceptMedia was not started")
	}

	// The blocked media accept must not stall the control stream or the
	// resource acceptor.
	harness.expectControlUsable()

	closed := make(chan error, 1)
	go func() {
		closed <- harness.access.CloseWithReason(sessions.CloseReasonAuthRevoked)
	}()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("CloseWithReason: %v", err)
		}
	case <-time.After(sessionResourceTimeout):
		t.Fatal("CloseWithReason blocked on a cancelled AcceptMedia")
	}
	capture := service.currentCapture()
	if capture == nil {
		t.Fatal("desktop service did not create a capture session")
	}
	waitForCondition(t, "desktop capture release after accept cancel", func() bool {
		return capture.closeCount() == 1
	})
}
