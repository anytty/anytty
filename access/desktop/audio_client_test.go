package desktop

import (
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/tphakala/go-opus/opus"
)

func encodedTestPackets(t *testing.T, count int) [][]byte {
	t.Helper()
	encoder, err := opus.NewEncoder(opus.EncoderConfig{
		SampleRate: AudioSampleRate,
		Channels:   AudioChannels,
		Bitrate:    audioTargetBitrate,
		CBR:        true,
		Complexity: 1,
	})
	if err != nil {
		t.Fatalf("new encoder: %v", err)
	}
	packets := make([][]byte, 0, count)
	for index := 0; index < count; index++ {
		pcm := make([]int16, AudioFrameSamples*AudioChannels)
		for sample := range pcm {
			pcm[sample] = int16(3000 * (sample % 17))
		}
		buffer := make([]byte, 4000)
		encoded, err := encoder.Encode(pcm, buffer)
		if err != nil {
			t.Fatalf("encode frame %d: %v", index, err)
		}
		packets = append(packets, append([]byte(nil), buffer[:encoded]...))
	}
	return packets
}

func TestAudioReceiverDecodesInOrder(t *testing.T) {
	packets := encodedTestPackets(t, 3)
	done := make(chan struct{})
	defer close(done)
	output := make(chan AudioSample, 8)
	receiver, err := newAudioReceiver(func(sample AudioSample) {
		output <- sample
	}, done)
	if err != nil {
		t.Fatalf("newAudioReceiver: %v", err)
	}
	start := time.Unix(1000, 0)
	for index, payload := range packets {
		receiver.push(&rtp.Packet{
			Header:  rtp.Header{Timestamp: uint32(index * AudioFrameSamples)},
			Payload: payload,
		}, start)
	}
	receiver.playDue(start.Add(20 * time.Millisecond))
	select {
	case sample := <-output:
		if len(sample.PCM) != AudioFrameBytes {
			t.Fatalf("PCM bytes = %d, want %d", len(sample.PCM), AudioFrameBytes)
		}
		if sample.SampleRate != AudioSampleRate || sample.Channels != AudioChannels {
			t.Fatalf("unexpected audio format: %+v", sample)
		}
	case <-time.After(time.Second):
		t.Fatal("no decoded audio frame")
	}
	metrics := ClientMetrics{}
	receiver.applyMetrics(&metrics)
	if metrics.AudioPackets != 3 {
		t.Fatalf("packets = %d, want 3", metrics.AudioPackets)
	}
	if metrics.AudioFramesDecoded != 1 {
		t.Fatalf("decoded frames = %d, want 1", metrics.AudioFramesDecoded)
	}
	if metrics.AudioJitterDepth != 2 {
		t.Fatalf("jitter depth = %d, want 2", metrics.AudioJitterDepth)
	}
}

func TestAudioReceiverConcealsGapAndRejectsLatePacket(t *testing.T) {
	packets := encodedTestPackets(t, 3)
	done := make(chan struct{})
	defer close(done)
	output := make(chan AudioSample, 16)
	receiver, err := newAudioReceiver(func(sample AudioSample) {
		output <- sample
	}, done)
	if err != nil {
		t.Fatalf("newAudioReceiver: %v", err)
	}
	start := time.Unix(2000, 0)
	// Timestamps 0, 960, 1920 establish a normal 3-packet cushion.
	for index, payload := range packets {
		receiver.push(&rtp.Packet{
			Header:  rtp.Header{Timestamp: uint32(index * AudioFrameSamples)},
			Payload: payload,
		}, start)
	}
	receiver.playDue(start.Add(20 * time.Millisecond))
	receiver.playDue(start.Add(40 * time.Millisecond))
	// Skip timestamp 2880. The next packet arrives at 3840 while the receiver
	// is still running, so 2880 must be concealed with Opus PLC.
	receiver.push(&rtp.Packet{
		Header:  rtp.Header{Timestamp: 4 * AudioFrameSamples},
		Payload: packets[0],
	}, start.Add(45*time.Millisecond))
	receiver.playDue(start.Add(60 * time.Millisecond)) // timestamp 1920
	receiver.playDue(start.Add(80 * time.Millisecond)) // PLC for 2880
	receiver.playDue(start.Add(100 * time.Millisecond))
	for index := 0; index < 5; index++ {
		select {
		case <-output:
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for playback frame %d", index)
		}
	}
	// A packet older than the playout cursor must be dropped, not replayed.
	receiver.push(&rtp.Packet{
		Header:  rtp.Header{Timestamp: 0},
		Payload: packets[0],
	}, start.Add(110*time.Millisecond))

	metrics := ClientMetrics{}
	receiver.applyMetrics(&metrics)
	if metrics.AudioPLCFrames != 1 {
		t.Fatalf("PLC frames = %d, want 1", metrics.AudioPLCFrames)
	}
	if metrics.AudioPacketsLost != 1 {
		t.Fatalf("lost packets = %d, want 1", metrics.AudioPacketsLost)
	}
	if metrics.AudioPacketsLate != 1 {
		t.Fatalf("late packets = %d, want 1", metrics.AudioPacketsLate)
	}
	if metrics.AudioFramesDecoded != 4 {
		t.Fatalf("decoded frames = %d, want 4", metrics.AudioFramesDecoded)
	}
}

