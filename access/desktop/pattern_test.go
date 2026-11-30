package desktop

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestAnnexBParserGroupsAccessUnitsAcrossChunks(t *testing.T) {
	sps := []byte{0x00, 0x00, 0x00, 0x01, 0x67, 0x64, 0x00, 0x1f}
	pps := []byte{0x00, 0x00, 0x01, 0x68, 0xee, 0x3c}
	idr := []byte{0x00, 0x00, 0x01, 0x65, 0x88, 0x84}
	pframe := []byte{0x00, 0x00, 0x01, 0x41, 0x9a, 0x00}
	stream := bytes.Join([][]byte{sps, pps, idr, pframe}, nil)

	parser := newAnnexBParser()
	var units [][]byte
	for _, b := range stream {
		units = append(units, parser.push([]byte{b})...)
	}

	if len(units) != 1 {
		t.Fatalf("completed access units = %d, want 1", len(units))
	}
	first := units[0]
	for _, want := range [][]byte{
		{0x67, 0x64, 0x00, 0x1f},
		{0x68, 0xee, 0x3c},
		{0x65, 0x88, 0x84},
	} {
		if !bytes.Contains(first, want) {
			t.Fatalf("first access unit is missing %x", want)
		}
	}

	tail := parser.flush()
	if !bytes.Contains(tail, []byte{0x41, 0x9a, 0x00}) {
		t.Fatalf("tail is missing the P frame: %x", tail)
	}
	if bytes.Contains(tail, []byte{0x65, 0x88, 0x84}) {
		t.Fatal("tail accidentally contains the previous IDR frame")
	}
}

func TestTestPatternCommandUsesHardwareEncoderOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("VideoToolbox test-pattern selection is macOS-specific")
	}
	cmd := TestPatternCommand(640, 360, 30)
	if !strings.Contains(strings.Join(cmd.Args, " "), "h264_videotoolbox") {
		t.Fatalf("test pattern command does not use VideoToolbox: %v", cmd.Args)
	}
}

func TestSessionStreamsH264Pattern(t *testing.T) {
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

	session, err := NewSession(SessionOptions{})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = session.Close() }()

	offer, err := session.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	client, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("client peer: %v", err)
	}
	defer func() { _ = client.Close() }()

	tracks := make(chan *webrtc.TrackRemote, 1)
	client.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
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
	<-webrtc.GatheringCompletePromise(client)
	if err := session.SetAnswer(*client.LocalDescription()); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := session.WaitReady(ctx); err != nil {
		t.Fatalf("WaitReady: %v", err)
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
		streamErr <- StreamH264(streamCtx, stdout, session, 30)
	}()

	// Pion calls OnTrack after it peeks the first RTP packet, so the test must
	// start the encoder before waiting for the receiver.
	var track *webrtc.TrackRemote
	select {
	case track = <-tracks:
	case err := <-streamErr:
		t.Fatalf("StreamH264: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("client did not receive the desktop video track")
	}
	if track.Codec().MimeType != webrtc.MimeTypeH264 {
		t.Fatalf("video codec = %q, want %q", track.Codec().MimeType, webrtc.MimeTypeH264)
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
