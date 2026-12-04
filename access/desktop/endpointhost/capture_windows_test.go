package endpointhost

import (
	"slices"
	"strings"
	"testing"
)

func TestFFmpegWindowsScreenCaptureCommand(t *testing.T) {
	cmd := ffmpegWindowsScreenCaptureCommand(1280, 720, 30, 8000, "h264")
	args := cmd.Args
	for _, want := range []string{
		"ddagrab=0:framerate=30:draw_mouse=1",
		"hwmap=derive_device=qsv,format=qsv,vpp_qsv=w=1280:h=720",
		"h264_qsv",
		"h264",
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("args missing %q: %v", want, args)
		}
	}
	if got := args[len(args)-1]; got != "-" {
		t.Fatalf("last argument = %q, want stdout marker", got)
	}
	if strings.Contains(strings.Join(args, " "), "gdigrab") {
		t.Fatal("Windows command must use DXGI ddagrab, not gdigrab")
	}
}
