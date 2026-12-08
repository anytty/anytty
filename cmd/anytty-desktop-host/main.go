// Command anytty-desktop-host is a development-only desktop signaling host.
//
// It exposes an authenticated offer/answer HTTP endpoint and streams either a
// local H.264 test pattern or the macOS screen (avfoundation for bring-up) and
// injects pointer/text input with CGEvent. It is a bring-up harness for the
// native mobile client, not a production endpoint: production signaling must
// run inside the authenticated access layer and capture must move to
// ScreenCaptureKit.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/desktop/endpointhost"
	transportwebrtc "github.com/anytty/anytty/access/transport/webrtc"
)

type hostSession struct {
	session     *transportwebrtc.DesktopPeer
	codec       string
	cancel      context.CancelFunc
	cmd         *exec.Cmd
	width       int
	height      int
	fps         int
	bitrate     int
	displayID   uint32
	inputBounds endpointhost.DisplayBounds

	stdinMu sync.Mutex
	stdin   io.WriteCloser

	audioMu   sync.Mutex
	audioPipe *endpointhost.AudioPipe

	bitrateMu       sync.Mutex
	lastBitrateKbps int
	lastBitrateAt   time.Time
}

func (entry *hostSession) writeCommand(command string) error {
	entry.stdinMu.Lock()
	stdin := entry.stdin
	entry.stdinMu.Unlock()
	if stdin == nil {
		return errors.New("desktop capture stdin is not ready")
	}
	_, err := io.WriteString(stdin, command)
	return err
}

func (entry *hostSession) applyTargetBitrate(bitrateBPS int) {
	kbps := bitrateBPS / 1000
	if kbps < 2000 {
		kbps = 2000
	}
	if kbps > 100000 {
		kbps = 100000
	}
	if entry.bitrate > 0 && kbps > entry.bitrate {
		kbps = entry.bitrate
	}
	now := time.Now()
	entry.bitrateMu.Lock()
	defer entry.bitrateMu.Unlock()
	last := entry.lastBitrateKbps
	lastAt := entry.lastBitrateAt
	delta := kbps - last
	if delta < 0 {
		delta = -delta
	}
	if last > 0 && (delta*100 < last*15 || (!lastAt.IsZero() && now.Sub(lastAt) < 2*time.Second)) {
		return
	}
	entry.stdinMu.Lock()
	stdin := entry.stdin
	entry.stdinMu.Unlock()
	if stdin == nil {
		return
	}
	if _, err := fmt.Fprintf(stdin, "bitrate %d\n", kbps); err != nil {
		log.Printf("desktop encoder bitrate update failed: %v", err)
		return
	}
	entry.lastBitrateKbps = kbps
	entry.lastBitrateAt = now
	log.Printf("desktop encoder bitrate adapted to %d kbps", kbps)
}

func (entry *hostSession) requestKeyframe() {
	entry.stdinMu.Lock()
	stdin := entry.stdin
	entry.stdinMu.Unlock()
	if stdin == nil {
		return
	}
	if _, err := io.WriteString(stdin, "keyframe\n"); err == nil {
		log.Printf("desktop capture keyframe requested")
	}
}

type hostServer struct {
	token        string
	width        int
	height       int
	fps          int
	bitrate      int
	source       string
	inject       bool
	screenHelper string
	codecs       []string
	control      atomic.Bool
	mu           sync.Mutex
	sessions     map[string]*hostSession
	active       *hostSession
}

type offerResponse struct {
	SessionID         string                `json:"sessionId"`
	Offer             string                `json:"offer"`
	Width             int                   `json:"width"`
	Height            int                   `json:"height"`
	Codec             string                `json:"codec"`
	Displays          []desktop.DisplayInfo `json:"displays,omitempty"`
	SelectedDisplayID uint32                `json:"selectedDisplayId,omitempty"`
}

