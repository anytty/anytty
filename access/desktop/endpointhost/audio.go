package endpointhost

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/anytty/anytty/access/desktop"
)

// ScreenCaptureKit system audio travels on a dedicated pipe (child fd 3), not
// on the video stdout stream. That keeps a blocked video sender or a busy
// network path from delaying audio, and vice versa. The helper writes:
//
//	uint32 big-endian payload length
//	"ATAU"
//	uint32 big-endian sample frames per channel (must be 960)
//	interleaved signed-16 PCM (48 kHz stereo)
//
// There is no timestamp on the wire: Opus packets carry a fixed 20 ms RTP
// duration and the host playout policy is real-time.
const (
	audioFrameMagic     = "ATAU"
	audioFrameHeaderLen = 8
	maxAudioFrameBytes  = 32 * 1024
)

// AudioPipe is the parent end of the helper's audio channel. CloseWrite must be
// called after cmd.Start so the reader observes EOF when the helper exits.
type AudioPipe struct {
	Read  *os.File
	write *os.File
	once  sync.Once
}

// NewAudioPipe creates the anonymous pipe that will be attached as child fd 3.
func NewAudioPipe() (*AudioPipe, error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("desktop audio pipe: %w", err)
	}
	return &AudioPipe{Read: read, write: write}, nil
}

// Attach appends the write end to cmd.ExtraFiles. It must be the first extra
// file so the helper always finds the channel at fd 3.
func (pipe *AudioPipe) Attach(cmd *exec.Cmd) {
	if pipe == nil || cmd == nil {
		return
	}
	cmd.ExtraFiles = append(cmd.ExtraFiles, pipe.write)
}

// CloseWrite closes the parent's copy of the write end after the child starts.
func (pipe *AudioPipe) CloseWrite() {
	if pipe == nil || pipe.write == nil {
		return
	}
	_ = pipe.write.Close()
}

func (pipe *AudioPipe) Close() {
	if pipe == nil {
		return
	}
	pipe.once.Do(func() {
		if pipe.write != nil {
			_ = pipe.write.Close()
		}
		if pipe.Read != nil {
			_ = pipe.Read.Close()
		}
	})
}

// DecodeAudioFrame validates one helper audio payload and returns its PCM.
func DecodeAudioFrame(payload []byte) ([]byte, error) {
	if len(payload) < audioFrameHeaderLen {
		return nil, fmt.Errorf("desktop audio frame is %d bytes, want at least %d", len(payload), audioFrameHeaderLen)
	}
	if string(payload[:4]) != audioFrameMagic {
		return nil, fmt.Errorf("desktop audio frame has invalid magic %q", payload[:4])
	}
	frames := binary.BigEndian.Uint32(payload[4:8])
	pcm := payload[audioFrameHeaderLen:]
	if frames != desktop.AudioFrameSamples {
		return nil, fmt.Errorf(
			"desktop audio frame has %d samples, want %d",
			frames,
			desktop.AudioFrameSamples,
		)
	}
	if len(pcm) != desktop.AudioFrameBytes {
		return nil, fmt.Errorf(
			"desktop audio frame has %d PCM bytes, want %d",
			len(pcm),
			desktop.AudioFrameBytes,
		)
	}
	return pcm, nil
}

// StreamAudio reads framed PCM from the helper until ctx is cancelled or the
// pipe closes. WriteAudioPCM only queues, so a slow encoder cannot block this
// reader.
// AudioWriter is the encoded-audio boundary shared by the transport adapter
// and the access resource stream.
type AudioWriter interface {
	WriteAudioPCM([]byte) error
}

func StreamAudio(ctx context.Context, reader io.Reader, session AudioWriter) error {
	if reader == nil {
		return errors.New("desktop: audio reader is required")
	}
	if session == nil {
		return errors.New("desktop: audio session is required")
	}
	var length [4]byte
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
				return fmt.Errorf("desktop: truncated audio frame header: %w", err)
			}
			return err
		}
		size := binary.BigEndian.Uint32(length[:])
		if size == 0 || size > maxAudioFrameBytes {
			return fmt.Errorf("desktop: invalid audio frame size %d", size)
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return fmt.Errorf("desktop: truncated audio frame: %w", err)
		}
		pcm, err := DecodeAudioFrame(payload)
		if err != nil {
			return err
		}
		if err := session.WriteAudioPCM(pcm); err != nil {
			return err
		}
	}
}
