package server

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	apimapping "github.com/anytty/anytty/api_mapping"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
)

const (
	// Bound SCTP send-queue backlog so high bitrate or high latency cannot
	// turn into multi-second bufferbloat. A 100 Mbps H.265 IDR can be ~700 KiB
	// by itself, so a 512 KiB P-frame threshold made every first P-frame after
	// an IDR look congested: the access server then dropped the whole GOP and
	// requested another IDR every second. Keep P-frame headroom above a normal
	// high-bitrate IDR while still bounding queued latency.
	mediaPFrameMaxBuffered      uint64 = 2 << 20
	mediaKeyframeMaxBuffered    uint64 = 4 << 20
	mediaCleanBuffered          uint64 = 512 << 10
	reliablePFrameMaxBuffered   uint64 = 256 << 10
	reliableKeyframeMaxBuffered uint64 = 1 << 20

	desktopKeyframeReqCooldown = time.Second
	desktopCongestCooldown     = 1500 * time.Millisecond
	desktopCleanSignalInterval = 2 * time.Second

	// desktopMediaAttachTimeout bounds how long capture waits for the Session
	// media endpoint after the client reports the desktop resource is ready.
	// transport.Session.AcceptMedia normally returns immediately because a
	// WebRTC peer exposes one media channel; the bound only protects capture
	// from a broken adapter that never attaches.
	desktopMediaAttachTimeout = 15 * time.Second
)

// desktopResource is the access-session binding for one endpoint desktop
// capture. Video and input travel on the same authenticated resource stream as
// terminal/file data; it does not own a second WebRTC peer.
type desktopResource struct {
	owner   *session
	channel uint16
	session desktop.EndpointSession
	codec   string

	mu                    sync.Mutex
	useMedia              bool
	droppingUntilKeyframe bool
	lastKeyframeReqAt     time.Time
	lastCongestSignalAt   time.Time
	lastCleanSignalAt     time.Time
	mediaErrCount         int
	active                atomic.Bool

	// Session mode owns one transport.MediaSession instead of the legacy raw
	// media channel. mediaReady is closed exactly once after AcceptMedia
	// succeeds or fails so capture's WaitReady can never block forever.
	media            sharedtransport.MediaSession
	mediaReady       chan struct{}
	mediaReadyClosed bool
	mediaErr         error
	mediaClosed      bool
	closeOnce        sync.Once

	onTargetBitrate func(int64)
	onBackpressure  func(bool)
}

var _ desktop.MediaSink = (*desktopResource)(nil)

// markActive records that the binding is published and accounts for it in the
// session projection exactly once.
func (resource *desktopResource) markActive() {
	if resource == nil || resource.owner == nil || !resource.active.CompareAndSwap(false, true) {
		return
	}
	resource.owner.retainDesktopResource()
}

// releaseActive clears the desktop projection contribution exactly once, even
// when close and stream retirement race.
func (resource *desktopResource) releaseActive() {
	if resource == nil || resource.owner == nil || !resource.active.CompareAndSwap(true, false) {
		return
	}
	resource.owner.releaseDesktopResource()
}

func (resource *desktopResource) HandleFrame(ctx context.Context, typ uint8, payload []byte) (bool, error) {
	if resource == nil || resource.session == nil {
		return true, desktop.ErrEndpointUnavailable
	}
	switch typ {
	case wire.TypeDesktopReady:
		useMedia := string(payload) == "media"
		resource.mu.Lock()
		resource.useMedia = useMedia
		resource.mu.Unlock()
		log.Printf("desktop endpoint media mode=%t", useMedia)
		if err := resource.session.Start(ctx); err != nil {
			return true, err
		}
		return false, nil
	case wire.TypeDesktopInput:
		if resource.owner.isViewOnly() {
			return false, resource.owner.requireFullAccess()
		}
		input, ok := resource.session.(desktop.EndpointInput)
		if !ok {
			return false, errors.New("desktop endpoint does not accept stream input")
		}
		input.HandleInput(payload)
		return false, nil
	case wire.TypeClosed:
		if len(payload) != 0 {
			return false, errors.New("desktop close payload must be empty")
		}
		return true, resource.Close()
	default:
		return false, fmt.Errorf("unsupported desktop stream frame type %d", typ)
	}
}

