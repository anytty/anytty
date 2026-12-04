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

func TestFFmpegWindowsH265ScreenCaptureCommand(t *testing.T) {
	t.Setenv("ANYTTY_DESKTOP_FFMPEG_H265", `C:\ffmpeg-h265.exe`)
	cmd := ffmpegWindowsScreenCaptureCommand(1280, 720, 30, 2000, "h265")
	if cmd.Path != `C:\ffmpeg-h265.exe` {
		t.Fatalf("command path = %q, want H.265 ffmpeg override", cmd.Path)
	}
	args := cmd.Args
	for _, want := range []string{
		"ddagrab=0:framerate=30:draw_mouse=1",
		"hwdownload,format=bgra,scale=1280:720:flags=fast_bilinear,format=nv12",
		"hevc_qsv",
		"hevc",
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("args missing %q: %v", want, args)
		}
	}
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "vpp_qsv") || strings.Contains(joined, "hwmap=derive_device=qsv") {
		t.Fatalf("H.265 command must not use unsupported D3D11-to-QSV frame mapping: %v", args)
	}
	if strings.Contains(joined, "gdigrab") {
		t.Fatal("Windows command must use DXGI ddagrab, not gdigrab")
	}
}
