package enginehost

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/engine/binding"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	transportwebrtc "github.com/anytty/anytty/access/transport/webrtc"
	"github.com/anytty/anytty/proto/access/wire"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

const (
	// Absorb short SCTP reassembly bursts on high-latency links without
	// immediately overflowing the channel and forcing a MediaCodec teardown
	// + IDR storm. At 60 fps 8 frames is ~133 ms worst-case burst cushion.
	desktopVideoQueueDepth = 8
	// Keep the native audio queue to ~100 ms. Audio that cannot be delivered
	// in real time must be dropped, not accumulated behind a paused AudioTrack.
	desktopAudioQueueDepth = 5
)

// desktopVideoDamageMarker is delivered through the compressed-frame queue
// when backpressure has forced the engine to drop a reference frame. The
// native reader marks the decoder damaged and waits for an IDR instead of
// feeding a broken reference chain into MediaCodec.
const desktopVideoDamageMarker = "ATDR"

// desktopState is the per-engine desktop client. The native wrapper polls
// NextDesktopVideo and hands Annex-B access units to VideoToolbox/MediaCodec;
// the Flutter layer never sees RTP.
type desktopState struct {
	mu           sync.Mutex
	client       *transportwebrtc.DesktopClient
	stream       clientruntime.ResourceStream
	mediaSession  sharedtransport.MediaSession
	quicSession   sharedtransport.Session
	quicMedia     sharedtransport.MediaSession
	quicActive    atomic.Bool
	audioReceiver *desktopOpusReceiver
	streamCtx     context.Context
	streamCancel context.CancelFunc
	frames       chan []byte
	audio        chan []byte
	done         chan struct{}

	engineDrops        atomic.Uint64
	engineAudioDrops   atomic.Uint64
	lastKeyframeAtUnix atomic.Int64
	cursorStyleJSON    []byte

	// Unified-stream clock synchronization. The legacy Pion client owns its
	// own clock loop; this path uses the same reliable desktop control stream
	// so the HUD can turn host capture/encode wall timestamps into local
	// latency without a second peer.
	clockPendingT0 atomic.Int64
	clockOffsetUs  atomic.Int64
	clockRttUs     atomic.Int64
	clockSynced    atomic.Bool
}