// SendFrame implements desktop.MediaSink. Session mode forwards every complete
// neutral frame (video, audio, cursor) to transport.MediaSession. The legacy
// raw access stream keeps its historical behavior: video may take the
// unordered media channel, host control frames and raw audio stay on the
// resource channel.
func (resource *desktopResource) SendFrame(ctx context.Context, frame sharedtransport.MediaFrame) error {
	if resource == nil {
		return desktop.ErrEndpointUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if resource.sessionMode() {
		media := resource.mediaSession()
		if media == nil {
			return fmt.Errorf("desktop: media session is not attached: %w", sharedtransport.ErrMediaUnsupported)
		}
		return media.SendFrame(ctx, frame)
	}
	switch frame.Track {
	case sharedtransport.MediaTrackVideo:
		return resource.SendVideo(frame.Data)
	case sharedtransport.MediaTrackAudio:
		return resource.SendAudio(frame.Data)
	case sharedtransport.MediaTrackCursor:
		return resource.SendControl(frame.Data)
	default:
		return nil
	}
}

// sessionMode reports whether this resource is served by transport.Session.
// The legacy raw path leaves owner.conn set and owner.transportSession nil.
func (resource *desktopResource) sessionMode() bool {
	return resource != nil && resource.owner != nil && resource.owner.transportSession != nil
}

// beginMediaAttach prepares the readiness gate before the accept goroutine is
// started. It is idempotent and safe to call from the resource acceptor.
func (resource *desktopResource) beginMediaAttach() {
	if resource == nil {
		return
	}
	resource.mu.Lock()
	if resource.mediaReady == nil {
		resource.mediaReady = make(chan struct{})
	}
	resource.mu.Unlock()
}

// signalMediaReady publishes the media attach result at most once. The first
// error wins so a concurrent Close cannot mask the real AcceptMedia failure.
func (resource *desktopResource) signalMediaReady(err error) {
	if resource == nil {
		return
	}
	resource.mu.Lock()
	if resource.mediaReady == nil {
		resource.mediaReady = make(chan struct{})
	}
	if resource.mediaErr == nil && err != nil {
		resource.mediaErr = err
	}
	if resource.mediaReadyClosed {
		resource.mu.Unlock()
		return
	}
	resource.mediaReadyClosed = true
	ready := resource.mediaReady
	resource.mu.Unlock()
	close(ready)
}

// attachMedia records the Session media endpoint and wires its feedback
// callbacks. The callbacks are stable methods so they are installed exactly
// once per media session even when capture registers its handlers before or
// after attach.
func (resource *desktopResource) attachMedia(media sharedtransport.MediaSession) {
	if resource == nil {
		if media != nil {
			_ = media.Close()
		}
		return
	}
	if media == nil {
		resource.signalMediaReady(errors.New("desktop: media session is nil"))
		return
	}
	resource.mu.Lock()
	if resource.mediaClosed || resource.media != nil {
		resource.mu.Unlock()
		// Capture/resource retirement won the race with AcceptMedia; the
		// accepted media endpoint must still be released exactly here.
		_ = media.Close()
		return
	}
	resource.media = media
	resource.mu.Unlock()

	media.OnTargetBitrate(resource.handleTargetBitrate)
	media.OnBackpressure(resource.handleBackpressure)
	// Session media delivers peer keyframe recovery requests as control
	// messages. Forward them to capture so repeated queue drops can actually
	// produce a fresh IDR. The callback is optional for non-datachannel
	// adapters.
	if probe, ok := media.(interface{ OnKeyframeRequest(func()) }); ok {
		probe.OnKeyframeRequest(resource.RequestKeyframe)
	}
	resource.signalMediaReady(nil)
}

// failMedia publishes an AcceptMedia failure to capture's WaitReady without
// taking any resource lock across blocking transport I/O.
func (resource *desktopResource) failMedia(err error) {
	if err == nil {
		err = errors.New("desktop: media attach failed")
	}
	resource.signalMediaReady(err)
}

func (resource *desktopResource) mediaSession() sharedtransport.MediaSession {
	if resource == nil {
		return nil
	}
	resource.mu.Lock()
	media := resource.media
	resource.mu.Unlock()
	return media
}

func (resource *desktopResource) handleTargetBitrate(bps int64) {
	if resource == nil {
		return
	}
	resource.mu.Lock()
	callback := resource.onTargetBitrate
	resource.mu.Unlock()
	if callback != nil {
		callback(bps)
	}
}

func (resource *desktopResource) handleBackpressure(congested bool) {
	if resource == nil {
		return
	}
	resource.mu.Lock()
	callback := resource.onBackpressure
	resource.mu.Unlock()
	if callback != nil {
		callback(congested)
	}
}

// WaitReady blocks until the Session media endpoint is attached. The legacy raw
// path already has its transport by the time capture starts, so it returns
// immediately. Session mode is bounded both by ctx and by
// desktopMediaAttachTimeout.
func (resource *desktopResource) WaitReady(ctx context.Context) error {
	if resource == nil {
		return desktop.ErrEndpointUnavailable
	}
	if !resource.sessionMode() {
		return nil
	}
	resource.beginMediaAttach()
	resource.mu.Lock()
	ready := resource.mediaReady
	resource.mu.Unlock()

	timer := time.NewTimer(desktopMediaAttachTimeout)
	defer timer.Stop()
	select {
	case <-ready:
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return fmt.Errorf("desktop: timed out waiting for media session: %w", context.DeadlineExceeded)
	}

	resource.mu.Lock()
	err := resource.mediaErr
	attached := resource.media != nil
	resource.mu.Unlock()
	if err != nil {
		return err
	}
	if !attached {
		return desktop.ErrEndpointUnavailable
	}
	return nil
}

// RequestKeyframe forwards a transport recovery request to the capture side.
func (resource *desktopResource) RequestKeyframe() {
	if resource == nil || resource.session == nil {
		return
	}
	if ctrl, ok := resource.session.(desktop.EndpointCongestion); ok {
		ctrl.RequestKeyframe()
	}
}

// SetBitrate forwards the encoder target to the Session media endpoint. The
// legacy raw path has no transport bitrate control surface and stays a no-op.
func (resource *desktopResource) SetBitrate(bps int64) {
	if resource == nil || !resource.sessionMode() {
		return
	}
	if media := resource.mediaSession(); media != nil {
		media.SetBitrate(bps)
	}
}

// OnTargetBitrate registers the capture-side encoder callback.
func (resource *desktopResource) OnTargetBitrate(callback func(int64)) {
	if resource == nil {
		return
	}
	resource.mu.Lock()
	resource.onTargetBitrate = callback
	resource.mu.Unlock()
}

// OnBackpressure registers the capture-side congestion callback.
func (resource *desktopResource) OnBackpressure(callback func(bool)) {
	if resource == nil {
		return
	}
	resource.mu.Lock()
	resource.onBackpressure = callback
	resource.mu.Unlock()
}

func (resource *desktopResource) mediaChannel() sharedtransport.MediaChannel {
	if resource == nil || resource.owner == nil || resource.owner.conn == nil {
		return nil
	}
	provider, ok := resource.owner.conn.(interface {
		MediaChannel() sharedtransport.MediaChannel
	})
	if !ok {
		return nil
	}
	return provider.MediaChannel()
}

func (resource *desktopResource) notifyCongestion(congested, requestKeyframe bool) {
	now := time.Now()
	var sendKeyframe, sendCongestion bool
	resource.mu.Lock()
	if requestKeyframe && (resource.lastKeyframeReqAt.IsZero() || now.Sub(resource.lastKeyframeReqAt) >= desktopKeyframeReqCooldown) {
		resource.lastKeyframeReqAt = now
		sendKeyframe = true
	}
	if congested {
		if resource.lastCongestSignalAt.IsZero() || now.Sub(resource.lastCongestSignalAt) >= desktopCongestCooldown {
			resource.lastCongestSignalAt = now
			sendCongestion = true
		}
	} else {
		if resource.lastCleanSignalAt.IsZero() || now.Sub(resource.lastCleanSignalAt) >= desktopCleanSignalInterval {
			resource.lastCleanSignalAt = now
			sendCongestion = true
		}
	}
	sess := resource.session
	backpressure := resource.onBackpressure
	resource.mu.Unlock()

	if sendCongestion && backpressure != nil {
		backpressure(congested)
	}
	ctrl, ok := sess.(desktop.EndpointCongestion)
	if !ok || ctrl == nil {
		return
	}
	if sendCongestion {
		ctrl.ReportTransportBackpressure(congested)
	}
	if sendKeyframe {
		ctrl.RequestKeyframe()
	}
}

func (resource *desktopResource) SendVideo(payload []byte) error {
	if resource == nil || resource.owner == nil || resource.channel == 0 {
		return desktop.ErrEndpointUnavailable
	}
	if len(payload) == 0 {
		return nil
	}
	if len(payload) > wire.MaxFrameSize {
		log.Printf("anytty desktop dropping oversized video frame size=%d max=%d", len(payload), wire.MaxFrameSize)
		resource.mu.Lock()
		resource.droppingUntilKeyframe = true
		resource.mu.Unlock()
		resource.notifyCongestion(true, true)
		return nil
	}

	isKeyframe := desktop.ContainsKeyframe(resource.codec, payload)
	resource.mu.Lock()
	useMedia := resource.useMedia
	dropping := resource.droppingUntilKeyframe
	if dropping {
		if !isKeyframe {
			resource.mu.Unlock()
			resource.notifyCongestion(true, true)
			return nil
		}
		resource.droppingUntilKeyframe = false
	}
	resource.mu.Unlock()

	if useMedia {
		if media := resource.mediaChannel(); media != nil {
			buffered := media.BufferedAmount()
			limit := mediaPFrameMaxBuffered
			if isKeyframe {
				limit = mediaKeyframeMaxBuffered
			}
			if buffered > limit {
				resource.mu.Lock()
				resource.droppingUntilKeyframe = true
				resource.mu.Unlock()
				resource.notifyCongestion(true, true)
				return nil
			}
			if err := media.Send(payload); err == nil {
				resource.mu.Lock()
				resource.mediaErrCount = 0
				resource.mu.Unlock()
				if buffered <= mediaCleanBuffered {
					resource.notifyCongestion(false, false)
				}
				return nil
			} else {
				permanent := errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe)
				resource.mu.Lock()
				resource.mediaErrCount++
				errCount := resource.mediaErrCount
				if permanent || errCount >= 3 {
					resource.useMedia = false
				}
				resource.droppingUntilKeyframe = true
				resource.mu.Unlock()
				if permanent || errCount >= 3 {
					log.Printf("anytty desktop media send failed (%d); falling back to reliable stream: %v", errCount, err)
				} else {
					log.Printf("anytty desktop transient media send error (%d); requesting recovery IDR: %v", errCount, err)
					resource.notifyCongestion(true, true)
					return nil
				}
			}
		}
	}

	// Reliable stream fallback: never allow unbounded queuing or fatal
	// ErrBackpressure stalls to tear down the desktop capture process.
	if reporter, ok := resource.owner.conn.(sharedtransport.OutboundBufferReporter); ok {
		buffered := reporter.OutboundBufferedAmount()
		limit := reliablePFrameMaxBuffered
		if isKeyframe {
			limit = reliableKeyframeMaxBuffered
		}
		if buffered > limit {
			resource.mu.Lock()
			resource.droppingUntilKeyframe = true
			resource.mu.Unlock()
			resource.notifyCongestion(true, true)
			return nil
		}
	}
	err := resource.owner.sendFrame(resource.channel, wire.TypeDesktopVideo, payload)
	if errors.Is(err, datachannel.ErrBackpressure) {
		resource.mu.Lock()
		resource.droppingUntilKeyframe = true
		resource.mu.Unlock()
		resource.notifyCongestion(true, true)
		return nil
	}
	if err == nil {
		resource.notifyCongestion(false, false)
	}
	return err
}