type offerRequest struct {
	Codecs      []string `json:"codecs"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	FPS         int      `json:"fps"`
	BitrateKbps int      `json:"bitrateKbps"`
	DisplayID   uint32   `json:"displayId"`
}

type answerRequest struct {
	SessionID string `json:"sessionId"`
	Answer    string `json:"answer"`
}

func main() {
	listen := flag.String("listen", "0.0.0.0:8787", "HTTP listen address")
	token := flag.String("token", "", "bearer token (generated when empty)")
	width := flag.Int("width", 1280, "capture/test-pattern width")
	height := flag.Int("height", 832, "capture/test-pattern height")
	fps := flag.Int("fps", 30, "video frame rate")
	bitrate := flag.Int("bitrate", 8000, "capture bitrate (kbps)")
	pcapPath := flag.String("pcap", "", "write paced outgoing RTP to this pcap path")
	source := flag.String("source", "test", "video source: test, screen, or ffmpeg-screen")
	codec := flag.String("codec", "auto", "video codec: auto (H.265 preferred, H.264 fallback), h264, or h265")
	screenHelper := flag.String("screen-helper", ".artifacts/anytty-screen-capture", "ScreenCaptureKit helper path")
	inject := flag.Bool("inject", true, "inject pointer/keyboard events into macOS")
	flag.Parse()

	switch *source {
	case "test", "screen", "ffmpeg-screen":
	default:
		log.Fatalf("unknown source %q (want test, screen, or ffmpeg-screen)", *source)
	}
	if *source == "screen" && runtime.GOOS != "darwin" {
		log.Fatalf("ScreenCaptureKit source requires macOS")
	}
	if *source == "screen" {
		if info, err := os.Stat(*screenHelper); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			log.Fatalf("ScreenCaptureKit helper is missing or not executable: %s (run ./scripts/build-screen-capture.sh)", *screenHelper)
		}
	}
	if *source == "ffmpeg-screen" {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			log.Fatalf("ffmpeg screen capture requires ffmpeg: %v", err)
		}
	}
	if *pcapPath != "" {
		if err := os.Setenv("ANYTTY_DESKTOP_RTP_PCAP", *pcapPath); err != nil {
			log.Fatalf("configure RTP pcap: %v", err)
		}
	}
	if *inject {
		if !endpointhost.EnsureInputAccess() {
			log.Printf("warning: macOS Accessibility permission is not granted; input will be logged but not injected")
		}
	}
	if runtime.GOOS == "darwin" {
		// ScreenCaptureKit/avfoundation returns black frames when the display
		// sleeps. Keep it awake for the lifetime of the development host.
		if _, err := exec.LookPath("caffeinate"); err == nil {
			awake := exec.Command("caffeinate", "-d", "-i", "-u", "-w", strconv.Itoa(os.Getpid()))
			if err := awake.Start(); err == nil {
				defer func() {
					_ = awake.Process.Kill()
					_ = awake.Wait()
				}()
			}
		}
	}

	if *token == "" {
		generated, err := randomHex(16)
		if err != nil {
			log.Fatalf("generate token: %v", err)
		}
		*token = generated
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		log.Printf("warning: ffmpeg is unavailable; test-pattern streams will fail")
	}

	server := newHostServerWithOptions(*token, *width, *height, *fps, *source, *inject, *screenHelper)
	server.bitrate = *bitrate
	codecs, err := devHostCodecs(*codec)
	if err != nil {
		log.Fatalf("%v", err)
	}
	server.codecs = codecs
	httpServer := &http.Server{
		Addr:              *listen,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("AnyTTY desktop dev host listening on %s", *listen)
	log.Printf("token: %s", *token)
	if *pcapPath != "" {
		log.Printf("paced RTP pcap: %s", *pcapPath)
	}
	if *source == "screen" || *source == "ffmpeg-screen" {
		videoWidth, videoHeight := server.videoSize()
		log.Printf("%s capture: %dx%d @ %d fps, %d kbps", *source, videoWidth, videoHeight, *fps, *bitrate)
	} else {
		log.Printf("test pattern: %dx%d @ %d fps, %d kbps", *width, *height, *fps, *bitrate)
	}
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
	server.closeAll()
}

func newHostServer(token string, width, height, fps int) *hostServer {
	return newHostServerWithOptions(token, width, height, fps, "test", false, "")
}

func newHostServerWithOptions(token string, width, height, fps int, source string, inject bool, screenHelper string) *hostServer {
	server := &hostServer{
		token:        token,
		width:        width,
		height:       height,
		fps:          fps,
		bitrate:      8000,
		source:       source,
		inject:       inject,
		screenHelper: screenHelper,
		codecs:       []string{desktop.VideoCodecH265, desktop.VideoCodecH264},
		sessions:     make(map[string]*hostSession),
	}
	server.control.Store(true)
	return server
}

func devHostCodecs(value string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		if runtime.GOOS == "windows" {
			// The Windows first slice uses Intel QSV H.264; HEVC requires a
			// separate hardware MFT path before it is safe to advertise.
			return []string{desktop.VideoCodecH264}, nil
		}
		return []string{desktop.VideoCodecH265, desktop.VideoCodecH264}, nil
	case "h264", "avc":
		return []string{desktop.VideoCodecH264}, nil
	case "h265", "hevc":
		if runtime.GOOS == "windows" {
			return nil, fmt.Errorf("Windows H.265 capture is not implemented yet")
		}
		return []string{desktop.VideoCodecH265, desktop.VideoCodecH264}, nil
	default:
		return nil, fmt.Errorf("unknown codec %q (want auto, h264 or h265)", value)
	}
}

func (s *hostServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/v1/desktop/offer", s.auth(s.handleOffer))
	mux.HandleFunc("/v1/desktop/answer", s.auth(s.handleAnswer))
	mux.HandleFunc("/v1/desktop/session/", s.auth(s.handleSession))
	mux.ServeHTTP(w, r)
}

func (s *hostServer) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		token := strings.TrimPrefix(header, "Bearer ")
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if s.token != "" && token != s.token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *hostServer) handleOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// This is a single-client development harness. A new offer replaces the
	// previous session so stale clients cannot keep the screen-capture device
	// (and its ffmpeg child) alive.
	var request offerRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
			http.Error(w, "invalid offer request", http.StatusBadRequest)
			return
		}
	}
	codec := desktop.SelectVideoCodec(s.codecs, request.Codecs)
	if codec == "" {
		http.Error(w, "no supported video codec", http.StatusUnavailableForLegalReasons)
		return
	}
	displays, selectedDisplay, hasDisplay := s.offerDisplays(request.DisplayID)
	if request.DisplayID != 0 && hasDisplay && selectedDisplay.ID != request.DisplayID {
		log.Printf(
			"desktop requested display %d is unavailable; falling back to %d",
			request.DisplayID,
			selectedDisplay.ID,
		)
	}
	width, height, fps, bitrateKbps := s.sessionVideoSettings(request, selectedDisplay, hasDisplay)
	s.closeAll()
	s.control.Store(true)
	entry := &hostSession{
		codec:           codec,
		width:           width,
		height:          height,
		fps:             fps,
		bitrate:         bitrateKbps,
		lastBitrateKbps: bitrateKbps,
		inputBounds:     endpointhost.MainDisplayBounds(),
	}
	if hasDisplay {
		entry.displayID = selectedDisplay.ID
		entry.inputBounds = endpointhost.DisplayInputBounds(selectedDisplay)
	}
	session, err := transportwebrtc.NewDesktopPeer(transportwebrtc.DesktopSessionOptions{
		Codec:                 codec,
		OnInput:               s.handleDesktopInput,
		OnCursorMode:          s.applyCursorMode,
		Logger:                slog.Default(),
		InitialSendBitrateBPS: bitrateKbps * 1000,
		OnTargetBitrate:       s.applyTargetBitrate,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	entry.session = session
	offer, err := session.OfferSDP()
	if err != nil {
		_ = session.Close()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	id, err := randomHex(12)
	if err != nil {
		_ = session.Close()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	s.sessions[id] = entry
	s.active = entry
	s.mu.Unlock()
	log.Printf("desktop %s: offer created codec=%s", id, codec)
	writeJSON(w, http.StatusOK, offerResponse{
		SessionID:         id,
		Offer:             offer,
		Width:             width,
		Height:            height,
		Codec:             codec,
		Displays:          displays,
		SelectedDisplayID: entry.displayID,
	})
}

type desktopControlMessage struct {
	Type string `json:"type"`
	Mode string `json:"mode"`
}

func (s *hostServer) applyCursorMode(localCursor bool) {
	if s.source != "screen" {
		return
	}
	s.mu.Lock()
	entry := s.active
	s.mu.Unlock()
	log.Printf("desktop cursor mode received local=%t entry=%t", localCursor, entry != nil)
	if entry == nil {
		return
	}
	command := "cursor on\n"
	if localCursor {
		command = "cursor off\n"
	}
	if err := entry.writeCommand(command); err != nil {
		log.Printf("desktop cursor mode failed: %v", err)
		return
	}
	log.Printf("desktop cursor mode local=%t", localCursor)
}

func (s *hostServer) applyTargetBitrate(bitrateBPS int) {
	if s.source != "screen" {
		return
	}
	s.mu.Lock()
	entry := s.active
	s.mu.Unlock()
	if entry != nil {
		entry.applyTargetBitrate(bitrateBPS)
	}
}

// handleDesktopInput enforces control/view-only on the host. The Flutter
// control toggle is only a UI hint; the endpoint must drop input itself.
func (s *hostServer) handleDesktopInput(message []byte) {
	var control desktopControlMessage
	if err := json.Unmarshal(message, &control); err == nil && control.Type == "keyframe" {
		s.mu.Lock()
		entry := s.active
		s.mu.Unlock()
		if entry != nil {
			entry.requestKeyframe()
		}
		return
	}
	if err := json.Unmarshal(message, &control); err == nil && control.Type == "control" {
		enabled := control.Mode != "viewOnly"
		if !enabled {
			// Release before dropping further input so a held mouse button or
			// modifier key cannot stay latched on the host.
			endpointhost.ReleaseHeldInput()
		}
		s.control.Store(enabled)
		mode := "control"
		if !enabled {
			mode = "viewOnly"
		}
		log.Printf("desktop control mode: %s", mode)
		return
	}
	if !s.control.Load() {
		log.Printf("desktop input ignored (view-only): %s", message)
		return
	}
	log.Printf("desktop input: %s", message)
	if !s.inject {
		return
	}
	s.mu.Lock()
	entry := s.active
	s.mu.Unlock()
	bounds := endpointhost.MainDisplayBounds()
	if entry != nil && entry.displayID != 0 {
		bounds = entry.inputBounds
	}
	if err := endpointhost.ApplyInputAt(message, bounds); err != nil {
		log.Printf("desktop input injection failed: %v", err)
	}
}

func (s *hostServer) handleAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request answerRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		http.Error(w, "invalid answer", http.StatusBadRequest)
		return
	}
	request.SessionID = strings.TrimSpace(request.SessionID)
	s.mu.Lock()
	entry := s.sessions[request.SessionID]
	s.mu.Unlock()
	if entry == nil {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	if err := entry.session.SetAnswerSDP(request.Answer); err != nil {
		log.Printf("desktop %s: answer rejected: %v", request.SessionID, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Printf("desktop %s: answer accepted", request.SessionID)
	s.startVideo(request.SessionID, entry)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *hostServer) startVideo(id string, entry *hostSession) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if current := s.sessions[id]; current == entry {
		entry.cancel = cancel
	}
	s.mu.Unlock()

	go func() {
		if err := entry.session.WaitReady(ctx); err != nil {
			cancel()
			return
		}
		var cmd *exec.Cmd
		switch s.source {
		case "screen":
			cmd = endpointhost.NativeScreenCaptureCommandForDisplayWithAudio(
				s.screenHelper,
				entry.width,
				entry.height,
				entry.fps,
				entry.bitrate,
				entry.codec,
				entry.displayID,
				true,
			)
		case "ffmpeg-screen":
			cmd = endpointhost.FFmpegScreenCaptureCommand(entry.width, entry.height, entry.fps, entry.bitrate, entry.codec)
		default:
			cmd = desktop.TestPatternCommandForCodecRate(entry.width, entry.height, entry.fps, entry.bitrate, entry.codec)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			log.Printf("desktop %s: stdout pipe: %v", id, err)
			cancel()
			return
		}
		// Surface capture-helper diagnostics. ScreenCaptureKit/VideoToolbox
		// failures otherwise look like a silent video source stall.
		cmd.Stderr = os.Stderr
		stdin, err := cmd.StdinPipe()
		if err != nil {
			log.Printf("desktop %s: stdin pipe: %v", id, err)
			cancel()
			return
		}
		var audioPipe *endpointhost.AudioPipe
		if s.source == "screen" {
			audioPipe, err = endpointhost.NewAudioPipe()
			if err != nil {
				log.Printf("desktop %s: audio pipe: %v (continuing video-only)", id, err)
				audioPipe = nil
			} else {
				audioPipe.Attach(cmd)
			}
		}
		if err := cmd.Start(); err != nil {
			if audioPipe != nil {
				audioPipe.Close()
			}
			log.Printf("desktop %s: start %s capture: %v", id, s.source, err)
			cancel()
			return
		}
		if audioPipe != nil {
			audioPipe.CloseWrite()
			entry.audioMu.Lock()
			entry.audioPipe = audioPipe
			entry.audioMu.Unlock()
			go func() {
				if err := endpointhost.StreamAudio(ctx, audioPipe.Read, entry.session); err != nil &&
					!errors.Is(err, context.Canceled) {
					log.Printf("desktop %s: audio stream: %v", id, err)
				}
			}()
			go func() {
				// ScreenCaptureKit can start without System Audio Recording
				// permission and simply never emit audio buffers. Make that
				// visible instead of leaving the phone silently muted.
				timer := time.NewTimer(3 * time.Second)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
				stats := entry.session.AudioStats()
				if !stats.Capturing {
					log.Printf(
						"desktop %s: audio inactive: no sample buffers received; "+
							"grant System Audio Recording permission to the capture helper (%+v)",
						id,
						stats,
					)
				}
			}()
		}
		s.mu.Lock()
		if current := s.sessions[id]; current == entry {
			entry.cmd = cmd
			entry.stdinMu.Lock()
			entry.stdin = stdin
			entry.stdinMu.Unlock()
		}
		s.mu.Unlock()
		log.Printf(
			"desktop %s: %s video started codec=%s width=%d height=%d fps=%d bitrate_kbps=%d",
			id, s.source, entry.codec, entry.width, entry.height, entry.fps, entry.bitrate,
		)
		if err := desktop.StreamVideo(ctx, stdout, entry.session, entry.fps, entry.codec); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("desktop %s: stream: %v", id, err)
		}
		waitErr := cmd.Wait()
		log.Printf("desktop %s: %s video process exited: %v", id, s.source, waitErr)
		cancel()
	}()
}

func (s *hostServer) offerDisplays(requested uint32) ([]desktop.DisplayInfo, desktop.DisplayInfo, bool) {
	if s.source != "screen" || runtime.GOOS != "darwin" {
		return nil, desktop.DisplayInfo{}, false
	}
	displays, err := endpointhost.ListDisplays(s.screenHelper)
	if err != nil {
		log.Printf("desktop display probe failed: %v", err)
		return nil, desktop.DisplayInfo{}, false
	}
	selected, ok := endpointhost.SelectDisplay(displays, requested)
	return displays, selected, ok
}

func (s *hostServer) sessionVideoSettings(request offerRequest, selected desktop.DisplayInfo, hasDisplay bool) (int, int, int, int) {
	width, height := s.width, s.height
	if request.Width > 0 {
		width = request.Width
	}
	if request.Height > 0 {
		height = request.Height
	}
	if s.source == "screen" || s.source == "ffmpeg-screen" {
		if hasDisplay {
			if screenWidth, screenHeight := endpointhost.ScreenVideoSizeForDisplay(width, selected); screenHeight > 0 {
				width, height = screenWidth, screenHeight
			}
		} else if screenWidth, screenHeight := endpointhost.ScreenVideoSize(width); screenHeight > 0 {
			width, height = screenWidth, screenHeight
		}
	}
	fps := s.fps
	if request.FPS > 0 {
		fps = clampInt(request.FPS, 1, 60)
	}
	bitrate := s.bitrate
	if request.BitrateKbps > 0 {
		bitrate = clampInt(request.BitrateKbps, 500, 100000)
	}
	return clampInt(width, 320, 3840), clampInt(height, 180, 2160), fps, bitrate
}

func clampInt(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func (s *hostServer) videoSize() (int, int) {
	if s.source != "screen" && s.source != "ffmpeg-screen" {
		return s.width, s.height
	}
	if runtime.GOOS != "darwin" {
		return s.width, s.height
	}
	displayWidth, displayHeight := endpointhost.ScreenDisplaySize()
	if displayWidth <= 0 || displayHeight <= 0 {
		return s.width, s.height
	}
	height := int(math.Round(
		float64(s.width) * float64(displayHeight) / float64(displayWidth),
	))
	if height < 2 {
		return s.width, s.height
	}
	if height%2 != 0 {
		height++
	}
	return s.width, height
}

func (s *hostServer) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/desktop/session/")
	s.mu.Lock()
	entry := s.sessions[id]
	delete(s.sessions, id)
	if s.active == entry {
		s.active = nil
	}
	s.mu.Unlock()
	if entry == nil {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	closeHostSession(entry)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *hostServer) closeAll() {
	s.mu.Lock()
	sessions := make([]*hostSession, 0, len(s.sessions))
	for id, entry := range s.sessions {
		delete(s.sessions, id)
		sessions = append(sessions, entry)
	}
	s.active = nil
	s.mu.Unlock()
	for _, entry := range sessions {
		closeHostSession(entry)
	}
}

func closeHostSession(entry *hostSession) {
	endpointhost.ReleaseHeldInput()
	if entry.cancel != nil {
		entry.cancel()
	}
	entry.stdinMu.Lock()
	stdin := entry.stdin
	entry.stdin = nil
	entry.stdinMu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	if entry.cmd != nil && entry.cmd.Process != nil {
		_ = entry.cmd.Process.Kill()
	}
	entry.audioMu.Lock()
	audioPipe := entry.audioPipe
	entry.audioPipe = nil
	entry.audioMu.Unlock()
	if audioPipe != nil {
		audioPipe.Close()
	}
	_ = entry.session.Close()
}

func randomHex(bytes int) (string, error) {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
