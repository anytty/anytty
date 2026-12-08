package desktop

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

// DecoderCapability is the platform decoder fact set reported by a native
// adapter. Codec policy stays in Go so Android, iOS and future desktop clients
// can share the same ordering/fallback rules.
type DecoderCapability struct {
	Codec       string
	Hardware    bool
	LowLatency  bool
	Blacklisted bool
}

// OrderClientCodecs returns the ordered codec capability list advertised to an
// endpoint. Auto prefers hardware H.265, then H.264. PyroWave requires hardware
// GPU acceleration (Metal/Vulkan) and is placed at the end as a manual opt-in
// capability so Auto never selects it by default.
func OrderClientCodecs(capabilities []DecoderCapability) []string {
	hasH264 := false
	hasH265 := false
	hasPyroWave := false
	for _, capability := range capabilities {
		codec := NormalizeVideoCodec(capability.Codec)
		switch codec {
		case VideoCodecH264:
			hasH264 = true
		case VideoCodecH265:
			if capability.Hardware && !capability.Blacklisted {
				hasH265 = true
			}
		case VideoCodecPyroWave:
			if capability.Hardware && !capability.Blacklisted {
				hasPyroWave = true
			}
		}
	}
	ordered := make([]string, 0, 3)
	if hasH265 {
		ordered = append(ordered, VideoCodecH265)
	}
	if hasH264 {
		ordered = append(ordered, VideoCodecH264)
	}
	if hasPyroWave {
		ordered = append(ordered, VideoCodecPyroWave)
	}
	// A machine may expose H.265 only (rare); H.264 is still the baseline
	// fallback every shipped decoder is expected to have.
	if len(ordered) == 0 {
		ordered = append(ordered, VideoCodecH264)
	}
	return ordered
}

// ParseDecoderCapabilities parses the compact capability string passed over the
// Android JNI boundary: "h265:1:1:0,h264:1:0:0" where fields are
// hardware:low-latency:blacklisted. Invalid entries are ignored.
func ParseDecoderCapabilities(value string) []DecoderCapability {
	var result []DecoderCapability
	for _, entry := range strings.Split(value, ",") {
		fields := strings.Split(strings.TrimSpace(entry), ":")
		if len(fields) == 0 {
			continue
		}
		codec := NormalizeVideoCodec(fields[0])
		if codec == "" {
			continue
		}
		flag := func(index int) bool {
			if index >= len(fields) {
				return false
			}
			return strings.TrimSpace(fields[index]) == "1"
		}
		result = append(result, DecoderCapability{
			Codec:       codec,
			Hardware:    flag(1),
			LowLatency:  flag(2),
			Blacklisted: flag(3),
		})
	}
	return result
}

// PlayoutPolicy is the reusable jitter/playout decision shared by native video
// adapters. The adapter owns the queue; Go owns the target and bounds.
type PlayoutPolicy struct {
	TargetFrames    int
	MaxFrames       int
	LateFrameMillis int
}

// NewPlayoutPolicy returns the low-latency cushion. The user-visible target
// is 1-2 frames (~16-33 ms at 60 fps), not a multi-hundred-ms stability
// buffer. The native adapter may grow the live queue only as a last resort;
// drops/freezes are preferable to adding hundreds of ms of playout delay.
//
// INVARIANT: keep TargetFrames at 1-2 and keep Rebalance bounded by MaxFrames.
// The HUD's buf line and the Android presentation queue are tuned against this
// policy; restoring the old 20-frame buffer adds hundreds of ms and is not an
// acceptable stability fallback. Guarded by TestPlayoutPolicyIsBounded.
func NewPlayoutPolicy(fps int) PlayoutPolicy {
	if fps <= 0 {
		fps = 60
	}
	target := 2
	if fps < 50 {
		target = 1
	}
	return PlayoutPolicy{
		TargetFrames:    target,
		MaxFrames:       6,
		LateFrameMillis: 50,
	}
}

// Rebalance adapts the target within a bounded range when the native adapter
// observes a persistent source gap. It never exceeds MaxFrames and never drops
// below half the baseline target, preventing the old unbounded-backlog latency.
func (p PlayoutPolicy) Rebalance(sourceGapMillis, currentDepth int) int {
	target := p.TargetFrames
	if sourceGapMillis > 180 && currentDepth > target {
		target += 1
	}
	if target < 1 {
		target = 1
	}
	if target > p.MaxFrames {
		target = p.MaxFrames
	}
	return target
}

// RecoveryPolicy owns thresholds currently duplicated by client UIs/decoders.
type RecoveryPolicy struct {
	KeyframeMinInterval time.Duration
	SamplebuilderStall  time.Duration
	KeyframeStall       time.Duration
	NACKRetry           time.Duration
	MaxNACKRetries      int
	SourceGap           time.Duration
	DecoderStall        time.Duration
	FrameStall          time.Duration
	FallbackDropFrames  int64
	FallbackP95Millis   int
	FallbackMaxMillis   int
}

