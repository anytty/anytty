package enginehost

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/pion/webrtc/v4"
)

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