func (resource *desktopResource) SendControl(payload []byte) error {
	if resource == nil || resource.owner == nil || resource.channel == 0 {
		return desktop.ErrEndpointUnavailable
	}
	return resource.owner.sendFrame(resource.channel, wire.TypeDesktopControl, payload)
}

// SendAudio is a no-op until the desktop audio capture path is wired to the
// unified stream. Windows currently captures video only.
func (resource *desktopResource) SendAudio([]byte) error { return nil }

func (resource *desktopResource) Done() <-chan struct{} {
	if resource == nil || resource.session == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return resource.session.Done()
}

// Close releases capture and the Session media endpoint exactly once. Callers
// may race resource retirement, stream EOF and CloseWithReason; the first close
// owns both resources and every later call is a no-op.
func (resource *desktopResource) Close() error {
	if resource == nil {
		return nil
	}
	var errs []error
	resource.closeOnce.Do(func() {
		resource.signalMediaReady(errors.New("desktop: resource is closed"))

		resource.mu.Lock()
		resource.mediaClosed = true
		media := resource.media
		resource.media = nil
		capture := resource.session
		resource.mu.Unlock()

		if capture != nil {
			errs = append(errs, capture.Close())
		}
		if media != nil {
			errs = append(errs, media.Close())
		}
	})
	return errors.Join(errs...)
}

