// Package endpointhost owns the production access-layer desktop capture
// endpoint: one ScreenCaptureKit/ffmpeg/test-pattern capture pipeline, the
// platform input adapter and a neutral desktop.MediaSink. It is imported by the
// endpoint composition root, not by the mobile client.
package endpointhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

const (
	defaultScreenHelper = ".artifacts/anytty-screen-capture"

	minAdaptiveEncoderKbps  = 2000
	maxAdaptiveEncoderKbps  = 100000
	adaptiveBitrateInterval = 2 * time.Second
	adaptiveBitratePercent  = 15
	minKeyframeInterval     = 1000 * time.Millisecond
)

var errCaptureControlNotReady = errors.New("desktop: capture control is not ready")

// endpointMedia is the encoded-media boundary used by capture. It wraps the
// neutral desktop.MediaSink supplied by the transport adapter and keeps the
// legacy control/audio hooks optional; capture never imports Pion.
type endpointMedia interface {
	WaitReady(context.Context) error
	SendFrame(context.Context, sharedtransport.MediaFrame) error
	SendInput([]byte) error
	WriteAudioPCM([]byte) error
	AudioStats() desktop.HostAudioStats
	Close() error
}

type sinkMedia struct {
	sink  desktop.MediaSink
	audio *sinkAudioEncoder
}

func (media sinkMedia) WaitReady(ctx context.Context) error {
	if media.sink == nil {
		return desktop.ErrEndpointUnavailable
	}
	if waiter, ok := media.sink.(interface {
		WaitReady(context.Context) error
	}); ok {
		return waiter.WaitReady(ctx)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-media.sink.Done():
		return context.Canceled
	default:
		return nil
	}
}

func (media sinkMedia) SendFrame(ctx context.Context, frame sharedtransport.MediaFrame) error {
	if media.sink == nil {
		return desktop.ErrEndpointUnavailable
	}
	return media.sink.SendFrame(ctx, frame)
}

func (media sinkMedia) SendInput(payload []byte) error {
	if media.sink == nil {
		return desktop.ErrEndpointUnavailable
	}
	if input, ok := media.sink.(interface{ SendInput([]byte) error }); ok {
		return input.SendInput(payload)
	}
	if control, ok := media.sink.(interface{ SendControl([]byte) error }); ok {
		return control.SendControl(payload)
	}
	return desktop.ErrEndpointUnavailable
}

func (media sinkMedia) WriteAudioPCM(pcm []byte) error {
	if media.sink == nil {
		return desktop.ErrEndpointUnavailable
	}
	if writer, ok := media.sink.(interface{ WriteAudioPCM([]byte) error }); ok {
		return writer.WriteAudioPCM(pcm)
	}
	if media.audio != nil {
		return media.audio.PushPCM(pcm)
	}
	if audio, ok := media.sink.(interface{ SendAudio([]byte) error }); ok {
		return audio.SendAudio(pcm)
	}
	return nil
}

func (media sinkMedia) AudioStats() desktop.HostAudioStats {
	if media.sink == nil {
		return desktop.HostAudioStats{}
	}
	if stats, ok := media.sink.(interface{ AudioStats() desktop.HostAudioStats }); ok {
		return stats.AudioStats()
	}
	if media.audio != nil {
		return media.audio.Stats()
	}
	return desktop.HostAudioStats{}
}

func (media sinkMedia) Close() error {
	if media.audio != nil {
		media.audio.Close()
	}
	return nil
}

// Config configures the endpoint desktop service.
type Config struct {
	// Source is test, screen or ffmpeg-screen. Required.
	Source string
	// Width/Height/FPS/BitrateKbps describe the encoded capture defaults.
	// Screen sources preserve the main-display aspect by adjusting Height.
	Width, Height, FPS, BitrateKbps int
	// Inject enables platform input injection when the session is not view-only.
	Inject bool
	// ScreenHelper is the ScreenCaptureKit executable for Source=screen.
	ScreenHelper string
	// Codecs is the endpoint's ordered list of codec capabilities. Empty
	// defaults to H.265 then H.264; Auto clients get H.265 when available.
	Codecs []string
	// ViewOnly forces every session to view-only regardless of client control.
	ViewOnly bool
	Logger   *slog.Logger
	// InputInjector replaces the platform input adapter (tests). It receives the
	// raw input message and ignores display bounds.
	InputInjector func([]byte) error
	// InputInjectorAt injects into an explicit display bounds. Production uses
	// ApplyInputAt so a secondary display's origin/size is honored. Tests can
	// replace it to observe the selected bounds.
	InputInjectorAt func([]byte, DisplayBounds) error
	// DisplayLister enumerates host displays at session-open time (tests).
	// Nil uses the native helper for the screen source, or no catalog for other
	// sources.
	DisplayLister func() ([]desktop.DisplayInfo, error)
	// CaptureCommand replaces the source command (tests). It is the legacy
	// H.264-shaped fixture and is used when CaptureCommandForCodec is nil.
	CaptureCommand func(width, height, fps, bitrateKbps int) *exec.Cmd
	// CaptureCommandForCodec replaces the source command and receives the
	// negotiated codec. Tests that exercise H.265 should set this.
	CaptureCommandForCodec func(width, height, fps, bitrateKbps int, codec string) *exec.Cmd
	// CaptureCommandForDisplay replaces the source command and receives the
	// selected display id. It takes precedence over CaptureCommandForCodec.
	CaptureCommandForDisplay func(width, height, fps, bitrateKbps int, codec string, displayID uint32) *exec.Cmd
	// DisableAudio keeps the endpoint video-only. Screen capture offers a
	// 48 kHz stereo Opus track by default; test/ffmpeg sources have no audio
	// capture path and are always video-only.
	DisableAudio bool
}

