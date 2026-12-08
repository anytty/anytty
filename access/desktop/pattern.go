package desktop

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"runtime"
	"time"

	sharedtransport "github.com/anytty/anytty/shared/transport"
)

const (
	framedStreamMagic     = "ATF1"
	framedCursorMagic     = "ATCU"
	maxFramedAccessUnit   = 8 << 20
	framedLengthPrefixLen = 4
)

// TestPatternCommand is a development-only H.264 test pattern. Production
// hosts replace it with ScreenCaptureKit/Graphics Capture/PipeWire and the
// platform hardware encoder. On macOS this already uses VideoToolbox, the same
// hardware encoder family as the production capture path. The libx264 fallback
// exists only for development on other platforms.
func TestPatternCommand(width, height, fps int) *exec.Cmd {
	return TestPatternCommandForCodec(width, height, fps, VideoCodecH264)
}

// TestPatternCommandForCodec builds the ffmpeg test-pattern source for one
// negotiated codec. macOS uses the same VideoToolbox hardware family as the
// production ScreenCaptureKit helper; other platforms use an ffmpeg software
// encoder for unit tests only.
func TestPatternCommandForCodec(width, height, fps int, codec string) *exec.Cmd {
	return TestPatternCommandForCodecRate(width, height, fps, 0, codec)
}

// TestPatternCommandForCodecRate adds an explicit encoder bitrate for the
// development host so its default 30 fps / 8 Mbps profile is exercised by the
// synthetic source as well as the screen helper.
func TestPatternCommandForCodecRate(width, height, fps, bitrateKbps int, codec string) *exec.Cmd {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-re",
		"-f", "lavfi",
		"-i", fmt.Sprintf("testsrc2=size=%dx%d:rate=%d", width, height, fps),
		"-an",
		"-pix_fmt", "yuv420p",
	}
	if NormalizeVideoCodec(codec) == VideoCodecH265 {
		if runtime.GOOS == "darwin" {
			args = append(args,
				"-c:v", "hevc_videotoolbox",
				"-realtime", "1",
				"-allow_sw", "1",
			)
		} else {
			args = append(args,
				"-c:v", "libx265",
				"-preset", "ultrafast",
				"-tune", "zerolatency",
				"-x265-params", "repeat-headers=1:keyint=60:min-keyint=60:scenecut=0",
			)
		}
		if bitrateKbps > 0 {
			args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps))
		}
		args = append(args, "-f", "hevc", "-")
		return exec.Command("ffmpeg", args...)
	}
	if runtime.GOOS == "darwin" {
		args = append(args,
			"-c:v", "h264_videotoolbox",
			"-realtime", "1",
			"-allow_sw", "1",
		)
	} else {
		args = append(args,
			"-c:v", "libx264",
			"-preset", "ultrafast",
			"-tune", "zerolatency",
			"-profile:v", "baseline",
		)
	}
	if bitrateKbps > 0 {
		args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps))
	}
	args = append(args, "-f", "h264", "-")
	return exec.Command("ffmpeg", args...)
}

// StreamH264 reads an Annex-B H.264 byte stream and writes access units to the
// session video track at the target frame rate.
func StreamH264(ctx context.Context, input io.Reader, session VideoWriter, fps int) error {
	return StreamVideo(ctx, input, session, fps, VideoCodecH264)
}

// StreamH265 reads an Annex-B H.265 byte stream and writes access units to the
// session video track at the target frame rate.
func StreamH265(ctx context.Context, input io.Reader, session VideoWriter, fps int) error {
	return StreamVideo(ctx, input, session, fps, VideoCodecH265)
}

// StreamVideo reads an Annex-B H.264/H.265 byte stream and writes access units
// to the session media sink. The session's negotiated codec must match codec.
// VideoWriter is the encoded-media boundary shared by the transport adapter and
// the access resource stream; it carries complete neutral frames only.
type VideoWriter interface {
	WaitReady(context.Context) error
	SendFrame(context.Context, sharedtransport.MediaFrame) error
	SendInput([]byte) error
}