// executeDesktop routes the authenticated desktop signaling commands to the
// endpoint-owned service. Resource release, access session end and grant
// revocation all close the capture through the normal stream binding lifecycle.
func (session *session) executeDesktop(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	if err := apimapping.ValidateDesktopCommand(command); err != nil {
		return nil, &routeError{apiError: apimapping.ErrorToProto(err, false)}
	}
	service := session.server.cfg.Desktop
	if service == nil {
		return nil, desktopRouteError(desktop.ErrEndpointUnavailable)
	}
	switch value := command.GetCommand().(type) {
	case *apipb.CommandEnvelope_DesktopSessionOpen:
		return session.openDesktop(ctx, service, command, value.DesktopSessionOpen)
	case *apipb.CommandEnvelope_DesktopSessionAnswer:
		binding, resource, err := session.desktopBinding(value.DesktopSessionAnswer.GetResource().GetOpaqueToken())
		if err != nil {
			return nil, err
		}
		if err := resource.session.Start(ctx); err != nil {
			session.retireBinding(binding)
			return nil, desktopRouteError(err)
		}
		return acknowledgeEnvelope(command), nil
	case *apipb.CommandEnvelope_DesktopSessionControl:
		_, resource, err := session.desktopBinding(value.DesktopSessionControl.GetResource().GetOpaqueToken())
		if err != nil {
			return nil, err
		}
		if err := resource.session.SetViewOnly(value.DesktopSessionControl.GetViewOnly()); err != nil {
			return nil, desktopRouteError(err)
		}
		return acknowledgeEnvelope(command), nil
	case *apipb.CommandEnvelope_DesktopSessionClose:
		binding, _, err := session.desktopBinding(value.DesktopSessionClose.GetResource().GetOpaqueToken())
		if err != nil {
			return nil, err
		}
		session.retireBinding(binding)
		return acknowledgeEnvelope(command), nil
	default:
		return nil, errUnsupportedCommand
	}
}