// StartDesktop answers an endpoint SDP offer. The caller transports the
// returned answer through the access signaling layer.
//
// This Pion direct-host path is retained for desktop hosts that do not use the
// access Session. Access clients use transport.MediaSession instead; new access
// code must not build on this method.
func (host *Host) StartDesktop(ctx context.Context, offer string) (string, error) {
	if strings.TrimSpace(offer) == "" {
		return "", errors.New("desktop: offer is required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	host.desktop.mu.Lock()
	previousClient := host.desktop.client
	previousStream := host.desktop.stream
	previousMediaSession := host.desktop.mediaSession
	previousQUICMedia := host.desktop.quicMedia
	previousQUICSession := host.desktop.quicSession
	previousCancel := host.desktop.streamCancel
	signalDesktopDoneLocked(host.desktop.done)
	frames := make(chan []byte, desktopVideoQueueDepth)
	audio := make(chan []byte, desktopAudioQueueDepth)
	done := make(chan struct{})
	host.desktop.frames = frames
	host.desktop.audio = audio
	host.desktop.done = done
	host.desktop.client = nil
	host.desktop.stream = nil
	host.desktop.mediaSession = nil
	host.desktop.quicMedia = nil
	host.desktop.quicSession = nil
	host.desktop.quicActive.Store(false)
	host.desktop.audioReceiver = nil
	host.desktop.streamCtx = nil
	host.desktop.streamCancel = nil
	host.desktop.engineDrops.Store(0)
	host.desktop.engineAudioDrops.Store(0)
	host.desktop.lastKeyframeAtUnix.Store(0)
	host.desktop.cursorStyleJSON = nil
	host.resetDesktopClock()
	host.desktop.mu.Unlock()

	// Close the old peer outside the lock: Pion may invoke its state callback
	// synchronously, and that callback takes the same lock.
	if previousCancel != nil {
		previousCancel()
	}
	if previousStream != nil {
		_ = previousStream.Close()
	}
	if previousQUICMedia != nil {
		_ = previousQUICMedia.Close()
	}
	if previousQUICSession != nil {
		_ = previousQUICSession.Close()
	}
	if previousMediaSession != nil {
		_ = previousMediaSession.Close()
	}
	if previousClient != nil {
		_ = previousClient.Close()
	}

	client, err := transportwebrtc.NewDesktopClient(transportwebrtc.DesktopClientOptions{
		OnVideo: func(frame sharedtransport.MediaFrame) {
			intraOnly := desktop.NormalizeVideoCodec(frame.Codec) == desktop.VideoCodecPyroWave
			if !enqueueDesktopFrameWithMode(frames, frame.Data, intraOnly) {
				host.noteDesktopFrameDrop(done)
			}
		},
		OnAudio: func(sample desktop.AudioSample) {
			if !enqueueDesktopAudio(audio, sample.PCM) {
				host.noteDesktopAudioDrop(done)
			}
		},
		OnHostMessage: func(message []byte) {
			host.noteDesktopHostMessage(done, message)
		},
		OnConnectionState: func(state transportwebrtc.DesktopConnectionState) {
			switch state {
			case transportwebrtc.DesktopConnectionFailed,
				transportwebrtc.DesktopConnectionDisconnected,
				transportwebrtc.DesktopConnectionClosed:
				// Wake NextDesktopVideo so the native reader exits and Flutter
				// can leave the connected state instead of showing a stale
				// texture forever.
				host.desktop.mu.Lock()
				if host.desktop.done == done {
					signalDesktopDoneLocked(done)
				}
				host.desktop.mu.Unlock()
			}
		},
	})
	if err != nil {
		return "", err
	}
	answer, err := client.AnswerOffer(offer)
	if err != nil {
		_ = client.Close()
		return "", err
	}
	host.desktop.mu.Lock()
	keep := host.desktop.done == done
	if keep {
		host.desktop.client = client
	}
	host.desktop.mu.Unlock()
	if !keep {
		// A newer StartDesktop/CloseDesktop replaced this session while the
		// answer was being created.
		_ = client.Close()
	}
	return answer, nil
}

// StartDesktopMediaSession attaches the authenticated transport.MediaSession
// to the native desktop pipeline. Video/audio/cursor arrive as complete
// MediaFrame values; the reliable control stream carries input, ready and
// host clock/control messages.
//
// This is the only production desktop media path. It never registers a
// DataChannel message handler and never depends on media transport packet
// boundaries.
func (host *Host) StartDesktopMediaSession(ctx context.Context, mediaSession sharedtransport.MediaSession, control clientruntime.ResourceStream) error {
	if mediaSession == nil || control == nil {
		return errors.New("desktop: media session and control stream are required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if host == nil {
		return binding.ErrClosed
	}
	host.desktop.mu.Lock()
	previousClient := host.desktop.client
	previousStream := host.desktop.stream
	previousMediaSession := host.desktop.mediaSession
	previousQUICMedia := host.desktop.quicMedia
	previousQUICSession := host.desktop.quicSession
	previousCancel := host.desktop.streamCancel
	signalDesktopDoneLocked(host.desktop.done)
	frames := make(chan []byte, desktopVideoQueueDepth)
	audio := make(chan []byte, desktopAudioQueueDepth)
	done := make(chan struct{})
	streamCtx, cancel := context.WithCancel(ctx)
	host.desktop.frames = frames
	host.desktop.audio = audio
	host.desktop.done = done
	host.desktop.client = nil
	host.desktop.stream = control
	host.desktop.mediaSession = mediaSession
	host.desktop.quicMedia = nil
	host.desktop.quicSession = nil
	host.desktop.quicActive.Store(false)
	var opusRx *desktopOpusReceiver
	if rx, rxErr := newDesktopOpusReceiver(func(pcm []byte) {
		if !enqueueDesktopAudio(audio, pcm) {
			host.noteDesktopAudioDrop(done)
		}
	}, done); rxErr == nil {
		opusRx = rx
	} else {
		log.Printf("anytty desktop opus receiver unavailable: %v", rxErr)
	}
	host.desktop.audioReceiver = opusRx
	host.desktop.streamCtx = streamCtx
	host.desktop.streamCancel = cancel
	host.desktop.engineDrops.Store(0)
	host.desktop.engineAudioDrops.Store(0)
	host.desktop.lastKeyframeAtUnix.Store(0)
	host.desktop.cursorStyleJSON = nil
	host.resetDesktopClock()
	host.desktop.mu.Unlock()

	if err := control.Send(ctx, wire.TypeDesktopReady, []byte("media")); err != nil {
		cancel()
		_ = mediaSession.Close()
		_ = control.Close()
		return err
	}

	if previousCancel != nil {
		previousCancel()
	}
	if previousStream != nil {
		_ = previousStream.Close()
	}
	if previousQUICMedia != nil {
		_ = previousQUICMedia.Close()
	}
	if previousQUICSession != nil {
		_ = previousQUICSession.Close()
	}
	if previousMediaSession != nil && previousMediaSession != mediaSession {
		_ = previousMediaSession.Close()
	}
	if previousClient != nil {
		_ = previousClient.Close()
	}

	if syncer, ok := mediaSession.(interface{ OnClockSync(func(t0, t1, t2 int64)) }); ok {
		syncer.OnClockSync(func(t0, t1, t2 int64) {
			host.applyDesktopClockSyncSample(t0, t1, t2)
		})
	}

	host.startDesktopClockSync(streamCtx)
	go host.readDesktopMediaFrames(streamCtx, done, mediaSession, frames, audio, true)
	go func() {
		// The control stream is the desktop resource lifecycle. When it ends,
		// close both session media and any upgraded QUIC media session.
		defer func() {
			host.desktop.mu.Lock()
			var qm sharedtransport.MediaSession
			var qs sharedtransport.Session
			if host.desktop.done == done {
				qm = host.desktop.quicMedia
				qs = host.desktop.quicSession
				host.desktop.quicMedia = nil
				host.desktop.quicSession = nil
				host.desktop.quicActive.Store(false)
			}
			host.desktop.mu.Unlock()
			if qm != nil {
				_ = qm.Close()
			}
			if qs != nil {
				_ = qs.Close()
			}
			_ = mediaSession.Close()
			signalDesktopDoneLocked(done)
		}()
		for {
			typ, payload, err := control.Receive(streamCtx)
			if err != nil {
				return
			}
			switch typ {
			case wire.TypeDesktopControl:
				host.noteDesktopHostMessage(done, payload)
			case wire.TypeClosed:
				return
			}
		}
	}()
	return nil
}

func (host *Host) readDesktopMediaFrames(ctx context.Context, done chan struct{}, media sharedtransport.MediaSession, frames, audio chan []byte, primary bool) {
	defer func() {
		if primary && !host.desktop.quicActive.Load() {
			signalDesktopDoneLocked(done)
		}
	}()
	var (
		haveVideoFrame     bool
		lastVideoFrameID   uint64
		waitingForKeyframe bool
	)
	requestRecovery := func() {
		if host.noteDesktopFrameDrop(done) {
			media.RequestKeyframe()
		}
	}
	for {
		frame, err := media.RecvFrame(ctx)
		if err != nil {
			return
		}
		switch frame.Track {
		case sharedtransport.MediaTrackVideo:
			intraOnly := desktop.NormalizeVideoCodec(frame.Codec) == desktop.VideoCodecPyroWave
			if !intraOnly {
				if frame.IsKeyframe {
					waitingForKeyframe = false
					if frame.FrameID > 0 {
						haveVideoFrame = true
						lastVideoFrameID = frame.FrameID
					}
				} else {
					if waitingForKeyframe {
						requestRecovery()
						continue
					}
					if frame.FrameID > 0 {
						if !haveVideoFrame {
							waitingForKeyframe = true
							markDesktopFrameDamaged(frames)
							requestRecovery()
							continue
						}
						if frame.FrameID != lastVideoFrameID+1 {
							log.Printf(
								"anytty desktop video frame discontinuity got=%d want=%d codec=%s; waiting for recovery IDR",
								frame.FrameID,
								lastVideoFrameID+1,
								frame.Codec,
							)
							waitingForKeyframe = true
							markDesktopFrameDamaged(frames)
							requestRecovery()
							continue
						}
						lastVideoFrameID = frame.FrameID
					}
				}
			}
			if !enqueueDesktopFrameWithMode(frames, frame.Data, intraOnly) {
				if !intraOnly {
					waitingForKeyframe = true
				}
				requestRecovery()
			}
		case sharedtransport.MediaTrackAudio:
			if strings.EqualFold(frame.Codec, "opus") {
				if rx := host.desktopAudioReceiver(done); rx != nil {
					rx.Push(frame.FrameID, frame.Data)
				}
				continue
			}
			if !enqueueDesktopAudio(audio, frame.Data) {
				host.noteDesktopAudioDrop(done)
			}
		case sharedtransport.MediaTrackCursor:
			host.noteDesktopHostMessage(done, frame.Data)
		}
	}
}

// NextDesktopVideo waits for the next complete H.264/H.265 access unit. A context
// deadline is a normal polling timeout for the native wrapper.
func (host *Host) NextDesktopVideo(ctx context.Context) ([]byte, error) {
	host.desktop.mu.Lock()
	frames := host.desktop.frames
	done := host.desktop.done
	host.desktop.mu.Unlock()
	if frames == nil || done == nil {
		return nil, binding.ErrClosed
	}
	select {
	case frame := <-frames:
		return frame, nil
	case <-done:
		return nil, binding.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// NextDesktopAudio waits for the next decoded 20 ms PCM frame. It is polled by
// the native AudioTrack writer through JNI; a deadline is a normal timeout.
func (host *Host) NextDesktopAudio(ctx context.Context) ([]byte, error) {
	host.desktop.mu.Lock()
	audio := host.desktop.audio
	done := host.desktop.done
	host.desktop.mu.Unlock()
	if audio == nil || done == nil {
		return nil, binding.ErrClosed
	}
	select {
	case frame := <-audio:
		return frame, nil
	case <-done:
		return nil, binding.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (host *Host) resetDesktopClock() {
	host.desktop.clockPendingT0.Store(0)
	host.desktop.clockOffsetUs.Store(0)
	host.desktop.clockRttUs.Store(0)
	host.desktop.clockSynced.Store(false)
}

// startDesktopClockSync probes host wall time. When direct QUIC media is
// active, probes travel directly over the high-priority QUIC control stream so
// HUD RTT and capture-to-local offset measure the real QUIC video path rather
// than fallback WebRTC/TURN. Otherwise probes travel over the reliable desktop
// input stream.
func (host *Host) startDesktopClockSync(ctx context.Context) {
	go func() {
		host.sendDesktopClockSyncProbe()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				host.sendDesktopClockSyncProbe()
			}
		}
	}()
}

func (host *Host) sendDesktopClockSyncProbe() {
	t0 := time.Now().UnixMicro()
	host.desktop.clockPendingT0.Store(t0)

	host.desktop.mu.Lock()
	qm := host.desktop.quicMedia
	quicActive := host.desktop.quicActive.Load()
	primaryMedia := host.desktop.mediaSession
	host.desktop.mu.Unlock()

	if quicActive && qm != nil {
		if prober, ok := qm.(interface{ SendClockSync(int64) error }); ok {
			if err := prober.SendClockSync(t0); err == nil {
				return
			}
		}
	}
	if primaryMedia != nil {
		if prober, ok := primaryMedia.(interface{ SendClockSync(int64) error }); ok {
			if err := prober.SendClockSync(t0); err == nil {
				return
			}
		}
	}

	payload, err := json.Marshal(map[string]any{
		"type": "clockSync",
		"t0":   t0,
	})
	if err == nil {
		_ = host.SendDesktopInput(payload)
	}
}

func (host *Host) applyDesktopClockSyncSample(t0, t1, t2 int64) {
	pending := host.desktop.clockPendingT0.Load()
	if pending == 0 || t0 != pending || t1 == 0 || t2 == 0 {
		return
	}
	t3 := time.Now().UnixMicro()
	rtt := (t3 - t0) - (t2 - t1)
	offset := ((t1 - t0) + (t2 - t3)) / 2
	if rtt < 0 {
		rtt = 0
	}
	host.desktop.clockRttUs.Store(rtt)
	host.desktop.clockOffsetUs.Store(offset)
	host.desktop.clockSynced.Store(true)
	host.desktop.clockPendingT0.Store(0)
}

// DesktopMetrics returns the latest Go/Pion receiver metrics for the active
// desktop peer. The native HUD polls this at its normal stats cadence.
func (host *Host) DesktopMetrics() desktop.ClientMetrics {
	host.desktop.mu.Lock()
	client := host.desktop.client
	audioRx := host.desktop.audioReceiver
	host.desktop.mu.Unlock()
	metrics := desktop.ClientMetrics{}
	if client != nil {
		metrics = client.Metrics()
	} else if audioRx != nil {
		audioRx.FillMetrics(&metrics)
	}
	metrics.EngineVideoDrops = host.desktop.engineDrops.Load()
	metrics.EngineAudioDrops = host.desktop.engineAudioDrops.Load()
	if host.desktop.clockSynced.Load() {
		metrics.ClockOffsetUs = host.desktop.clockOffsetUs.Load()
		metrics.ClockRTTUs = host.desktop.clockRttUs.Load()
		metrics.ClockSynced = true
	}
	return metrics
}

func (host *Host) desktopAudioReceiver(done chan struct{}) *desktopOpusReceiver {
	host.desktop.mu.Lock()
	defer host.desktop.mu.Unlock()
	if host.desktop.done != done {
		return nil
	}
	return host.desktop.audioReceiver
}

// DesktopCursorStyle returns the latest host-provided cursor artwork JSON.
// The native Android bridge polls this at a low rate; no cursor bytes travel
// on the per-frame video path.
func (host *Host) DesktopCursorStyle() []byte {
	host.desktop.mu.Lock()
	defer host.desktop.mu.Unlock()
	if len(host.desktop.cursorStyleJSON) == 0 {
		return nil
	}
	return append([]byte(nil), host.desktop.cursorStyleJSON...)
}

func (host *Host) noteDesktopHostMessage(done chan struct{}, message []byte) {
	var control struct {
		Type string `json:"type"`
		Mode string `json:"mode"`
		T0   int64  `json:"t0"`
		T1   int64  `json:"t1"`
		T2   int64  `json:"t2"`
	}
	if json.Unmarshal(message, &control) != nil {
		return
	}
	if control.Type == "clockSync" {
		host.applyDesktopClockSyncSample(control.T0, control.T1, control.T2)
		return
	}
	if control.Type == "quicMediaOffer" {
		host.maybeStartDesktopQUICUpgrade(done, message)
		return
	}
	if control.Type != "cursorStyle" {
		return
	}
	host.desktop.mu.Lock()
	if host.desktop.done == done {
		host.desktop.cursorStyleJSON = append([]byte(nil), message...)
	}
	host.desktop.mu.Unlock()
}

// noteDesktopFrameDrop records a compressed-frame loss and asks the host for a
// recovery IDR. Requests are coalesced so a transient stall cannot create a
// keyframe storm. Returns true when a keyframe request was dispatched.
func (host *Host) noteDesktopFrameDrop(done chan struct{}) bool {
	host.desktop.mu.Lock()
	if host.desktop.done != done {
		host.desktop.mu.Unlock()
		return false
	}
	host.desktop.engineDrops.Add(1)
	client := host.desktop.client
	stream := host.desktop.stream
	mediaSession := host.desktop.mediaSession
	now := time.Now().UnixMilli()
	request := now-host.desktop.lastKeyframeAtUnix.Load() >= 500
	if request {
		host.desktop.lastKeyframeAtUnix.Store(now)
	}
	host.desktop.mu.Unlock()
	if !request || (client == nil && stream == nil && mediaSession == nil) {
		return false
	}
	// When QUIC media is active, the caller immediately invokes
	// media.RequestKeyframe() over the QUIC control stream; skip sending a
	// duplicate JSON keyframe request over WebRTC.
	if host.desktop.quicActive.Load() {
		return true
	}
	go func() {
		if err := host.SendDesktopInput([]byte(`{"type":"keyframe"}`)); err != nil {
			log.Printf("anytty desktop engine drop keyframe request failed: %v", err)
		}
	}()
	return true
}

// SendDesktopInput forwards one input event to the endpoint. When a direct
// QUIC desktop session is active, interactive input travels over the
// high-priority QUIC control stream for lowest latency and automatically falls
// back to the primary session stream if QUIC is unavailable.
func (host *Host) SendDesktopInput(message []byte) error {
	host.desktop.mu.Lock()
	client := host.desktop.client
	stream := host.desktop.stream
	quicMedia := host.desktop.quicMedia
	quicActive := host.desktop.quicActive.Load()
	host.desktop.mu.Unlock()
	if quicActive && quicMedia != nil {
		if sender, ok := quicMedia.(interface{ SendInput([]byte) error }); ok {
			if err := sender.SendInput(message); err == nil {
				return nil
			}
		}
	}
	if client != nil {
		return client.SendInput(message)
	}
	if stream == nil {
		return binding.ErrClosed
	}
	return stream.Send(context.Background(), wire.TypeDesktopInput, message)
}

// CloseDesktop stops the desktop peer and wakes any waiting video poller.
func (host *Host) CloseDesktop() error {
	host.desktop.mu.Lock()
	client := host.desktop.client
	stream := host.desktop.stream
	mediaSession := host.desktop.mediaSession
	quicMedia := host.desktop.quicMedia
	quicSession := host.desktop.quicSession
	cancel := host.desktop.streamCancel
	signalDesktopDoneLocked(host.desktop.done)
	host.desktop.client = nil
	host.desktop.stream = nil
	host.desktop.mediaSession = nil
	host.desktop.quicMedia = nil
	host.desktop.quicSession = nil
	host.desktop.quicActive.Store(false)
	host.desktop.audioReceiver = nil
	host.desktop.streamCtx = nil
	host.desktop.streamCancel = nil
	host.desktop.frames = nil
	host.desktop.audio = nil
	host.desktop.done = nil
	host.desktop.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if stream != nil {
		_ = stream.Close()
	}
	if quicMedia != nil {
		_ = quicMedia.Close()
	}
	if quicSession != nil {
		_ = quicSession.Close()
	}
	if mediaSession != nil {
		_ = mediaSession.Close()
	}
	if client != nil {
		return client.Close()
	}
	return nil
}

// signalDesktopDoneLocked closes a session's done channel at most once.
// Callers must hold state.mu: both the peer-state callback and CloseDesktop can
// race to wake the same NextDesktopVideo call.
func signalDesktopDoneLocked(done chan struct{}) {
	if done == nil {
		return
	}
	select {
	case <-done:
		return
	default:
		close(done)
	}
}

func enqueueDesktopAudio(audio chan []byte, pcm []byte) bool {
	if len(pcm) == 0 {
		return true
	}
	frame := append([]byte(nil), pcm...)
	select {
	case audio <- frame:
		return true
	default:
	}
	// Audio latency, not completeness, is what matters. Keep only the newest
	// frames; an AudioTrack resuming after an interruption should not replay a
	// stale second of remote sound.
	select {
	case <-audio:
	default:
	}
	select {
	case audio <- frame:
		return false
	default:
		return false
	}
}

func (host *Host) noteDesktopAudioDrop(done chan struct{}) {
	host.desktop.mu.Lock()
	if host.desktop.done != done {
		host.desktop.mu.Unlock()
		return
	}
	drops := host.desktop.engineAudioDrops.Add(1)
	host.desktop.mu.Unlock()
	if drops == 1 || drops%100 == 0 {
		log.Printf("anytty desktop engine audio queue full; dropped=%d", drops)
	}
}

func markDesktopFrameDamaged(frames chan []byte) {
	for {
		select {
		case <-frames:
			continue
		default:
		}
		break
	}
	select {
	case frames <- []byte(desktopVideoDamageMarker):
	default:
	}
}

func enqueueDesktopFrame(frames chan []byte, data []byte) bool {
	return enqueueDesktopFrameWithMode(frames, data, false)
}

func enqueueDesktopFrameWithMode(frames chan []byte, data []byte, intraOnly bool) bool {
	if len(data) == 0 {
		return true
	}
	frame := append([]byte(nil), data...)
	select {
	case frames <- frame:
		return true
	default:
		if intraOnly {
			// Intra-only codecs (PyroWave) have no reference chain; drop only
			// the oldest queued frame without tearing down the decoder.
			select {
			case <-frames:
			default:
			}
			select {
			case frames <- frame:
			default:
			}
			return false
		}
		// Keep latency bounded, but make the loss explicit and recoverable.
		// Discard the stale encoded backlog and put a damage marker ahead of
		// the newest frame. The native decoder then drops non-keyframes until
		// an IDR arrives instead of displaying a broken reference chain.
		log.Printf("anytty desktop engine video queue full; dropping stale backlog")
		markDesktopFrameDamaged(frames)
		select {
		case frames <- frame:
		default:
		}
		return false
	}
}
