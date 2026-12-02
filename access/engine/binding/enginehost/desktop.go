package enginehost

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/engine/binding"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

const desktopVideoQueueDepth = 60

// desktopState is the per-engine desktop client. The native wrapper polls
// NextDesktopVideo and hands Annex-B access units to VideoToolbox/MediaCodec;
// the Flutter layer never sees RTP.
type desktopState struct {
	mu     sync.Mutex
	client *desktop.Client
	frames chan []byte
	done   chan struct{}
}

// StartDesktop answers an endpoint SDP offer. The caller transports the
// returned answer through the access signaling layer.
func (host *Host) StartDesktop(ctx context.Context, offer string) (string, error) {
	if strings.TrimSpace(offer) == "" {
		return "", errors.New("desktop: offer is required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	host.desktop.mu.Lock()
	previousClient := host.desktop.client
	signalDesktopDoneLocked(host.desktop.done)
	frames := make(chan []byte, desktopVideoQueueDepth)
	done := make(chan struct{})
	host.desktop.frames = frames
	host.desktop.done = done
	host.desktop.client = nil
	host.desktop.mu.Unlock()

	// Close the old peer outside the lock: Pion may invoke its state callback
	// synchronously, and that callback takes the same lock.
	if previousClient != nil {
		_ = previousClient.Close()
	}

	client, err := desktop.NewClient(desktop.ClientOptions{
		OnVideo: func(sample media.Sample) {
			enqueueDesktopFrame(frames, sample.Data)
		},
		OnConnectionState: func(state webrtc.PeerConnectionState) {
			switch state {
			case webrtc.PeerConnectionStateFailed,
				webrtc.PeerConnectionStateDisconnected,
				webrtc.PeerConnectionStateClosed:
				// Wake NextDesktopVideo so the native reader exits and Flutter
				// can leave the connected state instead of showing a stale
				// texture forever.
				host.desktop.mu.Lock()
				if host.desktop.done == done {
					signalDesktopDoneLocked(done)
				}
				host.desktop.mu.Unlock()
			}
		},
	})
	if err != nil {
		return "", err
	}
	answer, err := client.Answer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  offer,
	})
	if err != nil {
		_ = client.Close()
		return "", err
	}
	host.desktop.mu.Lock()
	keep := host.desktop.done == done
	if keep {
		host.desktop.client = client
	}
	host.desktop.mu.Unlock()
	if !keep {
		// A newer StartDesktop/CloseDesktop replaced this session while the
		// answer was being created.
		_ = client.Close()
	}
	return answer.SDP, nil
}

// NextDesktopVideo waits for the next complete H.264/H.265 access unit. A context
// deadline is a normal polling timeout for the native wrapper.
func (host *Host) NextDesktopVideo(ctx context.Context) ([]byte, error) {
	host.desktop.mu.Lock()
	frames := host.desktop.frames
	done := host.desktop.done
	host.desktop.mu.Unlock()
	if frames == nil || done == nil {
		return nil, binding.ErrClosed
	}
	select {
	case frame := <-frames:
		return frame, nil
	case <-done:
		return nil, binding.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// DesktopMetrics returns the latest Go/Pion receiver metrics for the active
// desktop peer. The native HUD polls this at its normal stats cadence.
func (host *Host) DesktopMetrics() desktop.ClientMetrics {
	host.desktop.mu.Lock()
	client := host.desktop.client
	host.desktop.mu.Unlock()
	if client == nil {
		return desktop.ClientMetrics{}
	}
	return client.Metrics()
}

// SendDesktopInput forwards one input event to the endpoint over the input
// data channel.
func (host *Host) SendDesktopInput(message []byte) error {
	host.desktop.mu.Lock()
	client := host.desktop.client
	host.desktop.mu.Unlock()
	if client == nil {
		return binding.ErrClosed
	}
	return client.SendInput(message)
}

// CloseDesktop stops the desktop peer and wakes any waiting video poller.
func (host *Host) CloseDesktop() error {
	host.desktop.mu.Lock()
	client := host.desktop.client
	signalDesktopDoneLocked(host.desktop.done)
	host.desktop.client = nil
	host.desktop.frames = nil
	host.desktop.done = nil
	host.desktop.mu.Unlock()
	if client != nil {
		return client.Close()
	}
	return nil
}

// signalDesktopDoneLocked closes a session's done channel at most once.
// Callers must hold state.mu: both the peer-state callback and CloseDesktop can
// race to wake the same NextDesktopVideo call.
func signalDesktopDoneLocked(done chan struct{}) {
	if done == nil {
		return
	}
	select {
	case <-done:
		return
	default:
		close(done)
	}
}

func enqueueDesktopFrame(frames chan []byte, data []byte) {
	if len(data) == 0 {
		return
	}
	frame := append([]byte(nil), data...)
	select {
	case frames <- frame:
	default:
		// Keep latency bounded: drop the oldest frame, then retry once. The
		// decoder receives in-band SPS/PPS with keyframes, so a later keyframe
		// recovers a dropped parameter set.
		log.Printf("anytty desktop engine video queue full; dropping oldest frame")
		select {
		case <-frames:
		default:
		}
		select {
		case frames <- frame:
		default:
		}
	}
}
