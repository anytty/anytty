package server

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	apimapping "github.com/anytty/anytty/api_mapping"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

const (
	// desktopMediaAttachTimeout bounds how long capture waits for the Session
	// media endpoint after the client reports the desktop resource is ready.
	// transport.Session.AcceptMedia normally returns immediately because a
	// WebRTC peer exposes one media channel; the bound only protects capture
	// from a broken adapter that never attaches.
	desktopMediaAttachTimeout = 15 * time.Second

	// Two-tier low-latency backpressure for desktop media (applies to both
	// QUIC and WebRTC MediaSessions):
	//  - Soft warning (384 KiB): gently reduce encoder bitrate early without
	//    dropping frames or forcing a large IDR.
	//  - Hard fast-forward cap (1.5-3 MiB P-frame / 3-6 MiB IDR, scaled by
	//    active target bitrate): absorb normal 2K60 BDP cleanly without
	//    false 14<->50 FPS drops, and only skip a genuinely stalled GOP.
	desktopMediaWarnBuffered           uint64 = 384 << 10
	desktopMediaPFrameMaxBuffered      uint64 = 1536 << 10
	desktopMediaPFrameMaxBufferedCap   uint64 = 3072 << 10
	desktopMediaKeyframeMaxBuffered    uint64 = 3072 << 10
	desktopMediaCleanBuffered          uint64 = 192 << 10
	desktopKeyframeReqCooldown                = 1200 * time.Millisecond
	desktopCongestCooldown                    = 1200 * time.Millisecond
	desktopCleanSignalInterval                = 2 * time.Second
)

// activeDesktopEntry tracks the single endpoint desktop binding owned by a
// Server so a reconnecting owner or same-session reopen can cleanly retire a
// stale binding instead of failing with ErrEndpointBusy.
type activeDesktopEntry struct {
	owner    *session
	binding  *streamBinding
	resource *desktopResource
}

func (server *Server) currentActiveDesktop() *activeDesktopEntry {
	if server == nil {
		return nil
	}
	server.activeDesktopMu.Lock()
	entry := server.activeDesktop
	server.activeDesktopMu.Unlock()
	return entry
}

func (server *Server) setActiveDesktop(entry *activeDesktopEntry) {
	if server == nil || entry == nil || entry.resource == nil {
		return
	}
	server.activeDesktopMu.Lock()
	if !entry.resource.isClosed() {
		server.activeDesktop = entry
	}
	server.activeDesktopMu.Unlock()
}

func (server *Server) clearActiveDesktop(resource *desktopResource) {
	if server == nil || resource == nil {
		return
	}
	server.activeDesktopMu.Lock()
	if server.activeDesktop != nil && server.activeDesktop.resource == resource {
		server.activeDesktop = nil
	}
	server.activeDesktopMu.Unlock()
}

// canPreemptDesktop decides whether an incoming DesktopSessionOpen may replace
// an existing server-tracked desktop binding. Dead sessions, same-session
// reopens, same principal/grant reconnects, and persistent full-access owners
// may take over cleanly; ephemeral/view-only guests cannot displace another
// active user's desktop session.
func canPreemptDesktop(existing *activeDesktopEntry, incoming *session) bool {
	if existing == nil || existing.owner == nil || existing.binding == nil || existing.resource == nil {
		return true
	}
	if incoming == nil {
		return false
	}
	if existing.owner == incoming {
		return true
	}
	if existing.owner.lifetimeContext().Err() != nil || existing.resource.isClosed() {
		return true
	}
	select {
	case <-existing.resource.Done():
		return true
	default:
	}

	existingInfo := existing.owner.Info()
	incomingInfo := incoming.Info()
	if incomingInfo.PrincipalID != "" && incomingInfo.PrincipalID == existingInfo.PrincipalID {
		return true
	}
	if incomingInfo.GrantID != "" && incomingInfo.GrantID == existingInfo.GrantID {
		return true
	}
	if incomingInfo.GrantID == "" && existingInfo.GrantID == "" && incomingInfo.PrincipalID == "" && existingInfo.PrincipalID == "" {
		return true
	}
	if !incoming.isViewOnly() && incomingInfo.Mode != remoteauth.GrantModeEphemeral {
		return true
	}
	return false
}