func DefaultRecoveryPolicy() RecoveryPolicy {
	return RecoveryPolicy{
		KeyframeMinInterval: 1500 * time.Millisecond,
		SamplebuilderStall:  200 * time.Millisecond,
		KeyframeStall:       600 * time.Millisecond,
		NACKRetry:           30 * time.Millisecond,
		MaxNACKRetries:      2,
		SourceGap:           500 * time.Millisecond,
		DecoderStall:        2 * time.Second,
		FrameStall:          8 * time.Second,
		FallbackDropFrames:  120,
		FallbackP95Millis:   50,
		FallbackMaxMillis:   200,
	}
}

// ShouldFallback reports whether a decoder's observed pacing justifies a
// codec fallback. The native adapter supplies already-measured counters.
func (p RecoveryPolicy) ShouldFallback(dropped, previousDropped int64, p95, max int) bool {
	return dropped >= p.FallbackDropFrames &&
		dropped > previousDropped &&
		(p95 >= p.FallbackP95Millis || max >= p.FallbackMaxMillis)
}

// InputMode selects absolute pointer mapping or captured relative movement.
type InputMode string

const (
	InputAbsolute InputMode = "absolute"
	InputRelative InputMode = "relative"
)

// InputEvent is the native pointer event shape. Relative deltas are physical
// view pixels; absolute X/Y are normalized 0..1. The policy owns cursor
// accumulation so Android/iOS pointer capture adapters stay thin.
type InputEvent struct {
	Mode        InputMode `json:"mode"`
	X           float64   `json:"x"`
	Y           float64   `json:"y"`
	DX          float64   `json:"dx"`
	DY          float64   `json:"dy"`
	ViewportW   float64   `json:"viewportW"`
	ViewportH   float64   `json:"viewportH"`
	Button      string    `json:"button"`
	Down        bool      `json:"down"`
	Move        bool      `json:"move"`
	Wheel       float64   `json:"wheel"`
	Sensitivity float64   `json:"sensitivity"`
	// SentAt is the client wall-clock time in Unix milliseconds. The endpoint
	// uses it to discard input that was queued through a network stall; stale
	// events must not move the cursor or leave a button latched.
	SentAt int64 `json:"sentAt,omitempty"`
}

type inputWireEvent struct {
	Type   string  `json:"type"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Delta  float64 `json:"delta"`
	Button string  `json:"button"`
	Down   bool    `json:"down"`
	Move   bool    `json:"move"`
	SentAt int64   `json:"sentAt,omitempty"`
}

// InputPolicy is the shared cursor/relative-mouse model. A native capture
// adapter forwards raw MotionEvent deltas and Go emits the existing endpoint
// pointer JSON over the data channel.
type InputPolicy struct {
	Mode    InputMode
	CursorX float64
	CursorY float64
	Button  string
	Down    bool
}

func NewInputPolicy(mode InputMode, cursorX, cursorY float64) *InputPolicy {
	if mode != InputRelative {
		mode = InputAbsolute
	}
	return &InputPolicy{
		Mode:    mode,
		CursorX: clampUnit(cursorX),
		CursorY: clampUnit(cursorY),
		Button:  "left",
	}
}

func clampUnit(value float64) float64 {
	if math.IsNaN(value) || value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

// Apply updates cursor/button state and returns the wire JSON when an event
// should be sent. Relative movement is accumulated in normalized coordinates.
func (p *InputPolicy) Apply(event InputEvent) ([]byte, bool) {
	if event.Mode != "" && event.Mode != p.Mode {
		p.Mode = event.Mode
	}
	if event.Wheel != 0 {
		wire := inputWireEvent{
			Type:   "wheel",
			X:      p.CursorX,
			Y:      p.CursorY,
			Delta:  event.Wheel,
			SentAt: event.SentAt,
		}
		data, _ := json.Marshal(wire)
		return data, true
	}
	relative := event.Mode == InputRelative ||
		(event.Mode == "" && p.Mode == InputRelative) ||
		event.DX != 0 || event.DY != 0
	if relative {
		width := event.ViewportW
		height := event.ViewportH
		if width <= 0 {
			width = 1280
		}
		if height <= 0 {
			height = 720
		}
		sensitivity := event.Sensitivity
		if sensitivity <= 0 {
			sensitivity = 1
		}
		p.CursorX = clampUnit(p.CursorX + event.DX*sensitivity/width)
		p.CursorY = clampUnit(p.CursorY + event.DY*sensitivity/height)
	} else {
		p.CursorX = clampUnit(event.X)
		p.CursorY = clampUnit(event.Y)
	}
	if event.Button != "" {
		p.Button = event.Button
	}
	if event.Down {
		p.Down = true
	}
	if !event.Down && !event.Move && event.Button != "" {
		// An explicit button message with neither down nor move is a release.
		p.Down = false
	}
	wire := inputWireEvent{
		Type:   "pointer",
		X:      p.CursorX,
		Y:      p.CursorY,
		Button: p.Button,
		Down:   p.Down,
		Move:   event.Move || (!event.Down && p.Down),
		SentAt: event.SentAt,
	}
	data, _ := json.Marshal(wire)
	return data, true
}

// MetricSummary is the reusable metrics projection for HUD/reporting.
type MetricSummary struct {
	DecoderFPS  float64
	RenderedFPS float64
	JitterDepth int
	MaxMillis   int
	JankFrames  int
	Dropped     int64
	Codec       string
}