func (session *session) openDesktop(
	ctx context.Context,
	service desktop.EndpointService,
	command *apipb.CommandEnvelope,
	open *apipb.DesktopSessionOpenCommand,
) (*apipb.ResultEnvelope, error) {
	resource := &desktopResource{owner: session}
	viewOnly := open.GetViewOnly() || session.isViewOnly()
	capture, result, err := service.Open(ctx, desktop.OpenRequest{
		ViewOnly:    viewOnly,
		Width:       int(open.GetWidth()),
		Height:      int(open.GetHeight()),
		FPS:         int(open.GetFps()),
		BitrateKbps: int(open.GetBitrateKbps()),
		Codecs:      append([]string(nil), open.GetCodecs()...),
		DisplayID:   open.GetDisplayId(),
	}, resource)
	if err != nil {
		return nil, desktopRouteError(err)
	}
	resource.session = capture
	resource.codec = result.Codec
	channel, err := session.allocateLocalChannel()
	if err != nil {
		_ = capture.Close()
		return nil, &routeError{apiError: &apipb.ApiError{
			Code: apipb.ApiErrorCode_API_ERROR_CODE_RESOURCE_EXHAUSTED, Message: err.Error(), Retryable: true,
		}}
	}
	token := make([]byte, accessTokenBytes)
	if _, err := rand.Read(token); err != nil {
		_ = capture.Close()
		session.releaseLocalChannel(channel)
		return nil, desktopRouteError(fmt.Errorf("allocate desktop resource token: %w", err))
	}
	binary.BigEndian.PutUint16(token[:2], channel)
	resource.channel = channel
	binding := session.registerLocalBinding(apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION, token, channel, "", resource)
	resource.markActive()
	// The resource may already have reached Done before the binding was
	// published (the watcher retires the binding without observing markActive).
	// Recheck so a closed capture cannot leave DesktopActive stuck true.
	session.streamsMu.Lock()
	stillPublished := session.channels[channel] == binding
	session.streamsMu.Unlock()
	if !stillPublished {
		resource.releaseActive()
	}

	envelope := newResultEnvelope(command)
	envelope.Result = &apipb.ResultEnvelope_DesktopSessionOpen{DesktopSessionOpen: &apipb.DesktopSessionOpenResult{
		Resource: &apipb.ResourceHandle{
			OpaqueToken: append([]byte(nil), token...),
			Kind:        apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION,
			Session:     cloneSessionStamp(command.GetContext().GetSession()),
			Generation:  1,
		},
		Offer:             "",
		Width:             uint32(result.Width),
		Height:            uint32(result.Height),
		ViewOnly:          result.ViewOnly,
		Codec:             result.Codec,
		Displays:          desktopDisplayInfos(result.Displays),
		SelectedDisplayId: result.SelectedDisplayID,
	}}
	return envelope, nil
}