func (resource *desktopResource) isClosed() bool {
	if resource == nil {
		return true
	}
	resource.mu.Lock()
	closed := resource.mediaClosed
	resource.mu.Unlock()
	return closed
}

// desktopResource is the access-session binding for one endpoint desktop
// capture. Video and input travel on the same authenticated resource stream as
// terminal/file data; it does not own a second WebRTC peer.
type desktopResource struct {
	owner   *session
	channel uint16
	session desktop.EndpointSession

	mu                    sync.Mutex
	active                atomic.Bool
	congested             bool
	droppingUntilKeyframe bool
	lastKeyframeReqAt     time.Time
	lastCongestSignalAt   time.Time
	lastCleanSignalAt     time.Time

	// The resource owns one transport.MediaSession. mediaReady is closed
	// exactly once after AcceptMedia succeeds or fails so capture's WaitReady
	// can never block forever. When a LAN peer upgrades desktop media to QUIC,
	// media swaps atomically to quicMedia while fallbackMedia stays tracked for
	// deterministic cleanup on Close.
	media            sharedtransport.MediaSession
	fallbackMedia    sharedtransport.MediaSession
	quicSession      sharedtransport.Session
	quicToken        [32]byte
	quicTokenActive  bool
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
		log.Printf("desktop endpoint media mode=%t", string(payload) == "media")
		if err := resource.session.Start(ctx); err != nil {
			return true, err
		}
		resource.offerQUICUpgrade()
		return false, nil
	case wire.TypeDesktopInput:
		if resource.owner != nil && resource.owner.isViewOnly() {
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

// SendFrame implements desktop.MediaSink. Every complete neutral frame (video,
// audio, cursor) is forwarded to the transport.MediaSession. For inter-frame
// video (H.264/H.265), congestion skips the rest of the damaged GOP cleanly
// until a recovery IDR arrives rather than leaking broken P-frames.
func (resource *desktopResource) SendFrame(ctx context.Context, frame sharedtransport.MediaFrame) error {
	if resource == nil {
		return desktop.ErrEndpointUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	media := resource.mediaSession()
	if media == nil {
		return fmt.Errorf("desktop: media session is not attached: %w", sharedtransport.ErrMediaUnsupported)
	}
	if frame.Track == sharedtransport.MediaTrackVideo {
		interFrame := desktop.NormalizeVideoCodec(frame.Codec) != desktop.VideoCodecPyroWave
		if interFrame {
			resource.mu.Lock()
			dropping := resource.droppingUntilKeyframe
			if dropping {
				if !frame.IsKeyframe {
					resource.mu.Unlock()
					resource.notifyCongestion(true, true)
					return nil
				}
				resource.droppingUntilKeyframe = false
			}
			resource.mu.Unlock()
		}
		stats := media.Stats()
		buffered := stats.QueueBytes
		pFrameLimit := desktopMediaPFrameMaxBuffered
		if stats.TargetBitrateBPS > 0 {
			// Allow ~250ms of active target bitrate in flight so high-bitrate
			// 2K60 bursts do not prematurely break GOPs and cause FPS sawtooth.
			scaled := uint64(stats.TargetBitrateBPS) / 8 / 4
			if scaled > pFrameLimit {
				pFrameLimit = min(scaled, desktopMediaPFrameMaxBufferedCap)
			}
		}
		limit := pFrameLimit
		if frame.IsKeyframe {
			limit = max(desktopMediaKeyframeMaxBuffered, pFrameLimit*2)
		}
		if buffered > limit {
			if interFrame {
				resource.mu.Lock()
				resource.droppingUntilKeyframe = true
				resource.mu.Unlock()
				resource.notifyCongestion(true, true)
			} else {
				resource.notifyCongestion(true, false)
			}
			return nil
		}
		_, autoRate := media.(interface{ HasAutoBitrateControl() bool })
		if !autoRate {
			if buffered > desktopMediaWarnBuffered {
				// Early bitrate adaptation before hard fast-forward drop; do not
				// request an extra IDR while frames are still intact.
				resource.notifyCongestion(true, false)
			} else if buffered <= desktopMediaCleanBuffered {
				resource.notifyCongestion(false, false)
			}
		}
	}
	err := media.SendFrame(ctx, frame)
	if err != nil {
		if fallback := resource.fallbackFromQUIC(media); fallback != nil {
			resource.mu.Lock()
			if frame.Track == sharedtransport.MediaTrackVideo && desktop.NormalizeVideoCodec(frame.Codec) != desktop.VideoCodecPyroWave {
				resource.droppingUntilKeyframe = true
			}
			resource.mu.Unlock()
			resource.RequestKeyframe()
			if frame.IsKeyframe || frame.Track != sharedtransport.MediaTrackVideo {
				return fallback.SendFrame(ctx, frame)
			}
			return nil
		}
	}
	return err
}

// SendControl delivers reliable desktop control messages (clockSync replies,
// host cursor artwork) over the authenticated desktop resource stream.
func (resource *desktopResource) SendControl(payload []byte) error {
	if resource == nil || resource.owner == nil || resource.channel == 0 {
		return desktop.ErrEndpointUnavailable
	}
	return resource.owner.sendFrame(resource.channel, wire.TypeDesktopControl, payload)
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
		resource.congested = true
		if resource.lastCongestSignalAt.IsZero() || now.Sub(resource.lastCongestSignalAt) >= desktopCongestCooldown {
			resource.lastCongestSignalAt = now
			sendCongestion = true
		}
	} else if resource.congested && (resource.lastCleanSignalAt.IsZero() || now.Sub(resource.lastCleanSignalAt) >= desktopCleanSignalInterval) {
		resource.congested = false
		resource.lastCleanSignalAt = now
		sendCongestion = true
	}
	resource.mu.Unlock()

	if sendCongestion {
		resource.handleBackpressure(congested)
	}
	if sendKeyframe {
		resource.RequestKeyframe()
	}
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
	resource.seedMediaBitrate(media)
	// Session media delivers peer keyframe recovery requests as control
	// messages. Forward them to capture so repeated queue drops can actually
	// produce a fresh IDR. The callback is optional for non-datachannel
	// adapters.
	if probe, ok := media.(interface{ OnKeyframeRequest(func()) }); ok {
		probe.OnKeyframeRequest(resource.RequestKeyframe)
	}
	if inputSink, ok := media.(interface{ OnInput(func([]byte)) }); ok {
		inputSink.OnInput(func(payload []byte) {
			_, _ = resource.HandleFrame(context.Background(), wire.TypeDesktopInput, payload)
		})
	}
	resource.signalMediaReady(nil)
}

// offerQUICUpgrade registers a single-use QUIC token on the server's ephemeral
// UDP QUIC hub and sends the pinned offer over the authenticated desktop
// control stream. Off-LAN clients ignore or time out the dial and keep using
// the existing session MediaSession seamlessly.
func (resource *desktopResource) offerQUICUpgrade() {
	if resource == nil || resource.owner == nil || resource.owner.server == nil {
		return
	}
	hub := resource.owner.server.desktopQUIC
	if hub == nil {
		return
	}
	offerJSON, token, ok := hub.Register(resource)
	if !ok {
		return
	}
	resource.mu.Lock()
	if resource.mediaClosed {
		resource.mu.Unlock()
		hub.Unregister(token)
		return
	}
	resource.quicToken = token
	resource.quicTokenActive = true
	resource.mu.Unlock()
	_ = resource.SendControl(offerJSON)
}

// upgradeMedia atomically switches desktop video/audio delivery from the
// session's initial MediaSession (WebRTC) onto a newly authenticated direct
// QUIC MediaSession, then requests a clean recovery IDR.
func (resource *desktopResource) upgradeMedia(quicSess sharedtransport.Session, quicMedia sharedtransport.MediaSession) bool {
	if resource == nil || quicSess == nil || quicMedia == nil {
		return false
	}
	resource.mu.Lock()
	if resource.mediaClosed {
		resource.mu.Unlock()
		return false
	}
	prev := resource.media
	prevQUICSess := resource.quicSession
	if prev != nil && resource.fallbackMedia == nil {
		resource.fallbackMedia = prev
	}
	resource.media = quicMedia
	resource.quicSession = quicSess
	resource.quicTokenActive = false
	resource.droppingUntilKeyframe = false
	resource.congested = false
	resource.mu.Unlock()

	if prevQUICSess != nil && prevQUICSess != quicSess {
		_ = prevQUICSess.Close()
	}

	quicMedia.OnTargetBitrate(resource.handleTargetBitrate)
	quicMedia.OnBackpressure(resource.handleBackpressure)
	resource.seedMediaBitrate(quicMedia)
	if probe, ok := quicMedia.(interface{ OnKeyframeRequest(func()) }); ok {
		probe.OnKeyframeRequest(resource.RequestKeyframe)
	}
	if inputSink, ok := quicMedia.(interface{ OnInput(func([]byte)) }); ok {
		inputSink.OnInput(func(payload []byte) {
			_, _ = resource.HandleFrame(context.Background(), wire.TypeDesktopInput, payload)
		})
	}
	resource.signalMediaReady(nil)
	// Start the QUIC video stream on a clean IDR immediately.
	resource.RequestKeyframe()
	return true
}

// fallbackFromQUIC reverts resource.media back to fallbackMedia when an
// upgraded QUIC media session fails (for example, roaming off LAN), keeping
// the desktop session alive seamlessly over the primary transport.
func (resource *desktopResource) fallbackFromQUIC(failed sharedtransport.MediaSession) sharedtransport.MediaSession {
	if resource == nil || failed == nil {
		return nil
	}
	resource.mu.Lock()
	if resource.mediaClosed || resource.media != failed || resource.quicSession == nil || resource.fallbackMedia == nil {
		resource.mu.Unlock()
		return nil
	}
	fallback := resource.fallbackMedia
	oldQUICSess := resource.quicSession
	resource.media = fallback
	resource.fallbackMedia = nil
	resource.quicSession = nil
	resource.mu.Unlock()

	_ = failed.Close()
	_ = oldQUICSess.Close()
	return fallback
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

// WaitReady blocks until the Session media endpoint is attached. It is bounded
// both by ctx and by desktopMediaAttachTimeout.
func (resource *desktopResource) WaitReady(ctx context.Context) error {
	if resource == nil {
		return desktop.ErrEndpointUnavailable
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

func (resource *desktopResource) seedMediaBitrate(media sharedtransport.MediaSession) {
	if resource == nil || resource.session == nil || media == nil {
		return
	}
	seeder, ok := media.(interface{ SeedTargetBitrate(int64) })
	if !ok {
		return
	}
	var bps int64
	if provider, ok := resource.session.(interface{ InitialBitrateBPS() int64 }); ok {
		bps = provider.InitialBitrateBPS()
	}
	if resource.owner != nil {
		if hint, ok := resource.owner.transportSession.(sharedtransport.BitrateCapHint); ok && hint != nil {
			if initCap := hint.InitialBitrateCapBPS(); initCap > 0 && (bps <= 0 || bps > initCap) {
				bps = initCap
			}
			if maxCap := hint.MaxBitrateCapBPS(); maxCap > 0 && bps > maxCap {
				bps = maxCap
			}
		}
	}
	if bps > 0 {
		seeder.SeedTargetBitrate(bps)
	}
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

// SetBitrate forwards the encoder target to the Session media endpoint.
func (resource *desktopResource) SetBitrate(bps int64) {
	if resource == nil {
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
		fallbackMedia := resource.fallbackMedia
		quicSess := resource.quicSession
		token := resource.quicToken
		tokenActive := resource.quicTokenActive
		resource.media = nil
		resource.fallbackMedia = nil
		resource.quicSession = nil
		resource.quicTokenActive = false
		capture := resource.session
		resource.mu.Unlock()

		if tokenActive && resource.owner != nil && resource.owner.server != nil && resource.owner.server.desktopQUIC != nil {
			resource.owner.server.desktopQUIC.Unregister(token)
		}
		if resource.owner != nil && resource.owner.server != nil {
			resource.owner.server.clearActiveDesktop(resource)
		}
		if capture != nil {
			errs = append(errs, capture.Close())
		}
		if media != nil {
			errs = append(errs, media.Close())
		}
		if fallbackMedia != nil && fallbackMedia != media {
			errs = append(errs, fallbackMedia.Close())
		}
		if quicSess != nil {
			errs = append(errs, quicSess.Close())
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
	if hint, ok := session.transportSession.(sharedtransport.RelayPolicyHint); ok && hint != nil && hint.RelayRestricted() && !hint.AllowDesktop() {
		return nil, &routeError{apiError: &apipb.ApiError{
			Code:    apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN,
			Message: "remote desktop over official free relay requires P2P direct, a paid subscription, or a self-hosted relay",
		}}
	}
	if session.server != nil {
		session.server.desktopOpenMu.Lock()
		defer session.server.desktopOpenMu.Unlock()

		if existing := session.server.currentActiveDesktop(); existing != nil && canPreemptDesktop(existing, session) {
			if session.logger != nil {
				session.logger.Info(
					"desktop session preempting existing active binding",
					"previous_session_id", existing.owner.Info().SessionID,
					"new_session_id", session.Info().SessionID,
				)
			}
			existing.owner.retireBinding(existing.binding)
		}
	}

	resource := &desktopResource{owner: session}
	viewOnly := open.GetViewOnly() || session.isViewOnly()
	bitrateKbps := int(open.GetBitrateKbps())
	var initialBitrateKbps, maxBitrateKbps int
	if hint, ok := session.transportSession.(sharedtransport.BitrateCapHint); ok && hint != nil {
		if initCapBPS := hint.InitialBitrateCapBPS(); initCapBPS > 0 {
			initialBitrateKbps = int(initCapBPS / 1000)
		}
		if maxCapBPS := hint.MaxBitrateCapBPS(); maxCapBPS > 0 {
			maxBitrateKbps = int(maxCapBPS / 1000)
			if bitrateKbps > maxBitrateKbps {
				bitrateKbps = maxBitrateKbps
			}
			if initialBitrateKbps > maxBitrateKbps {
				initialBitrateKbps = maxBitrateKbps
			}
		}
	}
	capture, result, err := service.Open(ctx, desktop.OpenRequest{
		ViewOnly:           viewOnly,
		Width:              int(open.GetWidth()),
		Height:             int(open.GetHeight()),
		FPS:                int(open.GetFps()),
		BitrateKbps:        bitrateKbps,
		InitialBitrateKbps: initialBitrateKbps,
		MaxBitrateKbps:     maxBitrateKbps,
		Codecs:             append([]string(nil), open.GetCodecs()...),
		DisplayID:          open.GetDisplayId(),
	}, resource)
	if err != nil {
		return nil, desktopRouteError(err)
	}
	resource.session = capture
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
	} else if session.server != nil {
		session.server.setActiveDesktop(&activeDesktopEntry{
			owner:    session,
			binding:  binding,
			resource: resource,
		})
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
