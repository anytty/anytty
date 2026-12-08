package endpointhost

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/access/desktop"
)

func TestLinuxX11CaptureCommandArguments(t *testing.T) {
	t.Setenv("DISPLAY", ":7")
	t.Setenv("ANYTTY_DESKTOP_LINUX_ENCODER", "software")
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
	t.Setenv("ANYTTY_DESKTOP_LINUX_ENCODER", "software")
	cmd := ffmpegLinuxScreenCaptureCommand(1920, 1080, 30, 4000, "h265")
	args := strings.Join(cmd.Args, " ")
	if !strings.Contains(args, "libx265") || !strings.Contains(args, "-f hevc") {
		t.Fatalf("H.265 command did not select libx265/hevc: %s", args)
	}
}

func TestLinuxHardwareEncoderAutoProbing(t *testing.T) {
	t.Setenv("ANYTTY_DESKTOP_LINUX_ENCODER", "")
	// Prefers NVENC when NVIDIA device + nvenc encoder exist
	got := probeLinuxEncoderBackend(
		"ffmpeg",
		"h265",
		func(_, enc string) bool { return enc == "hevc_nvenc" || enc == "hevc_vaapi" },
		func(p string) bool { return p == "/dev/nvidia0" || p == "/dev/dri/renderD128" },
	)
	if got != linuxEncoderNVENC {
		t.Fatalf("probe with nvidia = %q, want %q", got, linuxEncoderNVENC)
	}

	// Falls back to VA-API on Intel/AMD DRI device
	got = probeLinuxEncoderBackend(
		"ffmpeg",
		"h264",
		func(_, enc string) bool { return enc == "h264_vaapi" },
		func(p string) bool { return p == "/dev/dri/renderD128" },
	)
	if got != linuxEncoderVAAPI {
		t.Fatalf("probe with dri vaapi = %q, want %q", got, linuxEncoderVAAPI)
	}

	// Falls back to QSV when VA-API absent
	got = probeLinuxEncoderBackend(
		"ffmpeg",
		"h264",
		func(_, enc string) bool { return enc == "h264_qsv" },
		func(p string) bool { return p == "/dev/dri/renderD128" },
	)
	if got != linuxEncoderQSV {
		t.Fatalf("probe with dri qsv = %q, want %q", got, linuxEncoderQSV)
	}
}

func TestLinuxHardwareCaptureCommands(t *testing.T) {
	t.Setenv("DISPLAY", ":0.0")
	disp := &desktop.DisplayInfo{ID: 2, Name: "DP-1", X: 1920, Y: 0, Width: 2560, Height: 1440}

	nvCmd := buildLinuxScreenCaptureCommand("ffmpeg", linuxEncoderNVENC, 1920, 1080, 60, 50000, "h265", disp)
	nvArgs := strings.Join(nvCmd.Args, " ")
	for _, want := range []string{"-video_size 2560x1440", "-i :0.0+1920,0", "hevc_nvenc", "-tune ull", "-b:v 50000k", "-f hevc"} {
		if !strings.Contains(nvArgs, want) {
			t.Fatalf("nvenc command missing %q: %s", want, nvArgs)
		}
	}

	vaCmd := buildLinuxScreenCaptureCommand("ffmpeg", linuxEncoderVAAPI, 1920, 1080, 60, 20000, "h264", nil)
	vaArgs := strings.Join(vaCmd.Args, " ")
	for _, want := range []string{"-vaapi_device", "scale_vaapi=w=1920:h=1080", "h264_vaapi", "-rc_mode CBR"} {
		if !strings.Contains(vaArgs, want) {
			t.Fatalf("vaapi command missing %q: %s", want, vaArgs)
		}
	}
}

func TestParseXrandrDisplays(t *testing.T) {
	sample := `Screen 0: minimum 8 x 8, current 4480 x 1440, maximum 32767 x 32767
DP-0 connected primary 2560x1440+0+0 (normal left inverted right x axis y axis) 597mm x 336mm
   2560x1440     59.95*+
HDMI-0 connected 1920x1080+2560+0 (normal left inverted right x axis y axis) 527mm x 296mm
DP-1 disconnected (normal left inverted right x axis y axis)
`
	displays := parseXrandrDisplays(sample)
	if len(displays) != 2 {
		t.Fatalf("parsed %d displays, want 2: %+v", len(displays), displays)
	}
	if displays[0].Name != "DP-0" || !displays[0].Primary || displays[0].Width != 2560 || displays[0].Height != 1440 {
		t.Fatalf("unexpected primary display: %+v", displays[0])
	}
	if displays[1].Name != "HDMI-0" || displays[1].Primary || displays[1].X != 2560 {
		t.Fatalf("unexpected secondary display: %+v", displays[1])
	}
}