func desktopDisplayInfos(displays []desktop.DisplayInfo) []*apipb.DesktopDisplayInfo {
	if len(displays) == 0 {
		return nil
	}
	result := make([]*apipb.DesktopDisplayInfo, 0, len(displays))
	for _, display := range displays {
		result = append(result, &apipb.DesktopDisplayInfo{
			Id:          display.ID,
			Name:        display.Name,
			X:           int32(display.X),
			Y:           int32(display.Y),
			Width:       uint32(display.Width),
			Height:      uint32(display.Height),
			PixelWidth:  uint32(display.PixelWidth),
			PixelHeight: uint32(display.PixelHeight),
			Primary:     display.Primary,
			Scale:       display.Scale,
		})
	}
	return result
}

func (session *session) desktopBinding(token []byte) (*streamBinding, *desktopResource, error) {
	if len(token) == 0 {
		return nil, nil, desktopResourceNotBound()
	}
	binding := session.bindingForToken(token)
	if binding == nil || binding.kind != apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION || binding.local == nil {
		return nil, nil, desktopResourceNotBound()
	}
	resource, ok := binding.local.(*desktopResource)
	if !ok || resource == nil || resource.session == nil {
		return nil, nil, desktopResourceNotBound()
	}
	return binding, resource, nil
}

func desktopResourceNotBound() *routeError {
	return &routeError{apiError: &apipb.ApiError{
		Code: apipb.ApiErrorCode_API_ERROR_CODE_NOT_FOUND, Message: "desktop session resource is not bound",
	}}
}

func desktopRouteError(err error) *routeError {
	apiError := &apipb.ApiError{Message: err.Error()}
	switch {
	case errors.Is(err, desktop.ErrEndpointBusy):
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_CONFLICT
		apiError.Message = "endpoint already has an active desktop session"
	case errors.Is(err, desktop.ErrEndpointUnavailable):
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE
		apiError.Retryable = true
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_CANCELLED
	default:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_INVALID_REQUEST
	}
	return &routeError{apiError: apiError}
}
