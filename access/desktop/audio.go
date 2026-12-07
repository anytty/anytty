package desktop

import (
	"fmt"
	"time"
)

// Desktop system audio is transported as one Opus packet per 20 ms RTP
// timestamp. 48 kHz stereo signed 16-bit PCM is the only rate the capture
// helper emits, so the host encoder and the mobile decoder can use fixed-size
// buffers and fixed 20 ms playout ticks. The Opus codec itself lives in the
// transport adapter; this package only owns the neutral PCM contract and
// diagnostics.
const (
	// AudioSampleRate is the capture/encode rate required by the helper.
	AudioSampleRate = 48000
	// AudioChannels is the interleaved stereo channel count.
	AudioChannels = 2
	// AudioFrameDuration is the Opus frame duration used for the track.
	AudioFrameDuration = 20 * time.Millisecond
	// AudioFrameSamples is the number of samples per channel in one frame.
	AudioFrameSamples = AudioSampleRate * 20 / 1000
	// AudioFrameBytes is the interleaved signed-16-bit PCM size of one frame.
	AudioFrameBytes = AudioFrameSamples * AudioChannels * 2
)

// ErrAudioFrameSize reports a PCM buffer that is not exactly one 20 ms
// 48 kHz stereo signed-16 frame. The capture helper and host reader must both
// reject partial frames instead of drifting the RTP clock.
var ErrAudioFrameSize = fmt.Errorf(
	"desktop: audio frame must be %d bytes (20 ms, 48 kHz, stereo s16)",
	AudioFrameBytes,
)

// AudioSample is one decoded Opus frame. PCM is interleaved little-endian
// signed 16-bit at SampleRate/Channels. It is only valid during OnAudio.
type AudioSample struct {
	PCM        []byte
	SampleRate int
	Channels   int
}

// HostAudioStats is the sender-side audio diagnostic snapshot. It never blocks
// the media path and is safe to log while a session is active.
type HostAudioStats struct {
	Enabled        bool   `json:"enabled"`
	Capturing      bool   `json:"capturing"`
	FramesCaptured uint64 `json:"framesCaptured"`
	FramesSent     uint64 `json:"framesSent"`
	FramesDropped  uint64 `json:"framesDropped"`
	EncodeErrors   uint64 `json:"encodeErrors"`
	WriteErrors    uint64 `json:"writeErrors"`
	BytesSent      uint64 `json:"bytesSent"`
	BitrateKbps    int    `json:"bitrateKbps"`
	LastError      string `json:"lastError,omitempty"`
}