func TestAudioReceiverPlayoutClockDoesNotDrift(t *testing.T) {
	packets := encodedTestPackets(t, 120)
	done := make(chan struct{})
	defer close(done)
	output := make(chan AudioSample, len(packets)+8)
	receiver, err := newAudioReceiver(func(sample AudioSample) {
		output <- sample
	}, done)
	if err != nil {
		t.Fatalf("newAudioReceiver: %v", err)
	}
	start := time.Unix(4000, 0)
	for index := 0; index < audioJitterTargetPackets; index++ {
		receiver.push(&rtp.Packet{
			Header:  rtp.Header{Timestamp: uint32(index * AudioFrameSamples)},
			Payload: packets[index],
		}, start)
	}

	// Model a 5 ms playout ticker whose wake-up is cumulatively late (5.2 ms
	// per wake-up). Resetting the clock to `now` on every play made playout
	// consume ~48 packets/s against a 50 packets/s sender, so the cushion grew
	// until a burst of packets was trimmed every second. The RTP-clocked
	// deadline must catch up instead.
	next := audioJitterTargetPackets
	for tick := 1; tick <= 400; tick++ {
		now := start.Add(time.Duration(float64(tick) * 5.2 * float64(time.Millisecond)))
		for next < len(packets) &&
			!start.Add(time.Duration(next*20)*time.Millisecond).After(now) {
			receiver.push(&rtp.Packet{
				Header:  rtp.Header{Timestamp: uint32(next * AudioFrameSamples)},
				Payload: packets[next],
			}, now)
			next++
		}
		receiver.playDue(now)
	}

	metrics := ClientMetrics{}
	receiver.applyMetrics(&metrics)
	if metrics.AudioPacketsDropped != 0 {
		t.Fatalf("jitter trims = %d, want 0", metrics.AudioPacketsDropped)
	}
	if metrics.AudioPacketsLost != 0 {
		t.Fatalf("lost packets = %d, want 0", metrics.AudioPacketsLost)
	}
	if metrics.AudioJitterDepth > audioJitterTargetPackets {
		t.Fatalf(
			"jitter depth = %d, want <= %d",
			metrics.AudioJitterDepth,
			audioJitterTargetPackets,
		)
	}
	if metrics.AudioFramesDecoded < 95 {
		t.Fatalf("decoded frames = %d, want at least 95", metrics.AudioFramesDecoded)
	}
}

func TestAudioReceiverUnderrunWaitsForFreshPackets(t *testing.T) {
	packets := encodedTestPackets(t, 3)
	done := make(chan struct{})
	defer close(done)
	output := make(chan AudioSample, 8)
	receiver, err := newAudioReceiver(func(sample AudioSample) {
		output <- sample
	}, done)
	if err != nil {
		t.Fatalf("newAudioReceiver: %v", err)
	}
	start := time.Unix(3000, 0)
	for index, payload := range packets {
		receiver.push(&rtp.Packet{
			Header:  rtp.Header{Timestamp: uint32(index * AudioFrameSamples)},
			Payload: payload,
		}, start)
	}
	// Drain the cushion and one more tick; the third tick has nothing to play
	// and must stop the clock instead of generating endless PLC noise.
	for index := 0; index < 4; index++ {
		receiver.playDue(start.Add(time.Duration(20*(index+1)) * time.Millisecond))
	}
	metrics := ClientMetrics{}
	receiver.applyMetrics(&metrics)
	if metrics.AudioPLCFrames != 0 {
		t.Fatalf("PLC frames after underrun = %d, want 0", metrics.AudioPLCFrames)
	}
	receiver.mu.Lock()
	started := receiver.started
	receiver.mu.Unlock()
	if started {
		t.Fatal("receiver stayed started after an empty buffer")
	}
}
