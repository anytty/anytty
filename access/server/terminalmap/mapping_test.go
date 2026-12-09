package terminalmap

import (
	"testing"

	providerv1 "github.com/anytty/anytty/proto/provider/v1"
)

func TestTerminalInfoToAPIPreservesResourcesAndHistory(t *testing.T) {
	info := &providerv1.TerminalInfo{
		TerminalId: "build",
		State:      "running",
		Resources: &providerv1.TerminalResourceUsage{
			Pid:               1234,
			CpuPercentX100:    425,
			MemoryBytes:       256 * 1024 * 1024,
			SampledAtUnixNano: 2000,
		},
		ResourceHistory: []*providerv1.TerminalResourceUsage{
			{Pid: 1234, CpuPercentX100: 150, MemoryBytes: 200 * 1024 * 1024, SampledAtUnixNano: 1000},
			{Pid: 1234, CpuPercentX100: 425, MemoryBytes: 256 * 1024 * 1024, SampledAtUnixNano: 2000},
		},
	}

	got := TerminalInfoToAPI("ep-1", info)
	if got.GetResources() == nil {
		t.Fatalf("expected apipb Resources to be populated")
	}
	if got.GetResources().GetPid() != 1234 ||
		got.GetResources().GetCpuPercentX100() != 425 ||
		got.GetResources().GetMemoryBytes() != 256*1024*1024 ||
		got.GetResources().GetSampledAtUnixNano() != 2000 {
		t.Fatalf("unexpected apipb Resources: %+v", got.GetResources())
	}
	if len(got.GetResourceHistory()) != 2 {
		t.Fatalf("expected 2 history samples, got %d", len(got.GetResourceHistory()))
	}
	if got.GetResourceHistory()[0].GetCpuPercentX100() != 150 ||
		got.GetResourceHistory()[1].GetMemoryBytes() != 256*1024*1024 {
		t.Fatalf("unexpected apipb ResourceHistory: %+v", got.GetResourceHistory())
	}
}
