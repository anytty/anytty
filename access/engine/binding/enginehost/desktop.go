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
	desktopVideoQueueDepth = 2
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
	media        binding.LegacyDesktopMediaChannel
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
// Legacy raw path: this is the Phase 1 WebRTC peer used by clients that still
// signal SDP. It stays until Phase 4 switches every client to
// transport.MediaSession; new code must not build on it.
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
	previousMedia := host.desktop.media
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
	host.desktop.media = nil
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
	if previousMedia != nil {
		_ = previousMedia.Close()
	}
	if previousClient != nil {
		_ = previousClient.Close()
	}

	client, err := transportwebrtc.NewDesktopClient(transportwebrtc.DesktopClientOptions{
		OnVideo: func(frame sharedtransport.MediaFrame) {
			if !enqueueDesktopFrame(frames, frame.Data) {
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

// StartDesktopStream attaches the unified access resource stream to the
// native desktop decoder. No second WebRTC peer is created.
func (host *Host) StartDesktopStream(ctx context.Context, stream clientruntime.ResourceStream) error {
	if stream == nil {
		return errors.New("desktop: resource stream is required")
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
	host.desktop.stream = stream
	host.desktop.streamCancel = cancel
	host.desktop.engineDrops.Store(0)
	host.desktop.engineAudioDrops.Store(0)
	host.desktop.lastKeyframeAtUnix.Store(0)
	host.desktop.cursorStyleJSON = nil
	host.resetDesktopClock()
	host.desktop.mu.Unlock()

	if err := stream.Send(ctx, wire.TypeDesktopReady, nil); err != nil {
		cancel()
		_ = stream.Close()
		return err
	}

	if previousCancel != nil {
		previousCancel()
	}
	if previousStream != nil {
		_ = previousStream.Close()
	}
	if previousClient != nil {
		_ = previousClient.Close()
	}
	host.startDesktopClockSync(streamCtx)
	go func() {
		defer signalDesktopDoneLocked(done)
		for {
			typ, payload, err := stream.Receive(streamCtx)
			if err != nil {
				return
			}
			switch typ {
			case wire.TypeDesktopVideo:
				if !enqueueDesktopFrame(frames, payload) {
					host.noteDesktopFrameDrop(done)
				}
			case wire.TypeDesktopControl:
				host.noteDesktopHostMessage(done, payload)
			case wire.TypeClosed:
				return
			}
		}
	}()
	return nil
}

// StartDesktopMediaStream uses the optional unordered media DataChannel for
// video and the reliable resource stream for input/control. Both are attached
// to the same authenticated access peer.
//
// Legacy raw path only: the media argument is narrowed to the Phase 1
// DataChannel surface that Phase 4 deletes. Session-mode desktop media never
// enters enginehost as a raw channel; it uses transport.MediaSession and
// complete MediaFrame values.
func (host *Host) StartDesktopMediaStream(ctx context.Context, media binding.LegacyDesktopMediaChannel, control clientruntime.ResourceStream) error {
	if media == nil || control == nil {
		return errors.New("desktop: media and control channels are required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	host.desktop.mu.Lock()
	previousClient := host.desktop.client
	previousStream := host.desktop.stream
	previousMedia := host.desktop.media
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
	host.desktop.media = media
	host.desktop.streamCancel = cancel
	host.desktop.engineDrops.Store(0)
	host.desktop.engineAudioDrops.Store(0)
	host.desktop.lastKeyframeAtUnix.Store(0)
	host.desktop.cursorStyleJSON = nil
	host.resetDesktopClock()
	host.desktop.mu.Unlock()

	media.SetMessageHandler(func(payload []byte) {
		if !enqueueDesktopFrame(frames, payload) {
			host.noteDesktopFrameDrop(done)
		}
	})
	media.SetCloseHandler(func() { signalDesktopDoneLocked(done) })
	if err := control.Send(ctx, wire.TypeDesktopReady, []byte("media")); err != nil {
		cancel()
		_ = media.Close()
		_ = control.Close()
		return err
	}

	if previousCancel != nil {
		previousCancel()
	}
	if previousStream != nil {
		_ = previousStream.Close()
	}
	if previousMedia != nil {
		_ = previousMedia.Close()
	}
	if previousClient != nil {
		_ = previousClient.Close()
	}
	host.startDesktopClockSync(streamCtx)
	go func() {
		defer signalDesktopDoneLocked(done)
		for {
			typ, payload, err := control.Receive(streamCtx)
			if err != nil {
				return
			}
			switch typ {
			case wire.TypeDesktopVideo:
				if !enqueueDesktopFrame(frames, payload) {
					host.noteDesktopFrameDrop(done)
				}
			case wire.TypeDesktopControl:
				host.noteDesktopHostMessage(done, payload)
			case wire.TypeClosed:
				return
			}
		}
	}()
	return nil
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

// startDesktopClockSync probes host wall time over the reliable desktop input
// stream. The access resource forwards the request to the endpoint, which
// replies through the host-control stream; DesktopMetrics then reports the
// offset/RTT alongside the normal receiver stats.
func (host *Host) startDesktopClockSync(ctx context.Context) {
	go func() {
		send := func() {
			t0 := time.Now().UnixMicro()
			host.desktop.clockPendingT0.Store(t0)
			payload, err := json.Marshal(map[string]any{
				"type": "clockSync",
				"t0":   t0,
			})
			if err == nil {
				_ = host.SendDesktopInput(payload)
			}
		}
		send()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				send()
			}
		}
	}()
}

// DesktopMetrics returns the latest Go/Pion receiver metrics for the active
// desktop peer. The native HUD polls this at its normal stats cadence.
func (host *Host) DesktopMetrics() desktop.ClientMetrics {
	host.desktop.mu.Lock()
	client := host.desktop.client
	host.desktop.mu.Unlock()
	metrics := desktop.ClientMetrics{}
	if client != nil {
		metrics = client.Metrics()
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
		pending := host.desktop.clockPendingT0.Load()
		if pending == 0 || control.T0 != pending || control.T1 == 0 || control.T2 == 0 {
			return
		}
		t3 := time.Now().UnixMicro()
		rtt := (t3 - control.T0) - (control.T2 - control.T1)
		offset := ((control.T1 - control.T0) + (control.T2 - t3)) / 2
		if rtt < 0 {
			rtt = 0
		}
		host.desktop.clockRttUs.Store(rtt)
		host.desktop.clockOffsetUs.Store(offset)
		host.desktop.clockSynced.Store(true)
		host.desktop.clockPendingT0.Store(0)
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
// keyframe storm. A dropped P-frame breaks the reference chain; the IDR is what
// makes the stream recover instead of showing persistent mosaic.
func (host *Host) noteDesktopFrameDrop(done chan struct{}) {
	host.desktop.mu.Lock()
	if host.desktop.done != done {
		host.desktop.mu.Unlock()
		return
	}
	host.desktop.engineDrops.Add(1)
	client := host.desktop.client
	stream := host.desktop.stream
	media := host.desktop.media
	now := time.Now().UnixMilli()
	request := now-host.desktop.lastKeyframeAtUnix.Load() >= 2000
	if request {
		host.desktop.lastKeyframeAtUnix.Store(now)
	}
	host.desktop.mu.Unlock()
	if !request || (client == nil && stream == nil && media == nil) {
		return
	}
	go func() {
		if err := host.SendDesktopInput([]byte(`{"type":"keyframe"}`)); err != nil {
			log.Printf("anytty desktop engine drop keyframe request failed: %v", err)
		}
	}()
}

// SendDesktopInput forwards one input event to the endpoint over the input
// data channel.
func (host *Host) SendDesktopInput(message []byte) error {
	host.desktop.mu.Lock()
	client := host.desktop.client
	stream := host.desktop.stream
	host.desktop.mu.Unlock()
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
	media := host.desktop.media
	cancel := host.desktop.streamCancel
	signalDesktopDoneLocked(host.desktop.done)
	host.desktop.client = nil
	host.desktop.stream = nil
	host.desktop.media = nil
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
	if media != nil {
		_ = media.Close()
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

func enqueueDesktopFrame(frames chan []byte, data []byte) bool {
	if len(data) == 0 {
		return true
	}
	frame := append([]byte(nil), data...)
	select {
	case frames <- frame:
		return true
	default:
		// Keep latency bounded, but make the loss explicit and recoverable.
		// Discard the stale encoded backlog and put a damage marker ahead of
		// the newest frame. The native decoder then drops non-keyframes until
		// an IDR arrives instead of displaying a broken reference chain.
		log.Printf("anytty desktop engine video queue full; dropping stale backlog")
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
		select {
		case frames <- frame:
		default:
		}
		return false
	}
}
