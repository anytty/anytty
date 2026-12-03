package enginehost

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/engine/binding"
	"github.com/pion/webrtc/v4"
)

func TestHostDesktopSessionWakesPollerWhenPeerCloses(t *testing.T) {
	endpoint, err := desktop.NewSession(desktop.SessionOptions{})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = endpoint.Close() }()

	offer, err := endpoint.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	host := &Host{}
	defer func() { _ = host.CloseDesktop() }()
	answer, err := host.StartDesktop(context.Background(), offer.SDP)
	if err != nil {
		t.Fatalf("StartDesktop: %v", err)
	}
	if err := endpoint.SetAnswer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  answer,
	}); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := endpoint.WaitReady(ctx); err != nil {
		t.Fatalf("endpoint WaitReady: %v", err)
	}

	host.desktop.mu.Lock()
	client := host.desktop.client
	host.desktop.mu.Unlock()
	if client == nil {
		t.Fatal("StartDesktop did not retain the Go client")
	}

	pollErr := make(chan error, 1)
	go func() {
		_, err := host.NextDesktopVideo(ctx)
		pollErr <- err
	}()

	// Closing the client locally fires the peer-state callback. The host must
	// wake the blocked video poller so the native reader can report the close.
	_ = client.Close()

	select {
	case err := <-pollErr:
		if !errors.Is(err, binding.ErrClosed) {
			t.Fatalf("NextDesktopVideo after peer close = %v, want ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("NextDesktopVideo did not wake after the peer closed")
	}
}

func TestHostDesktopSessionStreamsVideo(t *testing.T) {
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

	endpoint, err := desktop.NewSession(desktop.SessionOptions{})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = endpoint.Close() }()

	offer, err := endpoint.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	host := &Host{}
	defer func() { _ = host.CloseDesktop() }()
	answer, err := host.StartDesktop(context.Background(), offer.SDP)
	if err != nil {
		t.Fatalf("StartDesktop: %v", err)
	}
	if strings.TrimSpace(answer) == "" {
		t.Fatal("StartDesktop returned an empty answer")
	}
	if err := endpoint.SetAnswer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  answer,
	}); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := endpoint.WaitReady(ctx); err != nil {
		t.Fatalf("endpoint WaitReady: %v", err)
	}

	cmd := desktop.TestPatternCommand(320, 180, 30)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start ffmpeg: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()
	go func() {
		_ = desktop.StreamH264(streamCtx, stdout, endpoint, 30)
	}()

	frame, err := host.NextDesktopVideo(ctx)
	if err != nil {
		t.Fatalf("NextDesktopVideo: %v", err)
	}
	if len(frame) == 0 {
		t.Fatal("desktop video frame is empty")
	}
	if !bytes.Contains(frame, []byte{0, 0, 1}) {
		t.Fatalf("desktop video frame has no Annex-B start code: %x", frame[:min(len(frame), 16)])
	}
}

func TestEnqueueDesktopFrameDropSignalsDamage(t *testing.T) {
	frames := make(chan []byte, 2)
	frames <- []byte("old-1")
	frames <- []byte("old-2")
	if enqueueDesktopFrame(frames, []byte("newest")) {
		t.Fatal("enqueue should report the drop")
	}
	if got := string(<-frames); got != desktopVideoDamageMarker {
		t.Fatalf("first frame after drop = %q, want damage marker", got)
	}
	if got := string(<-frames); got != "newest" {
		t.Fatalf("newest frame = %q, want newest", got)
	}
}