func StreamVideo(ctx context.Context, input io.Reader, session VideoWriter, fps int, codec string) error {
	if err := session.WaitReady(ctx); err != nil {
		return err
	}
	codec = NormalizeVideoCodec(codec)
	if codec == "" {
		return fmt.Errorf("desktop: unsupported stream codec")
	}
	if fps <= 0 {
		fps = 30
	}
	duration := time.Second / time.Duration(fps)
	stats := newStreamStats(codec, fps)
	var previousWrite time.Time
	var frameID uint64
	write := func(unit []byte) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		// The capture helper multiplexes cursor-style messages into the
		// length-prefixed stream. They are control data on the input data
		// channel, not video samples: the client renders its own low-latency
		// pointer but uses the host's artwork.
		if bytes.HasPrefix(unit, []byte(framedCursorMagic)) {
			payload := unit[len(framedCursorMagic):]
			if len(payload) > 0 {
				if err := session.SendInput(payload); err != nil {
					// A cursor-style message can race the data-channel open.
					// Never let it kill the video stream; the helper retries.
					log.Printf("anytty desktop cursor style send failed: %v", err)
				}
			}
			return nil
		}
		writeStarted := time.Now()
		if !previousWrite.IsZero() {
			// The encoder emits a low-rate residual heartbeat while the desktop
			// is idle and a normal 30/60 fps cadence while it changes. Keep the
			// actual interval on the frame timestamp so the transport adapter
			// can advance the RTP timestamp honestly instead of pretending the
			// heartbeat is 60 fps.
			if elapsed := writeStarted.Sub(previousWrite); elapsed < time.Millisecond ||
				elapsed > 2*time.Second {
				writeStarted = previousWrite.Add(duration)
			}
		}
		previousWrite = writeStarted
		frameID++
		frame := sharedtransport.MediaFrame{
			Track:      sharedtransport.MediaTrackVideo,
			FrameID:    frameID,
			Codec:      codec,
			IsKeyframe: annexBContainsKeyframe(codec, unit),
			Timestamp:  writeStarted,
			Data:       unit,
		}
		if err := session.SendFrame(ctx, frame); err != nil {
			return err
		}
		stats.observe(unit)
		if blocked := time.Since(writeStarted); blocked > 100*time.Millisecond {
			log.Printf(
				"anytty desktop stream write blocked for %s size=%d",
				blocked.Round(time.Millisecond),
				len(unit),
			)
		}
		return nil
	}

	reader := bufio.NewReader(input)
	prefix := make([]byte, len(framedStreamMagic))
	n, readErr := io.ReadFull(reader, prefix)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return readErr
	}
	if n == len(framedStreamMagic) && string(prefix) == framedStreamMagic {
		return readFramedAccessUnits(ctx, reader, write)
	}
	if NormalizeVideoCodec(codec) == VideoCodecPyroWave {
		// PyroWave is not an Annex-B codec. Falling back to the H.264/H.265
		// parser turns PYW1 bytes into bogus frames that the Android decoder
		// rejects. A missing ATF1 marker is a capture-helper protocol error;
		// fail explicitly instead of silently producing a black stream.
		return fmt.Errorf("desktop: PyroWave helper stream is missing %q framing", framedStreamMagic)
	}
	// The capture helper can emit the original Annex-B stream (or a caller may
	// use ffmpeg/test patterns). Feed the prefix back into the legacy parser.
	input = io.MultiReader(bytes.NewReader(prefix[:n]), reader)

	parser := newAnnexBParser(codec)
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := input.Read(buffer)
		if n > 0 {
			for _, unit := range parser.push(buffer[:n]) {
				if err := write(unit); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				if tail := parser.flush(); len(tail) > 0 {
					if err := write(tail); err != nil {
						return err
					}
				}
				return nil
			}
			return readErr
		}
	}
}

// readFramedAccessUnits consumes the helper's length-prefixed stream. The
// helper emits each complete access unit immediately, so the host does not
// have to wait for the next frame's start code (the old Annex-B parser hold).
func readFramedAccessUnits(ctx context.Context, reader io.Reader, write func([]byte) error) error {
	var length [framedLengthPrefixLen]byte
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if _, err := io.ReadFull(reader, length[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("desktop: truncated framed stream header: %w", err)
			}
			return err
		}
		size := binary.BigEndian.Uint32(length[:])
		if size == 0 || size > maxFramedAccessUnit {
			return fmt.Errorf("desktop: invalid framed access unit size %d", size)
		}
		unit := make([]byte, size)
		if _, err := io.ReadFull(reader, unit); err != nil {
			return fmt.Errorf("desktop: truncated framed access unit: %w", err)
		}
		if err := write(unit); err != nil {
			return err
		}
	}
}

type streamStats struct {
	codec string
	fps   int

	started   time.Time
	lastLog   time.Time
	frames    int
	bytes     int
	maxFrame  int
	keyframes int
	keyBytes  int
	maxKey    int
}

func newStreamStats(codec string, fps int) *streamStats {
	now := time.Now()
	return &streamStats{codec: codec, fps: fps, started: now, lastLog: now}
}

func (s *streamStats) observe(unit []byte) {
	size := len(unit)
	s.frames++
	s.bytes += size
	if size > s.maxFrame {
		s.maxFrame = size
	}
	if annexBContainsKeyframe(s.codec, unit) {
		s.keyframes++
		s.keyBytes += size
		if size > s.maxKey {
			s.maxKey = size
		}
		log.Printf("anytty desktop encoded keyframe size=%d codec=%s", size, s.codec)
	}
	now := time.Now()
	if now.Sub(s.lastLog) < 2*time.Second {
		return
	}
	elapsed := now.Sub(s.started).Seconds()
	if elapsed <= 0 {
		elapsed = 1
	}
	keyAvg := 0
	if s.keyframes > 0 {
		keyAvg = s.keyBytes / s.keyframes
	}
	log.Printf(
		"anytty desktop stream stats codec=%s target_fps=%d avg_fps=%.1f avg_bytes=%d max_frame=%d keyframes=%d key_avg=%d key_max=%d",
		s.codec,
		s.fps,
		float64(s.frames)/elapsed,
		s.bytes/max(s.frames, 1),
		s.maxFrame,
		s.keyframes,
		keyAvg,
		s.maxKey,
	)
	s.frames = 0
	s.bytes = 0
	s.maxFrame = 0
	s.keyframes = 0
	s.keyBytes = 0
	s.maxKey = 0
	s.started = now
	s.lastLog = now
}

