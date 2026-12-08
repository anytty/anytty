package apimapping

import (
	"testing"

	"github.com/anytty/anytty/proto/access/apipb"
)

func testDesktopCommandContext() *apipb.RequestContext {
	return &apipb.RequestContext{
		ApiVersion: &apipb.ApiVersion{Major: 1},
		RequestId:  "req-desktop-1",
		Session: &apipb.EndpointSessionStamp{
			EndpointId: "ep-1",
			RouteId:    "route-1",
			Generation: 1,
		},
	}
}

func TestValidateDesktopSessionOpenBitrateAndResolution(t *testing.T) {
	valid := &apipb.CommandEnvelope{
		Context: testDesktopCommandContext(),
		Command: &apipb.CommandEnvelope_DesktopSessionOpen{
			DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{
				Width:       3840,
				Height:      2160,
				Fps:         120,
				BitrateKbps: 100000,
				Codecs:      []string{"h265", "h264"},
			},
		},
	}
	if err := ValidateDesktopCommand(valid); err != nil {
		t.Fatalf("expected 100 Mbps / 4K / 120 fps request to be valid, got: %v", err)
	}

	tooHighBitrate := &apipb.CommandEnvelope{
		Context: testDesktopCommandContext(),
		Command: &apipb.CommandEnvelope_DesktopSessionOpen{
			DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{
				BitrateKbps: 100001,
			},
		},
	}
	if err := ValidateDesktopCommand(tooHighBitrate); err == nil {
		t.Fatal("expected bitrate > 100000 kbps to be rejected")
	}
}
