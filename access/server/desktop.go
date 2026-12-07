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
}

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
		if err := resource.session.SetAnswer(ctx, ""); err != nil {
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
	resource.mu.Unlock()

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

func (resource *desktopResource) Close() error {
	if resource == nil || resource.session == nil {
		return nil
	}
	return resource.session.Close()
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
		if err := resource.session.SetAnswer(ctx, value.DesktopSessionAnswer.GetAnswer()); err != nil {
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
	capture, offer, err := service.Open(ctx, desktop.EndpointOpenRequest{
		ViewOnly:    viewOnly,
		Width:       int(open.GetWidth()),
		Height:      int(open.GetHeight()),
		FPS:         int(open.GetFps()),
		BitrateKbps: int(open.GetBitrateKbps()),
		Codecs:      append([]string(nil), open.GetCodecs()...),
		DisplayID:   open.GetDisplayId(),
		StreamSink:  resource,
	})
	if err != nil {
		return nil, desktopRouteError(err)
	}
	resource.session = capture
	resource.codec = offer.Codec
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
		Offer:             offer.SDP,
		Width:             uint32(offer.Width),
		Height:            uint32(offer.Height),
		ViewOnly:          offer.ViewOnly,
		Codec:             offer.Codec,
		Displays:          desktopDisplayInfos(offer.Displays),
		SelectedDisplayId: offer.SelectedDisplayID,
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
	session.streamsMu.Lock()
	binding := session.tokens[string(token)]
	session.streamsMu.Unlock()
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
