package webrtc

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	pion "github.com/pion/webrtc/v4"
)

func TestDesktopPeerStreamsH264Pattern(t *testing.T) {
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

	session, err := NewDesktopPeer(DesktopSessionOptions{})
	if err != nil {
		t.Fatalf("NewDesktopPeer: %v", err)
	}
	defer func() { _ = session.Close() }()

	offer, err := session.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	client, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("client peer: %v", err)
	}
	defer func() { _ = client.Close() }()

	tracks := make(chan *pion.TrackRemote, 1)
	client.OnTrack(func(track *pion.TrackRemote, _ *pion.RTPReceiver) {
		select {
		case tracks <- track:
		default:
		}
	})

	if err := client.SetRemoteDescription(offer); err != nil {
		t.Fatalf("client SetRemoteDescription: %v", err)
	}
	answer, err := client.CreateAnswer(nil)
	if err != nil {
		t.Fatalf("CreateAnswer: %v", err)
	}
	if err := client.SetLocalDescription(answer); err != nil {
		t.Fatalf("SetLocalDescription: %v", err)
	}
	<-pion.GatheringCompletePromise(client)
	if err := session.SetAnswer(*client.LocalDescription()); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := session.WaitReady(ctx); err != nil {
		t.Fatalf("WaitReady: %v", err)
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
	streamErr := make(chan error, 1)
	go func() {
		streamErr <- desktop.StreamH264(streamCtx, stdout, session, 30)
	}()

	// Pion calls OnTrack after it peeks the first RTP packet, so the test must
	// start the encoder before waiting for the receiver.
	var track *pion.TrackRemote
	select {
	case track = <-tracks:
	case err := <-streamErr:
		t.Fatalf("StreamH264: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("client did not receive the desktop video track")
	}
	if track.Codec().MimeType != pion.MimeTypeH264 {
		t.Fatalf("video codec = %q, want %q", track.Codec().MimeType, pion.MimeTypeH264)
	}

	payloads := make(chan []byte, 1)
	readErr := make(chan error, 1)
	go func() {
		packet, _, err := track.ReadRTP()
		if err != nil {
			readErr <- err
			return
		}
		payloads <- packet.Payload
	}()

	select {
	case payload := <-payloads:
		if len(payload) == 0 {
			t.Fatal("received an empty RTP payload")
		}
	case err := <-readErr:
		t.Fatalf("ReadRTP: %v", err)
	case err := <-streamErr:
		t.Fatalf("StreamH264: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for the H.264 RTP stream")
	}
}

func TestDesktopPeerStreamsH265Pattern(t *testing.T) {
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

	session, err := NewDesktopPeer(DesktopSessionOptions{Codec: desktop.VideoCodecH265})
	if err != nil {
		t.Fatalf("NewDesktopPeer: %v", err)
	}
	defer func() { _ = session.Close() }()
	if session.Codec() != desktop.VideoCodecH265 {
		t.Fatalf("session codec = %q", session.Codec())
	}
	offer, err := session.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	video := make(chan sharedtransport.MediaFrame, 1)
	client, err := NewDesktopClient(DesktopClientOptions{
		OnVideo: func(frame sharedtransport.MediaFrame) {
			select {
			case video <- frame:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewDesktopClient: %v", err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.Answer(offer)
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	if err := session.SetAnswer(answer); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}

	cmd := desktop.TestPatternCommandForCodec(320, 180, 30, desktop.VideoCodecH265)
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	streamErr := make(chan error, 1)
	go func() {
		streamErr <- desktop.StreamVideo(ctx, stdout, session, 30, desktop.VideoCodecH265)
	}()

	select {
	case frame := <-video:
		if len(frame.Data) == 0 {
			t.Fatal("received an empty H.265 access unit")
		}
		if !frame.IsKeyframe {
			t.Fatal("first H.265 access unit is not marked as a keyframe")
		}
		if !bytes.Contains(frame.Data, []byte{0, 0, 1}) {
			t.Fatalf("H.265 sample has no Annex-B start code: %x", frame.Data[:min(len(frame.Data), 16)])
		}
		// HEVC VPS/SPS/PPS or an IRAP NAL type must be present.
		if !containsH265NAL(frame.Data, 32) && !containsH265NAL(frame.Data, 33) &&
			!containsH265NAL(frame.Data, 19) && !containsH265NAL(frame.Data, 20) {
			t.Fatalf("H.265 sample has no parameter set or IDR: %x", frame.Data[:min(len(frame.Data), 32)])
		}
	case err := <-streamErr:
		t.Fatalf("StreamVideo: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for H.265 video")
	}
}

func containsH265NAL(data []byte, want int) bool {
	for {
		index := bytes.Index(data, []byte{0, 0, 1})
		if index < 0 {
			return false
		}
		data = data[index+3:]
		if len(data) >= 2 && (int(data[0])>>1)&0x3f == want {
			return true
		}
	}
}
