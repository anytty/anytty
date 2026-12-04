package endpointhost

import (
	"strings"
	"testing"
)

func TestLinuxX11CaptureCommandArguments(t *testing.T) {
	t.Setenv("DISPLAY", ":7")
	cmd := ffmpegLinuxScreenCaptureCommand(1280, 832, 60, 8000, "h264")
	args := strings.Join(cmd.Args, " ")
	for _, want := range []string{
		"-f x11grab",
		"-framerate 60",
		"-draw_mouse 1",
		"-i :7",
		"libx264",
		"-tune zerolatency",
		"-b:v 8000k",
		"-f h264",
	} {
		if !strings.Contains(args, want) {
			t.Fatalf("x11 command missing %q: %s", want, args)
		}
	}
}

func TestLinuxX11CaptureCommandHEVC(t *testing.T) {
	cmd := ffmpegLinuxScreenCaptureCommand(1920, 1080, 30, 4000, "h265")
	args := strings.Join(cmd.Args, " ")
	if !strings.Contains(args, "libx265") || !strings.Contains(args, "-f hevc") {
		t.Fatalf("H.265 command did not select libx265/hevc: %s", args)
	}
}
