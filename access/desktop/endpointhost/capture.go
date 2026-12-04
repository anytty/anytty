package endpointhost

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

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
// avfoundation; Windows uses DXGI Desktop Duplication plus Intel QSV; Linux
// uses x11grab plus a probed software encoder. All paths emit Annex-B on stdout
// so the endpoint host does not need a platform-specific video path.
func FFmpegScreenCaptureCommand(width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return ffmpegWindowsScreenCaptureCommand(width, height, fps, bitrateKbps, codec)
	}
	if runtime.GOOS == "linux" {
		return ffmpegLinuxScreenCaptureCommand(width, height, fps, bitrateKbps, codec)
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

// desktopFFmpegBinary resolves the ffmpeg executable for a codec. The H.265
// path intentionally prefers a sibling ffmpeg-h265.exe because the Windows
// Intel Gen9 HEVC encoder works with the older oneVPL/QSV build but not with
// newer oneVPL builds that reject HEVC encode parameters. An explicit
// ANYTTY_DESKTOP_FFMPEG_<CODEC> or ANYTTY_DESKTOP_FFMPEG overrides discovery.
func desktopFFmpegBinary(codec string) string {
	normalized := desktop.NormalizeVideoCodec(codec)
	if normalized == "" {
		normalized = desktop.VideoCodecH264
	}
	envKey := "ANYTTY_DESKTOP_FFMPEG_" + strings.ToUpper(normalized)
	for _, key := range []string{envKey, "ANYTTY_DESKTOP_FFMPEG", "ANYTTY_FFMPEG"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	if executable, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(executable), "ffmpeg-"+normalized+".exe")
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			return candidate
		}
	}
	return "ffmpeg"
}

// ffmpegLinuxScreenCaptureCommand uses ffmpeg's x11grab input. The Linux
// bring-up path is intentionally software-encoded H.264/H.265: it works on
// both X11 desktops and lightweight VMs without assuming a particular VA-API
// or NVENC device. Hardware probing can choose a vendor encoder later.
func ffmpegLinuxScreenCaptureCommand(width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	display := strings.TrimSpace(os.Getenv("DISPLAY"))
	if display == "" {
		display = ":0.0"
	}
	pixFmt := "yuv420p"
	encoder := "libx264"
	format := "h264"
	if desktop.NormalizeVideoCodec(codec) == desktop.VideoCodecH265 {
		encoder = "libx265"
		format = "hevc"
	}
	scale := fmt.Sprintf(
		"scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
		width, height, width, height,
	)
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-f", "x11grab",
		"-framerate", strconv.Itoa(fps),
		"-draw_mouse", "1",
		"-i", display,
		"-an",
		"-vf", scale,
		"-c:v", encoder,
		"-preset", "ultrafast",
		"-tune", "zerolatency",
		"-bf", "0",
		"-g", strconv.Itoa(fps * 5),
		"-b:v", fmt.Sprintf("%dk", bitrateKbps),
		"-maxrate", fmt.Sprintf("%dk", bitrateKbps),
		"-bufsize", fmt.Sprintf("%dk", bitrateKbps*2),
		"-pix_fmt", pixFmt,
		"-f", format,
		"-",
	}
	return exec.Command(desktopFFmpegBinary(normalizedCodecForPlatform(codec)), args...)
}

func normalizedCodecForPlatform(codec string) string {
	normalized := desktop.NormalizeVideoCodec(codec)
	if normalized == "" {
		return desktop.VideoCodecH264
	}
	return normalized
}

// ffmpegWindowsScreenCaptureCommand uses DXGI Desktop Duplication through
// ffmpeg's ddagrab filter and Intel Quick Sync Video for encoding. H.264 keeps
// the frame in D3D11/QSV memory. The working Intel Gen9 HEVC build predates
// dynamic QSV frame-pool mapping, so H.265 reads the captured frame back to
// system memory before the hardware encoder.
func ffmpegWindowsScreenCaptureCommand(width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	normalized := desktop.NormalizeVideoCodec(codec)
	encoder := "h264_qsv"
	format := "h264"
	videoFilter := fmt.Sprintf(
		"hwmap=derive_device=qsv,format=qsv,vpp_qsv=w=%d:h=%d",
		width, height,
	)
	if normalized == desktop.VideoCodecH265 {
		encoder = "hevc_qsv"
		format = "hevc"
		videoFilter = fmt.Sprintf(
			"hwdownload,format=bgra,scale=%d:%d:flags=fast_bilinear,format=nv12",
			width, height,
		)
	}
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-probesize", "32",
		"-analyzeduration", "0",
		"-init_hw_device", "d3d11va=dx",
		"-init_hw_device", "qsv=qs@dx",
		"-f", "lavfi",
		"-i", fmt.Sprintf("ddagrab=0:framerate=%d:draw_mouse=1", fps),
		"-an",
		"-fps_mode", "passthrough",
		"-vf", videoFilter,
		"-c:v", encoder,
		"-preset", "veryfast",
		"-async_depth", "1",
	}
	if normalized != desktop.VideoCodecH265 {
		args = append(args, "-look_ahead", "0")
	}
	args = append(args,
		"-bf", "0",
		"-g", strconv.Itoa(fps*5),
		"-b:v", fmt.Sprintf("%dk", bitrateKbps),
		"-maxrate", fmt.Sprintf("%dk", bitrateKbps),
		"-bufsize", fmt.Sprintf("%dk", bitrateKbps*2),
		"-f", format,
		"-",
	)
	return exec.Command(desktopFFmpegBinary(normalized), args...)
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
		if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
			return fmt.Errorf("native screen source requires macOS or Windows")
		}
		info, err := os.Stat(helper)
		if err != nil || info.IsDir() {
			return fmt.Errorf("native screen capture helper is missing: %s", helper)
		}
		if runtime.GOOS == "darwin" && info.Mode()&0o111 == 0 {
			return fmt.Errorf("ScreenCaptureKit helper is not executable: %s", helper)
		}
		return nil
	default:
		return fmt.Errorf("unknown desktop source %q (want test, screen, or ffmpeg-screen)", source)
	}
}