// Host is one endpoint desktop service. The first release allows one active
// desktop peer so ScreenCaptureKit and input injection cannot be multiplied by
// stale clients.
type Host struct {
	cfg Config

	mu      sync.Mutex
	opening bool
	active  *Session
	closed  bool
}

func ffmpegHasEncoder(binary, encoder string) bool {
	if _, err := exec.LookPath(binary); err != nil {
		return false
	}
	return exec.Command(binary, "-hide_banner", "-h", "encoder="+encoder).Run() == nil
}

// New validates the endpoint desktop configuration.
func New(cfg Config) (*Host, error) {
	if cfg.Source == "" {
		return nil, fmt.Errorf("desktop endpoint source is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Width <= 0 {
		cfg.Width = 1280
	}
	if cfg.Height <= 0 {
		cfg.Height = 832
	}
	if cfg.FPS <= 0 {
		cfg.FPS = 30
	}
	if cfg.BitrateKbps <= 0 {
		cfg.BitrateKbps = 8000
	}
	if cfg.ScreenHelper == "" {
		if runtime.GOOS == "windows" {
			cfg.ScreenHelper = "anytty-screen-capture-windows.exe"
		} else {
			cfg.ScreenHelper = defaultScreenHelper
		}
	}
	if len(cfg.Codecs) == 0 {
		// Windows Gen9 QSV exposes HEVC through the older oneVPL/QSV runtime.
		// Keep H.264 as the negotiated fallback for clients without a hardware
		// HEVC decoder.
		cfg.Codecs = []string{"h265", "h264"}
	}
	normalizedCodecs := make([]string, 0, len(cfg.Codecs))
	for _, value := range cfg.Codecs {
		codec := desktop.NormalizeVideoCodec(value)
		if codec == "" {
			return nil, fmt.Errorf("desktop: unsupported configured codec %q", value)
		}
		normalizedCodecs = append(normalizedCodecs, codec)
	}
	cfg.Codecs = normalizedCodecs
	if cfg.DisplayLister == nil {
		cfg.DisplayLister = defaultDisplayLister(cfg.Source, cfg.ScreenHelper)
	}
	if cfg.CaptureCommand == nil && cfg.CaptureCommandForDisplay == nil {
		if err := validateSource(cfg.Source, cfg.ScreenHelper); err != nil {
			return nil, err
		}
		if cfg.Source == "ffmpeg-screen" {
			for _, codec := range cfg.Codecs {
				binary := desktopFFmpegBinary(codec)
				if _, err := exec.LookPath(binary); err != nil {
					return nil, fmt.Errorf(
						"desktop ffmpeg-screen source requires ffmpeg for %s (%s): %w",
						codec, binary, err,
					)
				}
			}
			if runtime.GOOS == "linux" {
				filtered := make([]string, 0, len(cfg.Codecs))
				for _, codec := range cfg.Codecs {
					binary := desktopFFmpegBinary(codec)
					if linuxHasUsableEncoder(binary, codec) {
						filtered = append(filtered, codec)
					}
				}
				if len(filtered) == 0 {
					return nil, fmt.Errorf("desktop ffmpeg-screen source has no usable encoder (nvenc/vaapi/qsv/software)")
				}
				cfg.Codecs = filtered
			}
		}
	}
	if runtime.GOOS == "linux" && cfg.Inject && cfg.InputInjector == nil && cfg.InputInjectorAt == nil {
		// X11 capture does not imply a Linux input backend. Force view-only
		// instead of accepting events and silently dropping them below.
		if cfg.Logger != nil {
			cfg.Logger.Warn("desktop input injection is unavailable on Linux; starting view-only")
		}
		cfg.Inject = false
		cfg.ViewOnly = true
	}
	if cfg.Inject && cfg.InputInjector == nil && cfg.InputInjectorAt == nil {
		cfg.InputInjectorAt = ApplyInputAt
	}
	if !cfg.Inject {
		cfg.InputInjector = nil
		cfg.InputInjectorAt = nil
	}
	return &Host{cfg: cfg}, nil
}

// Open creates the capture session for the supplied neutral media sink.
// Capture starts only after Start.
func (host *Host) Open(ctx context.Context, request desktop.OpenRequest, sink desktop.MediaSink) (desktop.EndpointSession, desktop.OpenResult, error) {
	if host == nil || sink == nil {
		return nil, desktop.OpenResult{}, desktop.ErrEndpointUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, desktop.OpenResult{}, err
	}

	host.mu.Lock()
	if host.closed {
		host.mu.Unlock()
		return nil, desktop.OpenResult{}, desktop.ErrEndpointUnavailable
	}
	if host.active != nil || host.opening {
		host.mu.Unlock()
		return nil, desktop.OpenResult{}, desktop.ErrEndpointBusy
	}
	host.opening = true
	host.mu.Unlock()

	started := false
	defer func() {
		if started {
			return
		}
		host.mu.Lock()
		host.opening = false
		host.mu.Unlock()
	}()

	session, err := host.newSession(request, sink)
	if err != nil {
		return nil, desktop.OpenResult{}, err
	}
	if err := ctx.Err(); err != nil {
		_ = session.Close()
		return nil, desktop.OpenResult{}, err
	}

	host.mu.Lock()
	if host.closed {
		host.mu.Unlock()
		_ = session.Close()
		return nil, desktop.OpenResult{}, desktop.ErrEndpointUnavailable
	}
	host.active = session
	host.opening = false
	host.mu.Unlock()
	started = true
	return session, session.result(), nil
}

// Close tears down the active peer (process shutdown).
func (host *Host) Close() error {
	if host == nil {
		return nil
	}
	host.mu.Lock()
	host.closed = true
	session := host.active
	host.active = nil
	host.mu.Unlock()
	if session != nil {
		return session.Close()
	}
	return nil
}

func clamp(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

// listDisplays probes the host catalog at session-open time. Discovery
// failure is non-fatal: the result keeps the legacy single-display shape and
// capture/input fall back to the main display.
func (host *Host) listDisplays() ([]desktop.DisplayInfo, error) {
	if host == nil || host.cfg.DisplayLister == nil {
		return nil, nil
	}
	return host.cfg.DisplayLister()
}

func (host *Host) newSession(request desktop.OpenRequest, sink desktop.MediaSink) (*Session, error) {
	displays, err := host.listDisplays()
	if err != nil {
		host.cfg.Logger.Warn("desktop display enumeration failed", "error", err)
	}
	selectedDisplay, hasDisplay := selectDisplay(displays, request.DisplayID)
	if hasDisplay && request.DisplayID != 0 && selectedDisplay.ID != request.DisplayID {
		host.cfg.Logger.Warn(
			"desktop requested display is unavailable; falling back",
			"requested_display_id", request.DisplayID,
			"selected_display_id", selectedDisplay.ID,
		)
	}
	width, height := host.cfg.Width, host.cfg.Height
	if request.Width > 0 {
		width = request.Width
	}
	if request.Height > 0 {
		height = request.Height
	}
	width = clamp(width, 320, 3840)
	height = clamp(height, 180, 2160)
	if host.cfg.Source == "screen" || host.cfg.Source == "ffmpeg-screen" {
		if hasDisplay {
			if screenWidth, screenHeight := ScreenVideoSizeForDisplay(width, selectedDisplay); screenHeight > 0 {
				width, height = screenWidth, screenHeight
			}
		} else if screenWidth, screenHeight := ScreenVideoSize(width); screenHeight > 0 {
			width, height = screenWidth, screenHeight
		}
	}
	width = evenAtLeastTwo(width)
	height = evenAtLeastTwo(height)
	fps := host.cfg.FPS
	if request.FPS > 0 {
		fps = clamp(request.FPS, 1, 120)
	}
	bitrateKbps := host.cfg.BitrateKbps
	if request.BitrateKbps > 0 {
		bitrateKbps = clamp(request.BitrateKbps, 500, 100000)
	}
	if request.MaxBitrateKbps > 0 {
		maxCapKbps := clamp(request.MaxBitrateKbps, 500, 100000)
		if bitrateKbps > maxCapKbps {
			bitrateKbps = maxCapKbps
		}
	}
	codec := desktop.SelectVideoCodec(host.cfg.Codecs, request.Codecs)
	if codec == "" {
		return nil, desktop.ErrEndpointUnavailable
	}
	viewOnly := request.ViewOnly || host.cfg.ViewOnly
	inputBounds := MainDisplayBounds()
	selectedDisplayID := uint32(0)
	if hasDisplay {
		selectedDisplayID = selectedDisplay.ID
		inputBounds = displayInputBounds(selectedDisplay)
	}
	// Only the ScreenCaptureKit source has a system-audio capture path today.
	// ffmpeg-screen is intentionally launched with -an and the test source is
	// synthetic video, so both stay video-only instead of advertising a track
	// that can never produce samples.
	audioEnabled := !host.cfg.DisableAudio && host.cfg.Source == "screen" && runtime.GOOS == "darwin"
	adaptiveBitrate := host.cfg.Source == "screen"
	initialBitrateKbps := bitrateKbps
	if adaptiveBitrate {
		initialBitrateKbps = initialAdaptiveBitrateKbps(width, height, fps, bitrateKbps)
	}
	if request.InitialBitrateKbps > 0 {
		initCapKbps := clamp(request.InitialBitrateKbps, 500, bitrateKbps)
		if initialBitrateKbps > initCapKbps {
			initialBitrateKbps = initCapKbps
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	session := &Session{
		host:                   host,
		ctx:                    ctx,
		cancel:                 cancel,
		width:                  width,
		height:                 height,
		fps:                    fps,
		bitrateKbps:            bitrateKbps,
		initialBitrateKbps:     initialBitrateKbps,
		codec:                  codec,
		displays:               append([]desktop.DisplayInfo(nil), displays...),
		selectedDisplayID:      selectedDisplayID,
		inputBounds:            inputBounds,
		audioEnabled:           audioEnabled,
		forceViewOnly:          host.cfg.ViewOnly,
		logger:                 host.cfg.Logger,
		adaptiveBitrate:        adaptiveBitrate,
		lastEncoderBitrateKbps: initialBitrateKbps,
		done:                   make(chan struct{}),
	}
	session.viewOnly.Store(viewOnly)
	var audioEncoder *sinkAudioEncoder
	if audioEnabled {
		if enc, encErr := newSinkAudioEncoder(ctx, sink, host.cfg.Logger); encErr != nil {
			host.cfg.Logger.Warn("desktop opus audio encoder unavailable; continuing video-only", "error", encErr)
			session.audioEnabled = false
		} else {
			audioEncoder = enc
		}
	}
	session.media = sinkMedia{sink: sink, audio: audioEncoder}
	sink.OnTargetBitrate(session.handleTargetBitrate)
	sink.OnBackpressure(session.handleBackpressure)
	return session, nil
}

// Session is one endpoint capture/encode pipeline and its neutral media sink.
type Session struct {
	host  *Host
	media endpointMedia

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	width, height, fps int
	bitrateKbps        int
	initialBitrateKbps int
	codec              string
	displays           []desktop.DisplayInfo
	selectedDisplayID  uint32
	// inputBounds is the selected display's point bounds. INVARIANT: pointer
	// and wheel coordinates map here, never to the main display. A secondary
	// display can have a non-zero origin; ignoring it sends clicks to the wrong
	// screen even though the video looks correct.
	inputBounds     DisplayBounds
	audioEnabled    bool
	forceViewOnly   bool
	viewOnly        atomic.Bool
	cursorLocal     atomic.Bool
	logger          *slog.Logger
	adaptiveBitrate bool

	bitrateMu              sync.Mutex
	lastEncoderBitrateKbps int
	lastBitrateChangeAt    time.Time
	lastBackpressureAt     time.Time

	keyframeMu          sync.Mutex
	lastKeyframeReqAt   time.Time
	minKeyframeInterval time.Duration
	nowFn               func() time.Time

	inputMu          sync.Mutex
	inputStaleFilter inputStalenessFilter

	captureOnce     sync.Once
	captureMu       sync.Mutex
	captureIOMu     sync.Mutex
	captureCmd      *exec.Cmd
	captureIn       io.WriteCloser
	audioMu         sync.Mutex
	audioPipe       *AudioPipe
	pendingKeyframe atomic.Bool
	closeOnce       sync.Once
}

func (session *Session) result() desktop.OpenResult {
	return desktop.OpenResult{
		Width:             session.width,
		Height:            session.height,
		ViewOnly:          session.viewOnly.Load(),
		Codec:             session.codec,
		Displays:          append([]desktop.DisplayInfo(nil), session.displays...),
		SelectedDisplayID: session.selectedDisplayID,
	}
}

// Start starts capture after the transport is ready. It is idempotent.
func (session *Session) Start(ctx context.Context) error {
	if session == nil || session.media == nil {
		return desktop.ErrEndpointUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-session.done:
		return errors.New("desktop: endpoint session is closed")
	default:
	}
	session.startCapture()
	return nil
}

// SetViewOnly applies the authenticated control command. The endpoint policy
// wins over a client request to enable control.
func (session *Session) SetViewOnly(viewOnly bool) error {
	if session == nil {
		return desktop.ErrEndpointUnavailable
	}
	if session.forceViewOnly {
		viewOnly = true
	}
	session.viewOnly.Store(viewOnly)
	if viewOnly {
		releaseHeldInput()
	}
	session.applyCursorMode(session.cursorLocal.Load())
	session.logger.Info("desktop endpoint control mode", "view_only", viewOnly, "forced", session.forceViewOnly)
	return nil
}

// AudioStats returns the host-side system-audio capture/encode diagnostics.
func (session *Session) AudioStats() desktop.HostAudioStats {
	if session == nil || session.media == nil {
		return desktop.HostAudioStats{}
	}
	return session.media.AudioStats()
}

// Done closes when the peer or capture pipeline has terminated.
func (session *Session) Done() <-chan struct{} {
	if session == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return session.done
}

// Close stops capture and releases the neutral media sink. It is idempotent.
func (session *Session) Close() error {
	if session == nil {
		return nil
	}
	session.closeOnce.Do(func() {
		releaseHeldInput()
		session.cancel()
		session.captureMu.Lock()
		cmd := session.captureCmd
		stdin := session.captureIn
		session.captureCmd = nil
		session.captureIn = nil
		session.captureMu.Unlock()
		if stdin != nil {
			_ = stdin.Close()
		}
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		session.audioMu.Lock()
		audioPipe := session.audioPipe
		session.audioPipe = nil
		session.audioMu.Unlock()
		if audioPipe != nil {
			audioPipe.Close()
		}
		err := session.media.Close()
		close(session.done)
		session.host.release(session)
		session.logger.Info("desktop endpoint session closed", "error", err)
	})
	return nil
}

func (host *Host) release(session *Session) {
	host.mu.Lock()
	if host.active == session {
		host.active = nil
	}
	host.mu.Unlock()
}

func (session *Session) startCapture() {
	session.captureOnce.Do(func() {
		go session.runCapture()
	})
}

func (session *Session) runCapture() {
	closeOnError := false
	defer func() {
		if closeOnError {
			_ = session.Close()
		}
	}()
	if err := session.media.WaitReady(session.ctx); err != nil {
		closeOnError = true
		return
	}
	command := session.host.cfg.CaptureCommandForDisplay
	if command == nil {
		if withCodec := session.host.cfg.CaptureCommandForCodec; withCodec != nil {
			command = func(width, height, fps, bitrateKbps int, codec string, _ uint32) *exec.Cmd {
				return withCodec(width, height, fps, bitrateKbps, codec)
			}
		} else if legacy := session.host.cfg.CaptureCommand; legacy != nil {
			command = func(width, height, fps, bitrateKbps int, _ string, _ uint32) *exec.Cmd {
				return legacy(width, height, fps, bitrateKbps)
			}
		} else {
			command = defaultCaptureCommand(
				session.host.cfg.Source,
				session.host.cfg.ScreenHelper,
				session.audioEnabled,
				session.displays,
			)
		}
	}
	if command == nil {
		session.logger.Warn("desktop endpoint has no capture command", "source", session.host.cfg.Source)
		closeOnError = true
		return
	}
	startBitrateKbps := session.initialBitrateKbps
	if startBitrateKbps <= 0 {
		startBitrateKbps = session.bitrateKbps
	}
	cmd := command(session.width, session.height, session.fps, startBitrateKbps, session.codec, session.selectedDisplayID)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		session.logger.Warn("desktop endpoint stdout pipe failed", "error", err)
		closeOnError = true
		return
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		session.logger.Warn("desktop endpoint stdin pipe failed", "error", err)
		closeOnError = true
		return
	}
	var audioPipe *AudioPipe
	if session.audioEnabled {
		audioPipe, err = NewAudioPipe()
		if err != nil {
			session.logger.Warn(
				"desktop endpoint audio pipe failed; continuing video-only",
				"error", err,
			)
			session.audioEnabled = false
		} else {
			audioPipe.Attach(cmd)
		}
	}
	if err := cmd.Start(); err != nil {
		if audioPipe != nil {
			audioPipe.Close()
		}
		session.logger.Warn("desktop endpoint capture failed to start", "error", err, "source", session.host.cfg.Source)
		closeOnError = true
		return
	}
	if audioPipe != nil {
		// The child owns the write side now. Closing the parent copy is what
		// makes the audio reader see EOF when the helper exits.
		audioPipe.CloseWrite()
		session.audioMu.Lock()
		session.audioPipe = audioPipe
		session.audioMu.Unlock()
		go func() {
			if streamErr := StreamAudio(session.ctx, audioPipe.Read, session.media); streamErr != nil &&
				session.ctx.Err() == nil &&
				!errors.Is(streamErr, os.ErrClosed) {
				session.logger.Warn("desktop endpoint audio capture stopped", "error", streamErr)
			}
		}()
	}
	session.captureMu.Lock()
	session.captureCmd = cmd
	session.captureIn = stdin
	session.captureMu.Unlock()
	if session.pendingKeyframe.Swap(false) {
		if err := session.writeCaptureCommand("keyframe\n"); err != nil {
			session.logger.Debug("desktop endpoint pending keyframe request failed", "error", err)
		} else {
			session.keyframeMu.Lock()
			session.lastKeyframeReqAt = session.now()
			session.keyframeMu.Unlock()
		}
	}
	session.logger.Info(
		"desktop endpoint capture started",
		"source", session.host.cfg.Source,
		"width", session.width,
		"height", session.height,
		"fps", session.fps,
		"bitrate_kbps", startBitrateKbps,
		"ceiling_kbps", session.bitrateKbps,
		"codec", session.codec,
		"display_id", session.selectedDisplayID,
		"audio", session.audioEnabled,
	)
	if session.audioEnabled {
		session.logger.Info(
			"desktop endpoint audio capture started",
			"sample_rate", desktop.AudioSampleRate,
			"channels", desktop.AudioChannels,
			"frame_ms", desktop.AudioFrameDuration.Milliseconds(),
			"codec", "opus",
		)
		// Make a missing macOS System Audio Recording permission visible even
		// when ScreenCaptureKit starts successfully but emits no audio buffers.
		go func() {
			timer := time.NewTimer(3 * time.Second)
			defer timer.Stop()
			select {
			case <-session.ctx.Done():
				return
			case <-timer.C:
			}
			stats := session.media.AudioStats()
			if !stats.Capturing {
				session.logger.Warn(
					"desktop endpoint audio inactive: no sample buffers received; "+
						"grant System Audio Recording permission to the capture helper",
					"stats", stats,
				)
			}
		}()
	}

	streamErr := desktop.StreamVideo(session.ctx, stdout, session.media, session.fps, session.codec)
	if streamErr != nil && session.ctx.Err() == nil {
		session.logger.Warn("desktop endpoint capture stream stopped", "error", streamErr)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		closeOnError = true
	}
	_ = cmd.Wait()
	session.captureMu.Lock()
	if session.captureCmd == cmd {
		session.captureCmd = nil
		session.captureIn = nil
	}
	session.captureMu.Unlock()
}

func (session *Session) now() time.Time {
	if session != nil && session.nowFn != nil {
		return session.nowFn()
	}
	return time.Now()
}

// requestKeyframe asks the capture helper to emit an IDR on its next frame.
// It is deliberately independent of view-only mode: decoder recovery is not
// user input and must work while a session is view-only.
//
// All IDR entry points (congestion recovery, transport OnKeyframeRequest, and
// client JSON input {"type":"keyframe"}) funnel through here and are debounced
// by minKeyframeInterval (default 1s) so concurrent triggers cannot cause
// keyframe storms.
func (session *Session) requestKeyframe() {
	if session == nil {
		return
	}
	interval := session.minKeyframeInterval
	if interval <= 0 {
		interval = minKeyframeInterval
	}
	now := session.now()

	session.keyframeMu.Lock()
	if !session.lastKeyframeReqAt.IsZero() && now.Sub(session.lastKeyframeReqAt) < interval {
		session.keyframeMu.Unlock()
		return
	}
	prevAt := session.lastKeyframeReqAt
	session.lastKeyframeReqAt = now
	session.keyframeMu.Unlock()

	if err := session.writeCaptureCommand("keyframe\n"); err != nil {
		session.keyframeMu.Lock()
		if session.lastKeyframeReqAt.Equal(now) {
			session.lastKeyframeReqAt = prevAt
		}
		session.keyframeMu.Unlock()
		if errors.Is(err, errCaptureControlNotReady) {
			// The data channel can open before the capture helper has started.
			// Keep the request for runCapture instead of silently dropping it.
			session.pendingKeyframe.Store(true)
			return
		}
		if session.logger != nil {
			session.logger.Debug("desktop endpoint keyframe request failed", "error", err)
		}
		return
	}
	if session.logger != nil {
		session.logger.Info("desktop endpoint keyframe requested")
	}
}

// handleTargetBitrate applies a bounded, rate-limited encoder policy. Only the
// ScreenCaptureKit helper has a runtime bitrate control path; the ffmpeg
// fallback keeps its launch bitrate and the pacer/GCC still protect the
// network. GCC updates are intentionally coarse so the encoder does not thrash.
func (session *Session) handleCursorMode(localCursor bool) {
	session.cursorLocal.Store(localCursor)
	session.applyCursorMode(localCursor)
}

// applyCursorMode is idempotent. View-only always shows the captured cursor;
// the last requested local-cursor preference is stored separately so it can be
// reapplied when control returns, even if the client sent it during view-only.
func (session *Session) applyCursorMode(localCursor bool) {
	if session.viewOnly.Load() {
		localCursor = false
	}
	command := "cursor on\n"
	if localCursor {
		command = "cursor off\n"
	}
	if err := session.writeCaptureCommand(command); err != nil {
		session.logger.Debug("desktop endpoint cursor mode failed", "error", err)
		return
	}
	session.logger.Info("desktop endpoint cursor mode", "local_cursor", localCursor)
}

func (session *Session) handleTargetBitrate(bitrateBPS int64) {
	if !session.adaptiveBitrate || bitrateBPS <= 0 {
		return
	}
	targetKbps := int(bitrateBPS / 1000)
	now := time.Now()

	// Serialize decision and write: GCC may invoke the target callback from
	// more than one goroutine when estimates change quickly.
	session.bitrateMu.Lock()
	defer session.bitrateMu.Unlock()

	lastKbps := session.lastEncoderBitrateKbps
	lastAt := session.lastBitrateChangeAt
	apply := shouldApplyEncoderBitrate(now, lastKbps, lastAt, targetKbps, session.bitrateKbps)
	if apply <= 0 && targetKbps < lastKbps && lastKbps > 0 {
		// Allow faster downward congestion cuts (>=10% drop after 1s) so
		// router bufferbloat drains immediately instead of waiting 2s.
		clamped := targetKbps
		if clamped < minAdaptiveEncoderKbps {
			clamped = minAdaptiveEncoderKbps
		}
		if (lastKbps-clamped)*100 >= lastKbps*10 && (lastAt.IsZero() || now.Sub(lastAt) >= time.Second) {
			apply = clamped
		}
	}
	if apply <= 0 {
		return
	}
	if err := session.writeCaptureCommand(fmt.Sprintf("bitrate %d\n", apply)); err != nil {
		session.logger.Warn("desktop endpoint encoder bitrate update failed", "error", err)
		return
	}
	session.lastEncoderBitrateKbps = apply
	session.lastBitrateChangeAt = now
	session.logger.Info(
		"desktop endpoint encoder bitrate adapted",
		"bitrate_kbps", apply,
		"sender_target_kbps", bitrateBPS/1000,
	)
}

func shouldApplyEncoderBitrate(
	now time.Time,
	lastKbps int,
	lastAt time.Time,
	targetKbps int,
	ceilingKbps int,
) int {
	if ceilingKbps <= 0 || ceilingKbps > maxAdaptiveEncoderKbps {
		ceilingKbps = maxAdaptiveEncoderKbps
	}
	if targetKbps < minAdaptiveEncoderKbps {
		targetKbps = minAdaptiveEncoderKbps
	}
	if targetKbps > ceilingKbps {
		targetKbps = ceilingKbps
	}
	if lastKbps <= 0 {
		return targetKbps
	}
	delta := targetKbps - lastKbps
	if delta < 0 {
		delta = -delta
	}
	if delta*100 < lastKbps*adaptiveBitratePercent {
		return 0
	}
	if !lastAt.IsZero() && now.Sub(lastAt) < adaptiveBitrateInterval {
		return 0
	}
	return targetKbps
}

func (session *Session) writeCaptureCommand(command string) error {
	session.captureMu.Lock()
	stdin := session.captureIn
	session.captureMu.Unlock()
	if stdin == nil {
		return errCaptureControlNotReady
	}
	session.captureIOMu.Lock()
	defer session.captureIOMu.Unlock()
	_, err := io.WriteString(stdin, command)
	return err
}

// inputBounds resolves the target rectangle for this session. A display-backed
// session pins the bounds selected at open time. The legacy zero-display path
// re-reads the main display so a primary-display change cannot leave input
// mapped to the previous screen.
func (session *Session) inputTargetBounds() DisplayBounds {
	if session.selectedDisplayID == 0 {
		return MainDisplayBounds()
	}
	return session.inputBounds
}

// HandleInput forwards a reverse input frame from the access resource stream.
func (session *Session) HandleInput(message []byte) {
	session.handleInput(message)
}

func (session *Session) handleInput(message []byte) {
	var control struct {
		Type string `json:"type"`
		T0   int64  `json:"t0"`
	}
	if err := json.Unmarshal(message, &control); err == nil && control.Type == "clockSync" {
		// The unified access stream owns input directly, so answer the
		// NTP-style clock probe here as well. The
		// client uses this offset to turn host capture/encode timestamps into
		// captureToLocal/transport HUD values.
		t1 := time.Now().UnixMicro()
		response, marshalErr := json.Marshal(map[string]any{
			"type": "clockSync",
			"t0":   control.T0,
			"t1":   t1,
			"t2":   time.Now().UnixMicro(),
		})
		if marshalErr == nil && session.media != nil {
			_ = session.media.SendInput(response)
		}
		return
	}
	if err := json.Unmarshal(message, &control); err == nil && control.Type == "cursor" {
		if session.viewOnly.Load() {
			session.applyCursorMode(session.cursorLocal.Load())
			return
		}
		var cursor struct {
			Mode string `json:"mode"`
		}
		if json.Unmarshal(message, &cursor) == nil {
			session.handleCursorMode(strings.EqualFold(cursor.Mode, "local"))
		}
		return
	}
	if err := json.Unmarshal(message, &control); err == nil && control.Type == "keyframe" {
		session.requestKeyframe()
		return
	}
	if session.isInputStale(message, time.Now()) {
		// Ordered SCTP input can arrive as a burst after a Wi-Fi stall. Replaying
		// it would create visible cursor lag and possibly leave a button held,
		// so expire it and clear any synthetic state still down on the host.
		releaseHeldInput()
		session.logger.Warn("desktop endpoint dropped stale input")
		return
	}
	if session.viewOnly.Load() {
		releaseHeldInput()
		return
	}
	// INVARIANT: normalized client coordinates are relative to the captured
	// display, not to the main display. Pass this session's selected point
	// bounds into the injector so a secondary display's origin and size are
	// honored. Using CGMainDisplayID here silently misplaces every click on a
	// secondary screen.
	if injectAt := session.host.cfg.InputInjectorAt; injectAt != nil {
		if err := injectAt(message, session.inputTargetBounds()); err != nil {
			session.logger.Warn("desktop endpoint input injection failed", "error", err)
		}
		return
	}
	inject := session.host.cfg.InputInjector
	if inject == nil {
		return
	}
	if err := inject(message); err != nil {
		session.logger.Warn("desktop endpoint input injection failed", "error", err)
	}
}

func (session *Session) isInputStale(message []byte, now time.Time) bool {
	session.inputMu.Lock()
	defer session.inputMu.Unlock()
	return session.inputStaleFilter.isStale(message, now)
}

// RequestKeyframe asks the capture helper to emit an IDR on its next frame.
func (session *Session) RequestKeyframe() {
	if session == nil {
		return
	}
	session.requestKeyframe()
}

// InitialBitrateBPS returns the encoder's starting target bitrate in bits per
// second so transport rate controllers initialize from the real encoder rate.
func (session *Session) InitialBitrateBPS() int64 {
	if session == nil {
		return 0
	}
	kbps := session.initialBitrateKbps
	if kbps <= 0 {
		kbps = session.bitrateKbps
	}
	return int64(kbps) * 1000
}

// ReportTransportBackpressure adapts encoder bitrate on the MediaSession
// stream where Pion's RTP GCC interceptor is not in the path.
func (session *Session) ReportTransportBackpressure(congested bool) {
	if session == nil || !session.adaptiveBitrate {
		return
	}
	now := time.Now()
	session.bitrateMu.Lock()
	defer session.bitrateMu.Unlock()

	current := session.lastEncoderBitrateKbps
	if current <= 0 {
		current = session.bitrateKbps
	}
	ceiling := session.bitrateKbps
	if ceiling <= 0 || ceiling > maxAdaptiveEncoderKbps {
		ceiling = maxAdaptiveEncoderKbps
	}

	var next int
	if congested {
		session.lastBackpressureAt = now
		if !session.lastBitrateChangeAt.IsZero() && now.Sub(session.lastBitrateChangeAt) < 1500*time.Millisecond {
			return
		}
		next = current * 3 / 4
		if next < minAdaptiveEncoderKbps {
			next = minAdaptiveEncoderKbps
		}
		if next >= current {
			return
		}
	} else {
		if current >= ceiling {
			return
		}
		if !session.lastBackpressureAt.IsZero() && now.Sub(session.lastBackpressureAt) < 4*time.Second {
			return
		}
		if !session.lastBitrateChangeAt.IsZero() && now.Sub(session.lastBitrateChangeAt) < 4*time.Second {
			return
		}
		next = current * 115 / 100
		if next <= current {
			next = current + 500
		}
		if next > ceiling {
			next = ceiling
		}
	}

	if err := session.writeCaptureCommand(fmt.Sprintf("bitrate %d\n", next)); err != nil {
		session.logger.Debug("desktop endpoint transport bitrate update failed", "error", err)
		return
	}
	session.lastEncoderBitrateKbps = next
	session.lastBitrateChangeAt = now
	session.logger.Info(
		"desktop endpoint encoder bitrate adapted via transport backpressure",
		"congested", congested,
		"bitrate_kbps", next,
		"ceiling_kbps", ceiling,
	)
}

// handleBackpressure adapts encoder bitrate on transport queue pressure.
// Recovery IDRs are requested explicitly only when a P-frame is actually
// dropped and breaks the GOP reference chain, avoiding IDR storms under load.
func (session *Session) handleBackpressure(congested bool) {
	session.ReportTransportBackpressure(congested)
}

// initialAdaptiveBitrateKbps chooses a smooth, non-congesting starting bitrate
// when the user configures a high ceiling (e.g. 100 Mbps at 2K60). Starting at
// 100 Mbps on frame 1 floods Wi-Fi queues and causes multi-second initial
// stutter; starting at 8-16 Mbps gives crisp immediate video while letting the
// transport rate controller probe smoothly up to the user's ceiling.
func initialAdaptiveBitrateKbps(width, height, fps, ceilingKbps int) int {
	if ceilingKbps <= 0 {
		return minAdaptiveEncoderKbps
	}
	pixelsPerSec := int64(width) * int64(height) * int64(fps)
	var startCap int
	switch {
	case pixelsPerSec <= 50_000_000:
		startCap = 8000
	case pixelsPerSec <= 120_000_000:
		startCap = 12000
	default:
		startCap = 16000
	}
	if ceilingKbps <= startCap {
		return ceilingKbps
	}
	return startCap
}

func evenAtLeastTwo(value int) int {
	if value < 2 {
		return 2
	}
	if value%2 != 0 {
		return value + 1
	}
	return value
}