// ContainsKeyframe reports whether an Annex-B H.264/H.265 access unit carries
// a random-access picture (IDR / CRA). Empty codec defaults to H.264.
func ContainsKeyframe(codec string, unit []byte) bool {
	return annexBContainsKeyframe(codec, unit)
}

func annexBContainsKeyframe(codec string, unit []byte) bool {
	if NormalizeVideoCodec(codec) == VideoCodecPyroWave {
		// Every PyroWave frame is independently decodable (intra-only).
		return len(unit) > 0
	}
	for offset := 0; offset+4 < len(unit); {
		index := bytes.Index(unit[offset:], []byte{0, 0, 1})
		if index < 0 {
			return false
		}
		nal := offset + index + 3
		if nal+2 >= len(unit) {
			return false
		}
		if NormalizeVideoCodec(codec) == VideoCodecH265 {
			typ := (unit[nal] >> 1) & 0x3f
			if typ >= 16 && typ <= 21 {
				return true
			}
		} else if unit[nal]&0x1f == 5 {
			return true
		}
		offset = nal + 1
	}
	return false
}

// annexBParser groups NAL units into access units. A VCL NAL (or the first VCL
// after parameter sets/SEI) starts a new frame, while parameter sets and SEI
// stay attached to the next frame. H.265 types are parsed with the two-byte
// NAL header; H.264 uses the one-byte header.
type annexBParser struct {
	buffer  []byte
	current []byte
	hasVCL  bool
	codec   string
}

func newAnnexBParser(codec string) *annexBParser {
	return &annexBParser{codec: NormalizeVideoCodec(codec)}
}

func (p *annexBParser) push(chunk []byte) [][]byte {
	p.buffer = append(p.buffer, chunk...)
	var out [][]byte
	for {
		start := indexStartCode(p.buffer)
		if start < 0 {
			// A start code can straddle a read boundary. Keep the two-byte
			// suffix instead of discarding a partial 00 00 01.
			if len(p.buffer) > 2 {
				p.buffer = append(p.buffer[:0], p.buffer[len(p.buffer)-2:]...)
			}
			return out
		}
		next := indexStartCode(p.buffer[start+3:])
		if next < 0 {
			if start > 0 {
				p.buffer = p.buffer[start:]
			}
			// The next NAL is incomplete, but its header tells us whether a
			// new access unit has started. Flush the previous one now so the
			// final frame is not merged with its predecessor.
			if p.hasVCL && isVCL(p.codec, p.buffer) {
				out = append(out, p.current)
				p.current = nil
				p.hasVCL = false
			}
			return out
		}
		next += start + 3
		nal := p.buffer[start:next]
		p.buffer = p.buffer[next:]
		vcl := isVCL(p.codec, nal)
		if p.hasVCL && !vcl {
			// The capture helper repeats SPS/PPS (and VideoToolbox emits SEI)
			// before every frame. Those parameter sets start the next access
			// unit; flush the completed VCL first so they are not appended to
			// the previous frame. Sending them with the wrong frame timestamp
			// makes MediaCodec treat the trailing SPS/PPS as a new sequence.
			out = append(out, p.current)
			p.current = nil
			p.hasVCL = false
		}
		if vcl && p.hasVCL {
			// A second VCL without an intervening parameter set is a new
			// frame in this stream (VideoToolbox emits one slice per frame).
			out = append(out, p.current)
			p.current = nil
			p.hasVCL = false
		}
		p.current = append(p.current, nal...)
		if vcl {
			p.hasVCL = true
		}
	}
}

func (p *annexBParser) flush() []byte {
	if len(p.buffer) > 0 {
		if start := indexStartCode(p.buffer); start >= 0 {
			p.current = append(p.current, p.buffer[start:]...)
		}
		p.buffer = nil
	}
	out := p.current
	p.current = nil
	p.hasVCL = false
	return out
}

func indexStartCode(data []byte) int {
	return bytes.Index(data, []byte{0, 0, 1})
}

func isVCL(codec string, nal []byte) bool {
	if len(nal) < 4 {
		return false
	}
	typ := nal[3]
	if codec == VideoCodecH265 {
		// H.265 NAL header is two bytes: forbidden(1) | type(6) | layer(6) |
		// tid+1(3). VCL NAL unit types are 0..31.
		typeBits := (typ >> 1) & 0x3f
		return typeBits <= 31
	}
	typeBits := typ & 0x1f
	return typeBits >= 1 && typeBits <= 5
}
