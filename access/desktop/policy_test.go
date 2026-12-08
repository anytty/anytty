package desktop

import (
	"encoding/json"
	"testing"
	"time"
)

func TestOrderClientCodecsPrefersHardwareH265(t *testing.T) {
	got := OrderClientCodecs([]DecoderCapability{
		{Codec: "h264", Hardware: true},
		{Codec: "h265", Hardware: true, LowLatency: true},
	})
	if len(got) != 2 || got[0] != VideoCodecH265 || got[1] != VideoCodecH264 {
		t.Fatalf("codec order = %v", got)
	}
}

func TestOrderClientCodecsRejectsSoftwareOrBlacklistedH265(t *testing.T) {
	for _, capability := range []DecoderCapability{
		{Codec: "h265", Hardware: false},
		{Codec: "h265", Hardware: true, Blacklisted: true},
	} {
		got := OrderClientCodecs([]DecoderCapability{
			capability,
			{Codec: "h264", Hardware: true},
		})
		if len(got) != 1 || got[0] != VideoCodecH264 {
			t.Fatalf("capability %+v -> %v, want h264 only", capability, got)
		}
	}
}

func TestOrderClientCodecsKeepsPyroWaveManualOptInBehindH26x(t *testing.T) {
	got := OrderClientCodecs([]DecoderCapability{
		{Codec: "pyrowave", Hardware: true},
		{Codec: "h264", Hardware: true},
		{Codec: "h265", Hardware: true},
	})
	if len(got) != 3 || got[0] != VideoCodecH265 || got[1] != VideoCodecH264 || got[2] != VideoCodecPyroWave {
		t.Fatalf("codec order = %v, want [h265 h264 pyrowave]", got)
	}

	for _, capability := range []DecoderCapability{
		{Codec: "pyrowave", Hardware: false},
		{Codec: "pyrowave", Hardware: true, Blacklisted: true},
	} {
		filtered := OrderClientCodecs([]DecoderCapability{
			capability,
			{Codec: "h265", Hardware: true},
			{Codec: "h264", Hardware: true},
		})
		if len(filtered) != 2 || filtered[0] != VideoCodecH265 || filtered[1] != VideoCodecH264 {
			t.Fatalf("capability %+v -> %v, want [h265 h264]", capability, filtered)
		}
	}
}

func TestParseDecoderCapabilities(t *testing.T) {
	caps := ParseDecoderCapabilities("h265:1:1:0,h264:1:0:1,bogus:1:0:0")
	if len(caps) != 2 {
		t.Fatalf("capabilities = %+v", caps)
	}
	if !caps[0].Hardware || !caps[0].LowLatency || caps[0].Blacklisted {
		t.Fatalf("h265 flags = %+v", caps[0])
	}
	if !caps[1].Hardware || caps[1].LowLatency || !caps[1].Blacklisted {
		t.Fatalf("h264 flags = %+v", caps[1])
	}
}

func TestPlayoutPolicyIsBounded(t *testing.T) {
	policy := NewPlayoutPolicy(60)
	if policy.TargetFrames != 2 || policy.MaxFrames != 6 {
		t.Fatalf("policy = %+v", policy)
	}
	if got := policy.Rebalance(250, 20); got != 3 {
		t.Fatalf("rebounded target = %d", got)
	}
	if got := NewPlayoutPolicy(30).TargetFrames; got != 1 {
		t.Fatalf("30 fps target = %d", got)
	}
}

func TestRecoveryFallbackThresholds(t *testing.T) {
	policy := DefaultRecoveryPolicy()
	if policy.KeyframeMinInterval != 1500*time.Millisecond ||
		policy.SamplebuilderStall != 200*time.Millisecond ||
		policy.KeyframeStall != 600*time.Millisecond ||
		policy.NACKRetry != 30*time.Millisecond ||
		policy.SourceGap != 500*time.Millisecond ||
		policy.DecoderStall != 2*time.Second {
		t.Fatalf("policy = %+v", policy)
	}
	if policy.ShouldFallback(120, 100, 40, 120) {
		t.Fatal("healthy pacing should not fall back")
	}
	if !policy.ShouldFallback(120, 100, 60, 120) {
		t.Fatal("drop + p95 threshold should fall back")
	}
	if policy.ShouldFallback(120, 120, 60, 220) {
		t.Fatal("flat drops should not fall back")
	}
}

func TestInputPolicyRelativeAccumulation(t *testing.T) {
	policy := NewInputPolicy(InputRelative, 0.5, 0.5)
	data, send := policy.Apply(InputEvent{
		Mode:      InputRelative,
		DX:        128,
		DY:        -72,
		ViewportW: 1280,
		ViewportH: 720,
		Move:      true,
		SentAt:    1_700_000_000_000,
	})
	if !send {
		t.Fatal("relative move was not sent")
	}
	var wire inputWireEvent
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if wire.Type != "pointer" || !wire.Move || wire.Down {
		t.Fatalf("wire = %+v", wire)
	}
	if wire.SentAt != 1_700_000_000_000 {
		t.Fatalf("sentAt = %d", wire.SentAt)
	}
	if wire.X <= 0.5 || wire.Y >= 0.5 {
		t.Fatalf("cursor = %f,%f", wire.X, wire.Y)
	}
}

func TestInputPolicyClampsAndReleases(t *testing.T) {
	policy := NewInputPolicy(InputRelative, 0.9, 0.9)
	data, _ := policy.Apply(InputEvent{
		Mode:      InputRelative,
		DX:        10000,
		DY:        10000,
		ViewportW: 100,
		ViewportH: 100,
		Move:      true,
	})
	var wire inputWireEvent
	_ = json.Unmarshal(data, &wire)
	if wire.X != 1 || wire.Y != 1 {
		t.Fatalf("clamped cursor = %f,%f", wire.X, wire.Y)
	}
	if policy.Down {
		t.Fatal("move should not set down")
	}
	_, _ = policy.Apply(InputEvent{
		Mode: InputRelative, Down: true, Button: "right", Move: false,
	})
	if !policy.Down || policy.Button != "right" {
		t.Fatalf("button state = %+v", policy)
	}
	_, _ = policy.Apply(InputEvent{
		Mode: InputRelative, Down: false, Button: "right", Move: false,
	})
	if policy.Down {
		t.Fatal("release left button held")
	}
}

func TestInputPolicyWheelUsesCursor(t *testing.T) {
	policy := NewInputPolicy(InputAbsolute, 0.25, 0.75)
	data, send := policy.Apply(InputEvent{Mode: InputAbsolute, Wheel: 120})
	if !send {
		t.Fatal("wheel not sent")
	}
	var wire inputWireEvent
	_ = json.Unmarshal(data, &wire)
	if wire.Type != "wheel" || wire.X != 0.25 || wire.Y != 0.75 || wire.Delta != 120 {
		t.Fatalf("wheel = %+v", wire)
	}
}
