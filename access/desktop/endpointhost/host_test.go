package endpointhost

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

type testBufferWriteCloser struct {
	*bytes.Buffer
}

func (testBufferWriteCloser) Close() error { return nil }

func TestEndpointDefaultsMatchLowLatencyProfile(t *testing.T) {
	host, err := New(Config{Source: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if host.cfg.Width != 1280 || host.cfg.Height != 832 {
		t.Fatalf("desktop defaults = %dx%d, want 1280x832", host.cfg.Width, host.cfg.Height)
	}
	if host.cfg.FPS != 30 {
		t.Fatalf("desktop default fps = %d, want 30", host.cfg.FPS)
	}
	if host.cfg.BitrateKbps != 8000 {
		t.Fatalf("desktop default bitrate = %d kbps, want 8000", host.cfg.BitrateKbps)
	}
}

func TestAdaptiveEncoderBitratePolicy(t *testing.T) {
	now := time.Unix(1000, 0)
	if got := shouldApplyEncoderBitrate(now, 8000, time.Time{}, 7000, 8000); got != 0 {
		t.Fatalf("12.5%% change = %d, want throttled", got)
	}
	if got := shouldApplyEncoderBitrate(now, 8000, time.Time{}, 6000, 8000); got != 6000 {
		t.Fatalf("25%% change = %d, want 6000", got)
	}
	if got := shouldApplyEncoderBitrate(now.Add(time.Second), 6000, now, 12000, 30000); got != 0 {
		t.Fatalf("change inside the rate limit = %d, want throttled", got)
	}
	if got := shouldApplyEncoderBitrate(now.Add(3*time.Second), 6000, now, 12000, 30000); got != 12000 {
		t.Fatalf("change after the rate limit = %d, want 12000", got)
	}
	if got := shouldApplyEncoderBitrate(now, 8000, time.Time{}, 1000, 8000); got != minAdaptiveEncoderKbps {
		t.Fatalf("low target = %d, want clamp %d", got, minAdaptiveEncoderKbps)
	}
	if got := shouldApplyEncoderBitrate(now, 4000, time.Time{}, 90000, 8000); got != 8000 {
		t.Fatalf("high target = %d, want selected-profile ceiling 8000", got)
	}
}

func TestInitialAdaptiveBitrateCapsStartupBurst(t *testing.T) {
	if got := initialAdaptiveBitrateKbps(2560, 1600, 60, 100000); got != 16000 {
		t.Fatalf("2K60 with 100Mbps ceiling started at %d kbps, want 16000", got)
	}
	if got := initialAdaptiveBitrateKbps(1920, 1080, 60, 100000); got != 16000 {
		t.Fatalf("1080p60 with 100Mbps ceiling started at %d kbps, want 16000", got)
	}
	if got := initialAdaptiveBitrateKbps(1710, 1112, 60, 100000); got != 12000 {
		t.Fatalf("1710x1112@60 with 100Mbps ceiling started at %d kbps, want 12000", got)
	}
	if got := initialAdaptiveBitrateKbps(1280, 832, 30, 8000); got != 8000 {
		t.Fatalf("default 1280x832@30 with 8Mbps ceiling started at %d kbps, want 8000", got)
	}
	if got := initialAdaptiveBitrateKbps(2560, 1600, 60, 6000); got != 6000 {
		t.Fatalf("low 6Mbps ceiling started at %d kbps, want 6000", got)
	}
}

func TestAdaptiveBitrateWritesOnlyForNativeScreenSource(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	session := &Session{
		adaptiveBitrate:        true,
		bitrateKbps:            8000,
		lastEncoderBitrateKbps: 8000,
		captureIn:              testBufferWriteCloser{&output},
		logger:                 logger,
	}
	session.handleTargetBitrate(1_000_000)
	if got := output.String(); got != "bitrate 2000\n" {
		t.Fatalf("adaptive bitrate command = %q, want clamped 2000 kbps", got)
	}

	output.Reset()
	fixed := &Session{
		adaptiveBitrate: false,
		captureIn:       testBufferWriteCloser{&output},
		logger:          logger,
	}
	fixed.handleTargetBitrate(4_000_000)
	if output.Len() != 0 {
		t.Fatalf("fixed-profile source wrote adaptive command %q", output.String())
	}
}

func TestRequestKeyframeDebouncesRapidStorms(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	session := &Session{
		captureIn:           testBufferWriteCloser{&output},
		logger:              logger,
		minKeyframeInterval: 1000 * time.Millisecond,
		nowFn:               func() time.Time { return now },
	}

	// Simulate all 3 IDR entry points firing within 4ms (congestion recovery,
	// transport OnKeyframeRequest, and JSON input {"type":"keyframe"}).
	session.RequestKeyframe()
	now = now.Add(2 * time.Millisecond)
	session.HandleInput([]byte(`{"type":"keyframe"}`))
	now = now.Add(2 * time.Millisecond)
	session.RequestKeyframe()

	if got := output.String(); got != "keyframe\n" {
		t.Fatalf("rapid keyframe storm wrote %q, want single coalesced \"keyframe\\n\"", got)
	}

	// Still within 1000ms window -> throttled.
	now = now.Add(990 * time.Millisecond)
	session.RequestKeyframe()
	if got := output.String(); got != "keyframe\n" {
		t.Fatalf("keyframe before 1s interval wrote %q, want still single", got)
	}

	// Once >= 1000ms has elapsed since first IDR -> next request succeeds.
	now = now.Add(10 * time.Millisecond)
	session.HandleInput([]byte(`{"type":"keyframe"}`))
	if got := output.String(); got != "keyframe\nkeyframe\n" {
		t.Fatalf("keyframe after 1s interval wrote %q, want two keyframes", got)
	}
}

func TestOpenRequestBitrateCapsInitialAndCeiling(t *testing.T) {
	host, err := New(Config{
		Source:      "screen",
		Width:       2560,
		Height:      1600,
		FPS:         60,
		BitrateKbps: 50000,
		CaptureCommand: func(int, int, int, int) *exec.Cmd {
			return exec.Command("true")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	sink := newFakeMediaSink()
	sess, err := host.newSession(desktop.OpenRequest{
		Width:              2560,
		Height:             1600,
		FPS:                60,
		BitrateKbps:        50000,
		InitialBitrateKbps: 5000,
		MaxBitrateKbps:     20000,
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()

	if sess.bitrateKbps != 20000 {
		t.Fatalf("ceiling bitrateKbps = %d, want 20000", sess.bitrateKbps)
	}
	if sess.initialBitrateKbps != 5000 {
		t.Fatalf("initialBitrateKbps = %d, want 5000", sess.initialBitrateKbps)
	}
	if got := sess.InitialBitrateBPS(); got != 5_000_000 {
		t.Fatalf("InitialBitrateBPS() = %d, want 5_000_000", got)
	}
}

func newInputTestHost(t *testing.T, viewOnly bool, inject func([]byte)) *Host {
	t.Helper()
	host, err := New(Config{
		Source: "test",
		Width:  320, Height: 180, FPS: 30,
		Inject:   true,
		ViewOnly: viewOnly,
		InputInjector: func(message []byte) error {
			inject(message)
			return nil
		},
		CaptureCommand: func(int, int, int, int) *exec.Cmd {
			return exec.Command("true")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	return host
}

type fakeMediaSink struct {
	frames chan sharedtransport.MediaFrame
	done   chan struct{}

	closeOnce sync.Once

	mu           sync.Mutex
	target       func(int64)
	backpressure func(bool)
}

func newFakeMediaSink() *fakeMediaSink {
	return &fakeMediaSink{
		frames: make(chan sharedtransport.MediaFrame, 64),
		done:   make(chan struct{}),
	}
}

func (sink *fakeMediaSink) SendFrame(ctx context.Context, frame sharedtransport.MediaFrame) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-sink.done:
		return context.Canceled
	case sink.frames <- frame:
		return nil
	}
}

func (*fakeMediaSink) RequestKeyframe() {}
func (*fakeMediaSink) SetBitrate(int64) {}

func (sink *fakeMediaSink) OnTargetBitrate(callback func(int64)) {
	sink.mu.Lock()
	sink.target = callback
	sink.mu.Unlock()
}

func (sink *fakeMediaSink) OnBackpressure(callback func(bool)) {
	sink.mu.Lock()
	sink.backpressure = callback
	sink.mu.Unlock()
}

func (sink *fakeMediaSink) Done() <-chan struct{} { return sink.done }

func (sink *fakeMediaSink) Close() {
	sink.closeOnce.Do(func() { close(sink.done) })
}

func connectTestDesktop(t *testing.T, host *Host, request desktop.OpenRequest) (*Session, *fakeMediaSink, desktop.OpenResult) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sink := newFakeMediaSink()
	t.Cleanup(sink.Close)
	endpoint, result, err := host.Open(ctx, request, sink)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	session, ok := endpoint.(*Session)
	if !ok {
		t.Fatalf("endpoint session type = %T", endpoint)
	}
	t.Cleanup(func() { _ = session.Close() })
	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return session, sink, result
}

func TestEndpointDropsInputWhileViewOnly(t *testing.T) {
	input := make(chan string, 8)
	host := newInputTestHost(t, false, func(message []byte) {
		input <- string(message)
	})
	session, _, offer := connectTestDesktop(t, host, desktop.OpenRequest{ViewOnly: true})
	if !offer.ViewOnly {
		t.Fatal("view-only open request did not produce a view-only offer")
	}

	session.HandleInput([]byte(`{"type":"pointer","x":0.5,"y":0.5,"down":true}`))
	session.HandleInput([]byte(`{"type":"control","mode":"control"}`))
	select {
	case message := <-input:
		t.Fatalf("view-only endpoint injected %q", message)
	case <-time.After(400 * time.Millisecond):
	}

	if err := session.SetViewOnly(false); err != nil {
		t.Fatal(err)
	}
	session.HandleInput([]byte(`{"type":"pointer","x":0.25,"y":0.75,"down":true}`))
	select {
	case message := <-input:
		if !bytes.Contains([]byte(message), []byte(`"pointer"`)) {
			t.Fatalf("control input = %q", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("control input did not reach the endpoint injector")
	}

	if err := session.SetViewOnly(true); err != nil {
		t.Fatal(err)
	}
	session.HandleInput([]byte(`{"type":"control","mode":"control"}`))
	session.HandleInput([]byte(`{"type":"pointer","x":0.9,"y":0.9,"down":true}`))
	select {
	case message := <-input:
		t.Fatalf("data-channel control bypassed view-only: %q", message)
	case <-time.After(400 * time.Millisecond):
	}
}

func TestEndpointViewOnlyPolicyOverridesClientControl(t *testing.T) {
	input := make(chan string, 1)
	host := newInputTestHost(t, true, func(message []byte) {
		input <- string(message)
	})
	session, _, offer := connectTestDesktop(t, host, desktop.OpenRequest{ViewOnly: false})
	if !offer.ViewOnly {
		t.Fatal("endpoint view-only policy was not applied to the offer")
	}
	if err := session.SetViewOnly(false); err != nil {
		t.Fatal(err)
	}
	session.HandleInput([]byte(`{"type":"pointer","x":0.5,"y":0.5,"down":true}`))
	select {
	case message := <-input:
		t.Fatalf("view-only policy was bypassed: %q", message)
	case <-time.After(400 * time.Millisecond):
	}
}

func TestEndpointForwardsDecoderKeyframeRequestsToCapture(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	target := filepath.Join(t.TempDir(), "keyframe")
	command := exec.Command(
		"sh", "-c",
		`read line; printf '%s' "$line" > "$1"`,
		"sh", target,
	)
	host, err := New(Config{
		Source: "test", Width: 320, Height: 180, FPS: 30,
		CaptureCommandForCodec: func(int, int, int, int, string) *exec.Cmd {
			return command
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	session, _, _ := connectTestDesktop(t, host, desktop.OpenRequest{})
	session.HandleInput([]byte(`{"type":"keyframe"}`))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		payload, err := os.ReadFile(target)
		if err == nil {
			if string(payload) != "keyframe" {
				t.Fatalf("capture helper stdin = %q, want keyframe", payload)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("keyframe request did not reach the capture helper stdin")
}

func TestEndpointStartsOnlyOneDesktopSession(t *testing.T) {
	host := newInputTestHost(t, false, func([]byte) {})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	first, _, err := host.Open(ctx, desktop.OpenRequest{}, newFakeMediaSink())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	if _, _, err := host.Open(ctx, desktop.OpenRequest{}, newFakeMediaSink()); err == nil {
		t.Fatal("second endpoint desktop session unexpectedly opened")
	}
}

func TestEndpointReleasesHostSlotWhenCaptureFails(t *testing.T) {
	host, err := New(Config{
		Source: "test", Width: 320, Height: 180, FPS: 30, Inject: false,
		CaptureCommand: func(int, int, int, int) *exec.Cmd {
			// Command guaranteed to fail on Start.
			return exec.Command("/nonexistent/anytty-capture-helper-missing")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first, _, err := host.Open(ctx, desktop.OpenRequest{}, newFakeMediaSink())
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if err := first.Start(ctx); err != nil {
		t.Fatalf("first Start: %v", err)
	}
	select {
	case <-first.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("failed capture did not close session and release host slot")
	}

	second, _, err := host.Open(ctx, desktop.OpenRequest{}, newFakeMediaSink())
	if err != nil {
		t.Fatalf("second Open after failed capture returned error (slot leaked): %v", err)
	}
	_ = second.Close()
}

func TestEndpointStreamsH265TestPattern(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	encoder := "libx265"
	if runtime.GOOS == "darwin" {
		encoder = "hevc_videotoolbox"
	}
	if err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-h", "encoder="+encoder).Run(); err != nil {
		t.Skipf("ffmpeg encoder %s is unavailable", encoder)
	}

	host, err := New(Config{
		Source: "test", Width: 320, Height: 180, FPS: 30, Inject: false,
		Codecs: []string{"h265", "h264"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	_, sink, result := connectTestDesktop(t, host, desktop.OpenRequest{
		Codecs: []string{"h265", "h264"},
	})
	if result.Codec != "h265" {
		t.Fatalf("result codec = %q, want h265", result.Codec)
	}
	select {
	case frame := <-sink.frames:
		if frame.Track != sharedtransport.MediaTrackVideo || !frame.IsKeyframe {
			t.Fatalf("first frame track=%d keyframe=%t, want video keyframe", frame.Track, frame.IsKeyframe)
		}
		if len(frame.Data) == 0 {
			t.Fatal("endpoint streamed an empty H.265 sample")
		}
		if !bytes.Contains(frame.Data, []byte{0, 0, 1}) {
			t.Fatalf("endpoint H.265 sample has no Annex-B start code: %x", frame.Data[:min(len(frame.Data), 16)])
		}
	case <-time.After(20 * time.Second):
		t.Fatal("endpoint did not stream an H.265 test-pattern frame")
	}
}

func TestEndpointStreamsTestPattern(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	encoder := "libx264"
	if runtime.GOOS == "darwin" {
		encoder = "h264_videotoolbox"
	}
	if err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-h", "encoder="+encoder).Run(); err != nil {
		t.Skipf("ffmpeg encoder %s is unavailable", encoder)
	}

	host, err := New(Config{
		Source: "test", Width: 320, Height: 180, FPS: 30, Inject: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	_, sink, _ := connectTestDesktop(t, host, desktop.OpenRequest{})
	select {
	case frame := <-sink.frames:
		if frame.Track != sharedtransport.MediaTrackVideo || !frame.IsKeyframe {
			t.Fatalf("first frame track=%d keyframe=%t, want video keyframe", frame.Track, frame.IsKeyframe)
		}
		if len(frame.Data) == 0 {
			t.Fatal("endpoint streamed an empty H.264 sample")
		}
		if !bytes.Contains(frame.Data, []byte{0, 0, 1}) {
			t.Fatalf("endpoint sample has no Annex-B start code: %x", frame.Data[:min(len(frame.Data), 16)])
		}
	case <-time.After(20 * time.Second):
		t.Fatal("endpoint did not stream a test-pattern frame")
	}
}
