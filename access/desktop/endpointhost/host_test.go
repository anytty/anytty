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
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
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

func connectTestDesktop(t *testing.T, host *Host, request desktop.EndpointOpenRequest) (*Session, *desktop.Client, desktop.EndpointOffer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	endpoint, offer, err := host.Open(ctx, request)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	session, ok := endpoint.(*Session)
	if !ok {
		t.Fatalf("endpoint session type = %T", endpoint)
	}
	t.Cleanup(func() { _ = session.Close() })
	client, err := desktop.NewClient(desktop.ClientOptions{})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	answer, err := client.Answer(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP})
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	if err := session.SetAnswer(ctx, answer.SDP); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}
	if err := client.WaitInputReady(ctx); err != nil {
		t.Fatalf("WaitInputReady: %v", err)
	}
	return session, client, offer
}

func TestEndpointDropsInputWhileViewOnly(t *testing.T) {
	input := make(chan string, 8)
	host := newInputTestHost(t, false, func(message []byte) {
		input <- string(message)
	})
	session, client, offer := connectTestDesktop(t, host, desktop.EndpointOpenRequest{ViewOnly: true})
	if !offer.ViewOnly {
		t.Fatal("view-only open request did not produce a view-only offer")
	}

	if err := client.SendInput([]byte(`{"type":"pointer","x":0.5,"y":0.5,"down":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := client.SendInput([]byte(`{"type":"control","mode":"control"}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-input:
		t.Fatalf("view-only endpoint injected %q", message)
	case <-time.After(400 * time.Millisecond):
	}

	if err := session.SetViewOnly(false); err != nil {
		t.Fatal(err)
	}
	if err := client.SendInput([]byte(`{"type":"pointer","x":0.25,"y":0.75,"down":true}`)); err != nil {
		t.Fatal(err)
	}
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
	if err := client.SendInput([]byte(`{"type":"control","mode":"control"}`)); err != nil {
		t.Fatal(err)
	}
	if err := client.SendInput([]byte(`{"type":"pointer","x":0.9,"y":0.9,"down":true}`)); err != nil {
		t.Fatal(err)
	}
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
	session, client, offer := connectTestDesktop(t, host, desktop.EndpointOpenRequest{ViewOnly: false})
	if !offer.ViewOnly {
		t.Fatal("endpoint view-only policy was not applied to the offer")
	}
	if err := session.SetViewOnly(false); err != nil {
		t.Fatal(err)
	}
	if err := client.SendInput([]byte(`{"type":"pointer","x":0.5,"y":0.5,"down":true}`)); err != nil {
		t.Fatal(err)
	}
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

	_, client, _ := connectTestDesktop(t, host, desktop.EndpointOpenRequest{})
	if err := client.SendInput([]byte(`{"type":"keyframe"}`)); err != nil {
		t.Fatal(err)
	}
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
	first, _, err := host.Open(ctx, desktop.EndpointOpenRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	if _, _, err := host.Open(ctx, desktop.EndpointOpenRequest{}); err == nil {
		t.Fatal("second endpoint desktop session unexpectedly opened")
	}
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

	video := make(chan []byte, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	endpoint, offer, err := host.Open(ctx, desktop.EndpointOpenRequest{
		Codecs: []string{"h265", "h264"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = endpoint.Close() }()
	if offer.Codec != "h265" {
		t.Fatalf("offer codec = %q, want h265", offer.Codec)
	}
	client, err := desktop.NewClient(desktop.ClientOptions{
		OnVideo: func(sample media.Sample) {
			select {
			case video <- append([]byte(nil), sample.Data...):
			default:
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.Answer(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP})
	if err != nil {
		t.Fatal(err)
	}
	if err := endpoint.SetAnswer(ctx, answer.SDP); err != nil {
		t.Fatal(err)
	}
	select {
	case frame := <-video:
		if len(frame) == 0 {
			t.Fatal("endpoint streamed an empty H.265 sample")
		}
		if !bytes.Contains(frame, []byte{0, 0, 1}) {
			t.Fatalf("endpoint H.265 sample has no Annex-B start code: %x", frame[:min(len(frame), 16)])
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

	video := make(chan []byte, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	endpoint, offer, err := host.Open(ctx, desktop.EndpointOpenRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = endpoint.Close() }()
	client, err := desktop.NewClient(desktop.ClientOptions{
		OnVideo: func(sample media.Sample) {
			select {
			case video <- append([]byte(nil), sample.Data...):
			default:
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.Answer(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP})
	if err != nil {
		t.Fatal(err)
	}
	if err := endpoint.SetAnswer(ctx, answer.SDP); err != nil {
		t.Fatal(err)
	}
	select {
	case frame := <-video:
		if len(frame) == 0 {
			t.Fatal("endpoint streamed an empty H.264 sample")
		}
		if !bytes.Contains(frame, []byte{0, 0, 1}) {
			t.Fatalf("endpoint sample has no Annex-B start code: %x", frame[:min(len(frame), 16)])
		}
	case <-time.After(20 * time.Second):
		t.Fatal("endpoint did not stream a test-pattern frame")
	}
}
