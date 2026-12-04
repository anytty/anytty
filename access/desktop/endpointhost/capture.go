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

// NativeScreenCaptureCommand builds the legacy video-only ScreenCaptureKit
// helper command for the primary display. The helper emits Annex-B H.264 or
// H.265 on stdout.
func NativeScreenCaptureCommand(helper string, width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	return NativeScreenCaptureCommandForDisplayWithAudio(
		helper, width, height, fps, bitrateKbps, codec, 0, false,
	)
}

// NativeScreenCaptureCommandWithAudio builds the primary-display command with
// optional system audio. With audio enabled the helper captures system audio
// and writes 20 ms 48 kHz stereo s16 PCM frames to fd 3; video remains Annex-B
// H.264 or H.265 on stdout.
func NativeScreenCaptureCommandWithAudio(
	helper string,
	width, height, fps, bitrateKbps int,
	codec string,
	audio bool,
) *exec.Cmd {
	return NativeScreenCaptureCommandForDisplayWithAudio(
		helper, width, height, fps, bitrateKbps, codec, 0, audio,
	)
}

// NativeScreenCaptureCommandForDisplay adds an explicit display selection.
// displayID 0 preserves the legacy "capture the main display" behavior; the
// helper resolves the id to an SCContentFilter at startup and after every
// stream restart.
func NativeScreenCaptureCommandForDisplay(
	helper string,
	width, height, fps, bitrateKbps int,
	codec string,
	displayID uint32,
) *exec.Cmd {
	return NativeScreenCaptureCommandForDisplayWithAudio(
		helper, width, height, fps, bitrateKbps, codec, displayID, false,
	)
}

// NativeScreenCaptureCommandForDisplayWithAudio combines a selected display
// with the optional audio pipe. Both are resolved by the helper at startup and
// after every capture restart.
func NativeScreenCaptureCommandForDisplayWithAudio(
	helper string,
	width, height, fps, bitrateKbps int,
	codec string,
	displayID uint32,
	audio bool,
) *exec.Cmd {
	helperCodec := "h264"
	if desktop.NormalizeVideoCodec(codec) == desktop.VideoCodecH265 {
		helperCodec = "hevc"
	}
	args := []string{
		"-width", strconv.Itoa(width),
		"-height", strconv.Itoa(height),
		"-fps", strconv.Itoa(fps),
		"-bitrate", strconv.Itoa(bitrateKbps),
		"-codec", helperCodec,
		"-framed",
	}
	if displayID != 0 {
		args = append(args, "-display-id", strconv.FormatUint(uint64(displayID), 10))
	}
	if audio {
		args = append(args, "-audio")
	}
	return exec.Command(helper, args...)
}

// FFmpegScreenCaptureCommand is the bring-up fallback. macOS uses
// avfoundation; Windows uses DXGI Desktop Duplication plus Intel QSV. Both
// paths emit Annex-B on stdout so the endpoint host does not need a
// platform-specific video path.
func FFmpegScreenCaptureCommand(width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return ffmpegWindowsScreenCaptureCommand(width, height, fps, bitrateKbps, codec)
	}
	scale := fmt.Sprintf(
		"scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
		width, height, width, height,
	)
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-f", "avfoundation",
		"-framerate", strconv.Itoa(fps),
		"-pixel_format", "nv12",
		"-capture_cursor", "1",
		"-i", "1",
		"-an",
		"-vf", scale,
	}
	if desktop.NormalizeVideoCodec(codec) == desktop.VideoCodecH265 {
		args = append(args,
			"-c:v", "hevc_videotoolbox",
			"-realtime", "1",
			"-allow_sw", "1",
			"-g", strconv.Itoa(fps*5),
			"-b:v", fmt.Sprintf("%dk", bitrateKbps),
			"-f", "hevc",
			"-",
		)
		return exec.Command("ffmpeg", args...)
	}
	args = append(args,
		"-c:v", "h264_videotoolbox",
		"-realtime", "1",
		"-allow_sw", "1",
		"-g", strconv.Itoa(fps*5),
		"-b:v", fmt.Sprintf("%dk", bitrateKbps),
		"-f", "h264",
		"-",
	)
	return exec.Command("ffmpeg", args...)
}

// ffmpegWindowsScreenCaptureCommand uses DXGI Desktop Duplication through
// ffmpeg's ddagrab filter and Intel Quick Sync Video for encoding. The D3D11
// frame is mapped to a QSV surface and scaled by vpp_qsv, so the normal path
// does not read frames back to the CPU.
func ffmpegWindowsScreenCaptureCommand(width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	encoder := "h264_qsv"
	format := "h264"
	if desktop.NormalizeVideoCodec(codec) == desktop.VideoCodecH265 {
		encoder = "hevc_qsv"
		format = "hevc"
	}
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-init_hw_device", "d3d11va=dx",
		"-init_hw_device", "qsv=qs@dx",
		"-f", "lavfi",
		"-i", fmt.Sprintf("ddagrab=0:framerate=%d:draw_mouse=1", fps),
		"-an",
		"-vf", fmt.Sprintf(
			"hwmap=derive_device=qsv,format=qsv,vpp_qsv=w=%d:h=%d",
			width, height,
		),
		"-c:v", encoder,
		"-preset", "veryfast",
		"-bf", "0",
		"-g", strconv.Itoa(fps * 5),
		"-b:v", fmt.Sprintf("%dk", bitrateKbps),
		"-maxrate", fmt.Sprintf("%dk", bitrateKbps),
		"-bufsize", fmt.Sprintf("%dk", bitrateKbps*2),
		"-f", format,
		"-",
	}
	return exec.Command("ffmpeg", args...)
}

// ScreenVideoSize preserves the main display aspect for the requested width,
// matching the legacy single-display behavior.
func ScreenVideoSize(requestedWidth int) (int, int) {
	displayWidth, displayHeight := ScreenDisplaySize()
	return fitVideoSize(requestedWidth, displayWidth, displayHeight)
}

// ScreenVideoSizeForDisplay preserves the selected display's pixel aspect. The
// video dimensions must follow the display being captured, not the main
// display; normalized input then maps onto the same display's point bounds.
func ScreenVideoSizeForDisplay(requestedWidth int, display desktop.DisplayInfo) (int, int) {
	displayWidth, displayHeight := display.PixelWidth, display.PixelHeight
	if displayWidth <= 0 || displayHeight <= 0 {
		displayWidth, displayHeight = display.Width, display.Height
	}
	return fitVideoSize(requestedWidth, displayWidth, displayHeight)
}

func fitVideoSize(requestedWidth, displayWidth, displayHeight int) (int, int) {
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

type captureCommandForCodec func(width, height, fps, bitrateKbps int, codec string, displayID uint32) *exec.Cmd

func defaultCaptureCommand(source, helper string, audio bool) captureCommandForCodec {
	switch source {
	case "test":
		return func(width, height, fps, bitrateKbps int, codec string, _ uint32) *exec.Cmd {
			return desktop.TestPatternCommandForCodecRate(width, height, fps, bitrateKbps, codec)
		}
	case "screen":
		return func(width, height, fps, bitrateKbps int, codec string, displayID uint32) *exec.Cmd {
			return NativeScreenCaptureCommandForDisplayWithAudio(
				helper, width, height, fps, bitrateKbps, codec, displayID, audio,
			)
		}
	case "ffmpeg-screen":
		// avfoundation has no display-id selector; it remains the single-display
		// bring-up fallback.
		return func(width, height, fps, bitrateKbps int, codec string, _ uint32) *exec.Cmd {
			return FFmpegScreenCaptureCommand(width, height, fps, bitrateKbps, codec)
		}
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
