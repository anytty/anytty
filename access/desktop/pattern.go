package desktop

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

// TestPatternCommand is a development-only H.264 test pattern. Production
// hosts replace it with ScreenCaptureKit/Graphics Capture/PipeWire and the
// platform hardware encoder. On macOS this already uses VideoToolbox, the same
// hardware encoder family as the production capture path. The libx264 fallback
// exists only for development on other platforms.
func TestPatternCommand(width, height, fps int) *exec.Cmd {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-re",
		"-f", "lavfi",
		"-i", fmt.Sprintf("testsrc2=size=%dx%d:rate=%d", width, height, fps),
		"-an",
		"-pix_fmt", "yuv420p",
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
	args = append(args, "-f", "h264", "-")
	return exec.Command("ffmpeg", args...)
}

// StreamH264 reads an Annex-B H.264 byte stream and writes access units to the
// session video track at the target frame rate. It is used by the Phase 1
// test-pattern host and by integration tests.
func StreamH264(ctx context.Context, input io.Reader, session *Session, fps int) error {
	if err := session.WaitReady(ctx); err != nil {
		return err
	}
	if fps <= 0 {
		fps = 30
	}
	duration := time.Second / time.Duration(fps)
	ticker := time.NewTicker(duration)
	defer ticker.Stop()

	parser := newAnnexBParser()
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := input.Read(buffer)
		if n > 0 {
			for _, unit := range parser.push(buffer[:n]) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-ticker.C:
				}
				if err := session.WriteSample(media.Sample{
					Data:     unit,
					Duration: duration,
				}); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				if tail := parser.flush(); len(tail) > 0 {
					_ = session.WriteSample(media.Sample{Data: tail, Duration: duration})
				}
				return nil
			}
			return readErr
		}
	}
}

// annexBParser groups NAL units into H.264 access units: a new VCL NAL starts
// a new access unit, while SPS/PPS/SEI stay attached to the next frame.
type annexBParser struct {
	buffer  []byte
	current []byte
	hasVCL  bool
}

func newAnnexBParser() *annexBParser { return &annexBParser{} }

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
			if p.hasVCL && isVCL(p.buffer) {
				out = append(out, p.current)
				p.current = nil
				p.hasVCL = false
			}
			return out
		}
		next += start + 3
		nal := p.buffer[start:next]
		p.buffer = p.buffer[next:]
		vcl := isVCL(nal)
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

func isVCL(nal []byte) bool {
	if len(nal) < 4 {
		return false
	}
	typ := nal[3] & 0x1f
	return typ >= 1 && typ <= 5
}
