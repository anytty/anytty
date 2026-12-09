package provider

import (
	"testing"
	"time"

	"github.com/anytty/anytty/pool/core"
)

func TestTerminalInfoToProtoMapsResourcesAndCapsHistory(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	history := make([]core.TerminalResourceUsage, 0, maxProviderResourceHistorySamples+15)
	for i := 0; i < maxProviderResourceHistorySamples+15; i++ {
		history = append(history, core.TerminalResourceUsage{
			PID:            4242,
			CPUPercentX100: i * 10,
			MemoryBytes:    uint64(1024 * (i + 1)),
			SampledAt:      base.Add(time.Duration(i) * time.Second),
		})
	}
	latest := history[len(history)-1]
	projected := terminalInfoToProtoWithAttachments(core.TerminalInfo{
		ID:              "term-1",
		State:           core.TerminalStateRunning,
		Resources:       latest,
		ResourceHistory: history,
	}, 2)

	if projected.GetResources() == nil {
		t.Fatalf("expected Resources to be populated")
	}
	if projected.GetResources().GetPid() != 4242 ||
		projected.GetResources().GetCpuPercentX100() != int32(latest.CPUPercentX100) ||
		projected.GetResources().GetMemoryBytes() != latest.MemoryBytes ||
		projected.GetResources().GetSampledAtUnixNano() != latest.SampledAt.UnixNano() {
		t.Fatalf("unexpected resources projection: %+v", projected.GetResources())
	}
	if got := len(projected.GetResourceHistory()); got != maxProviderResourceHistorySamples {
		t.Fatalf("expected history capped at %d, got %d", maxProviderResourceHistorySamples, got)
	}
	if projected.GetResourceHistory()[0].GetCpuPercentX100() != 150 {
		t.Fatalf("expected oldest retained sample cpu=150, got %d", projected.GetResourceHistory()[0].GetCpuPercentX100())
	}
	if projected.GetResourceHistory()[maxProviderResourceHistorySamples-1].GetCpuPercentX100() != int32(latest.CPUPercentX100) {
		t.Fatalf("expected latest retained sample to match latest")
	}
}

func TestTerminalInfoToProtoOmitsZeroResources(t *testing.T) {
	projected := terminalInfoToProtoWithAttachments(core.TerminalInfo{
		ID:    "term-empty",
		State: core.TerminalStateExited,
	}, 0)
	if projected.GetResources() != nil {
		t.Fatalf("expected nil Resources for zero usage, got %+v", projected.GetResources())
	}
	if len(projected.GetResourceHistory()) != 0 {
		t.Fatalf("expected empty ResourceHistory, got %d", len(projected.GetResourceHistory()))
	}
}
