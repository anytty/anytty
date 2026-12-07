package webrtc

import (
	"context"
	"encoding/binary"
	"github.com/anytty/anytty/access/desktop"
	"io"
	"log/slog"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	pion "github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/tphakala/go-opus/opus"
)

func desktopTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testPCMFrame(frequency float64, phase *float64) []byte {
	frame := make([]byte, desktop.AudioFrameBytes)
	for sample := 0; sample < desktop.AudioFrameSamples; sample++ {
		value := math.Sin(*phase)
		*phase += 2 * math.Pi * frequency / desktop.AudioSampleRate
		for channel := 0; channel < desktop.AudioChannels; channel++ {
			offset := (sample*desktop.AudioChannels + channel) * 2
			binary.LittleEndian.PutUint16(frame[offset:], uint16(int16(value*12000)))
		}
	}
	return frame
}

func TestAudioPipelineEncodes20msStereo(t *testing.T) {
	var mu sync.Mutex
	var samples []media.Sample
	written := make(chan struct{}, 8)
	pipeline, err := newDesktopAudioPipeline(func(sample media.Sample) error {
		mu.Lock()
		samples = append(samples, media.Sample{
			Data:     append([]byte(nil), sample.Data...),
			Duration: sample.Duration,
		})
		mu.Unlock()
		select {
		case written <- struct{}{}:
		default:
		}
		return nil
	}, desktopTestLogger())
	if err != nil {
		t.Fatalf("newAudioPipeline: %v", err)
	}
	defer pipeline.Close()

	phase := 0.0
	for index := 0; index < 4; index++ {
		if err := pipeline.PushPCM(testPCMFrame(440, &phase)); err != nil {
			t.Fatalf("PushPCM: %v", err)
		}
	}
	for index := 0; index < 4; index++ {
		select {
		case <-written:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for encoded audio frame %d", index)
		}
	}

	mu.Lock()
	packets := append([]media.Sample(nil), samples...)
	mu.Unlock()
	if len(packets) < 4 {
		t.Fatalf("encoded frames = %d, want at least 4", len(packets))
	}
	if packets[0].Duration != desktop.AudioFrameDuration {
		t.Fatalf("sample duration = %v, want %v", packets[0].Duration, desktop.AudioFrameDuration)
	}
	if len(packets[0].Data) == 0 || len(packets[0].Data) > audioMaxPacketSize {
		t.Fatalf("encoded packet size = %d", len(packets[0].Data))
	}
	decoder, err := opus.NewDecoder(desktop.AudioSampleRate, desktop.AudioChannels)
	if err != nil {
		t.Fatalf("new decoder: %v", err)
	}
	pcm := make([]int16, desktop.AudioFrameSamples*desktop.AudioChannels)
	decoded, err := decoder.Decode(packets[0].Data, pcm)
	if err != nil {
		t.Fatalf("decode encoded packet: %v", err)
	}
	if decoded != desktop.AudioFrameSamples {
		t.Fatalf("decoded samples = %d, want %d", decoded, desktop.AudioFrameSamples)
	}
	nonZero := false
	for _, value := range pcm {
		if value != 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatal("decoded PCM is silent")
	}
	stats := pipeline.Stats()
	if !stats.Enabled || !stats.Capturing || stats.FramesCaptured != 4 || stats.FramesSent < 4 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if stats.BytesSent == 0 {
		t.Fatal("audio bitrate diagnostics did not count bytes")
	}
}

func TestAudioPipelineRejectsPartialFrame(t *testing.T) {
	pipeline, err := newDesktopAudioPipeline(func(media.Sample) error { return nil }, desktopTestLogger())
	if err != nil {
		t.Fatalf("newAudioPipeline: %v", err)
	}
	defer pipeline.Close()
	if err := pipeline.PushPCM(make([]byte, desktop.AudioFrameBytes-2)); err != desktop.ErrAudioFrameSize {
		t.Fatalf("PushPCM error = %v, want desktop.ErrAudioFrameSize", err)
	}
}

