package desktop

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

func TestClientAnswersHostAndReceivesVideoAndInput(t *testing.T) {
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

	input := make(chan string, 1)
	host, err := NewSession(SessionOptions{
		OnInput: func(message []byte) {
			select {
			case input <- string(message):
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = host.Close() }()

	video := make(chan media.Sample, 1)
	client, err := NewClient(ClientOptions{
		OnVideo: func(sample media.Sample) {
			select {
			case video <- sample:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Close() }()

	offer, err := host.Offer()
	if err != nil {
		t.Fatalf("host Offer: %v", err)
	}
	answer, err := client.Answer(offer)
	if err != nil {
		t.Fatalf("client Answer: %v", err)
	}
	if err := host.SetAnswer(answer); err != nil {
		t.Fatalf("host SetAnswer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := host.WaitReady(ctx); err != nil {
		t.Fatalf("host WaitReady: %v", err)
	}
	if err := client.WaitReady(ctx); err != nil {
		t.Fatalf("client WaitReady: %v", err)
	}
	if err := client.WaitInputReady(ctx); err != nil {
		t.Fatalf("client WaitInputReady: %v", err)
	}

	const message = `{"type":"key","keyCode":"KeyA","down":true}`
	if err := client.SendInput([]byte(message)); err != nil {
		t.Fatalf("SendInput: %v", err)
	}
	select {
	case got := <-input:
		if got != message {
			t.Fatalf("host input = %q, want %q", got, message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("host did not receive the client input")
	}

	cmd := TestPatternCommand(320, 180, 30)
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
	streamErr := make(chan error, 1)
	go func() {
		streamErr <- StreamH264(streamCtx, stdout, host, 30)
	}()

	select {
	case sample := <-video:
		if len(sample.Data) == 0 {
			t.Fatal("received an empty H.264 sample")
		}
		if !bytes.Contains(sample.Data, []byte{0, 0, 1}) {
			t.Fatalf("H.264 sample has no Annex-B start code: %x", sample.Data[:min(len(sample.Data), 16)])
		}
	case err := <-streamErr:
		t.Fatalf("StreamH264: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("client did not receive an H.264 access unit")
	}
}
