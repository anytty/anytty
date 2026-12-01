package endpointhost

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/anytty/anytty/access/desktop"
)

// NativeScreenCaptureCommand builds the ScreenCaptureKit helper command used by
// the macOS endpoint. The helper emits Annex-B H.264 on stdout.
func NativeScreenCaptureCommand(helper string, width, height, fps, bitrateKbps int) *exec.Cmd {
	return exec.Command(
		helper,
		"-width", strconv.Itoa(width),
		"-height", strconv.Itoa(height),
		"-fps", strconv.Itoa(fps),
		"-bitrate", strconv.Itoa(bitrateKbps),
	)
}

// FFmpegScreenCaptureCommand is the avfoundation fallback for bring-up.
func FFmpegScreenCaptureCommand(width, height, fps, bitrateKbps int) *exec.Cmd {
	scale := fmt.Sprintf(
		"scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
		width, height, width, height,
	)
	return exec.Command(
		"ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-f", "avfoundation",
		"-framerate", strconv.Itoa(fps),
		"-pixel_format", "nv12",
		"-capture_cursor", "1",
		"-i", "1",
		"-an",
		"-vf", scale,
		"-c:v", "h264_videotoolbox",
		"-realtime", "1",
		"-allow_sw", "1",
		"-g", strconv.Itoa(fps),
		"-b:v", fmt.Sprintf("%dk", bitrateKbps),
		"-f", "h264",
		"-",
	)
}

// ScreenVideoSize preserves the main display aspect for the requested width,
// matching the dev host's fitted-video input mapping.
func ScreenVideoSize(requestedWidth int) (int, int) {
	displayWidth, displayHeight := ScreenDisplaySize()
	if requestedWidth <= 0 || displayWidth <= 0 || displayHeight <= 0 {
		return requestedWidth, 0
	}
	height := int(math.Round(float64(requestedWidth) * float64(displayHeight) / float64(displayWidth)))
	if height < 2 {
		height = 2
	}
	if height%2 != 0 {
		height++
	}
	return requestedWidth, height
}

func defaultCaptureCommand(source, helper string) func(width, height, fps, bitrateKbps int) *exec.Cmd {
	switch source {
	case "test":
		return func(width, height, fps, _ int) *exec.Cmd {
			return desktop.TestPatternCommand(width, height, fps)
		}
	case "screen":
		return func(width, height, fps, bitrateKbps int) *exec.Cmd {
			return NativeScreenCaptureCommand(helper, width, height, fps, bitrateKbps)
		}
	case "ffmpeg-screen":
		return FFmpegScreenCaptureCommand
	default:
		return nil
	}
}

func validateSource(source, helper string) error {
	switch source {
	case "", "test", "ffmpeg-screen":
		return nil
	case "screen":
		if runtime.GOOS != "darwin" {
			return fmt.Errorf("ScreenCaptureKit source requires macOS")
		}
		if info, err := os.Stat(helper); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			return fmt.Errorf("ScreenCaptureKit helper is missing or not executable: %s", helper)
		}
		return nil
	default:
		return fmt.Errorf("unknown desktop source %q (want test, screen, or ffmpeg-screen)", source)
	}
}