func TestSessionOfferIncludesOpusAudio(t *testing.T) {
	session, err := NewDesktopPeer(DesktopSessionOptions{Logger: desktopTestLogger()})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = session.Close() }()
	if session.AudioTrack() == nil {
		t.Fatal("session has no audio track")
	}
	offer, err := session.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}
	for _, want := range []string{"m=audio", "opus/48000/2"} {
		if !strings.Contains(offer.SDP, want) {
			t.Fatalf("offer SDP does not contain %q:\n%s", want, offer.SDP)
		}
	}
}

func TestSessionDisableAudioOmitsTrack(t *testing.T) {
	session, err := NewDesktopPeer(DesktopSessionOptions{
		Logger:       desktopTestLogger(),
		DisableAudio: true,
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = session.Close() }()
	if session.AudioTrack() != nil {
		t.Fatal("DisableAudio session still has an audio track")
	}
	offer, err := session.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}
	if strings.Contains(offer.SDP, "m=audio") {
		t.Fatalf("video-only offer unexpectedly contains audio:\n%s", offer.SDP)
	}
	if err := session.WriteAudioPCM(make([]byte, desktop.AudioFrameBytes)); err == nil {
		t.Fatal("WriteAudioPCM on a video-only session must fail")
	}
}

func TestSessionSendsNegotiatedOpusAudio(t *testing.T) {
	session, err := NewDesktopPeer(DesktopSessionOptions{Logger: desktopTestLogger()})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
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
	trackReady := make(chan *pion.TrackRemote, 1)
	client.OnTrack(func(track *pion.TrackRemote, _ *pion.RTPReceiver) {
		if track.Kind() == pion.RTPCodecTypeAudio {
			trackReady <- track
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := session.WaitReady(ctx); err != nil {
		t.Fatalf("WaitReady: %v", err)
	}

	// Pion creates the remote track when the first RTP packet arrives, so
	// start sending before waiting for OnTrack. The real mobile client gets
	// the same signal from the first audio packet.
	phase := 0.0
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for index := 0; index < 50; index++ {
			if err := session.WriteAudioPCM(testPCMFrame(660, &phase)); err != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	defer func() {
		select {
		case <-writeDone:
		case <-time.After(2 * time.Second):
		}
	}()

	var track *pion.TrackRemote
	select {
	case track = <-trackReady:
	case <-ctx.Done():
		t.Fatal("timed out waiting for the negotiated audio track")
	}

	// Read until at least one complete Opus packet arrives. A burst of six
	// frames may be trimmed, but the RTP stream must be valid and decodable.
	type received struct {
		payload []byte
	}
	packets := make(chan received, 8)
	go func() {
		for {
			packet, _, readErr := track.ReadRTP()
			if readErr != nil {
				return
			}
			packets <- received{payload: append([]byte(nil), packet.Payload...)}
		}
	}()
	var first []byte
	select {
	case packet := <-packets:
		first = packet.payload
	case <-ctx.Done():
		t.Fatal("timed out waiting for an audio RTP packet")
	}
	decoder, err := opus.NewDecoder(desktop.AudioSampleRate, desktop.AudioChannels)
	if err != nil {
		t.Fatalf("new decoder: %v", err)
	}
	pcm := make([]int16, desktop.AudioFrameSamples*desktop.AudioChannels)
	decoded, err := decoder.Decode(first, pcm)
	if err != nil {
		t.Fatalf("decode received Opus packet: %v", err)
	}
	if decoded != desktop.AudioFrameSamples {
		t.Fatalf("received frame samples = %d, want %d", decoded, desktop.AudioFrameSamples)
	}
	stats := session.AudioStats()
	if stats.FramesSent == 0 {
		t.Fatalf("host audio stats report no sent frames: %+v", stats)
	}
}
