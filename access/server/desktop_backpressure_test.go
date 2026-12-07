package server

import (
	"context"
	"sync"
	"testing"

	"github.com/anytty/anytty/proto/access/wire"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
)

type stubMediaChannel struct {
	mu       sync.Mutex
	buffered uint64
	sent     [][]byte
	sendErr  error
}

func (m *stubMediaChannel) Send(payload []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sendErr != nil {
		return m.sendErr
	}
	m.sent = append(m.sent, append([]byte(nil), payload...))
	return nil
}

func (m *stubMediaChannel) BufferedAmount() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.buffered
}

func (m *stubMediaChannel) SetMessageHandler(func([]byte)) {}
func (m *stubMediaChannel) SetCloseHandler(func())         {}
func (m *stubMediaChannel) Close() error                   { return nil }

type stubDesktopConn struct {
	media    sharedtransport.MediaChannel
	buffered uint64
	sendErr  error
	sent     [][]byte
}

func (c *stubDesktopConn) Send(frame []byte) error {
	if c.sendErr != nil {
		return c.sendErr
	}
	c.sent = append(c.sent, append([]byte(nil), frame...))
	return nil
}
func (c *stubDesktopConn) Recv() ([]byte, error)                 { return nil, nil }
func (c *stubDesktopConn) Close() error                          { return nil }
func (c *stubDesktopConn) Done() <-chan struct{}                 { return make(chan struct{}) }
func (c *stubDesktopConn) MediaChannel() sharedtransport.MediaChannel { return c.media }
func (c *stubDesktopConn) OutboundBufferedAmount() uint64        { return c.buffered }

type stubCongestionSession struct {
	mu           sync.Mutex
	keyframes    int
	congested    int
	uncongested  int
}

func (s *stubCongestionSession) SetAnswer(context.Context, string) error { return nil }
func (s *stubCongestionSession) SetViewOnly(bool) error                  { return nil }
func (s *stubCongestionSession) Done() <-chan struct{}                   { return make(chan struct{}) }
func (s *stubCongestionSession) Close() error                            { return nil }
func (s *stubCongestionSession) RequestKeyframe() {
	s.mu.Lock()
	s.keyframes++
	s.mu.Unlock()
}
func (s *stubCongestionSession) ReportTransportBackpressure(congested bool) {
	s.mu.Lock()
	if congested {
		s.congested++
	} else {
		s.uncongested++
	}
	s.mu.Unlock()
}

func TestDesktopResourceDropsPFramesUnderMediaBackpressureAndRecoversOnIDR(t *testing.T) {
	media := &stubMediaChannel{buffered: mediaPFrameMaxBuffered + 1024}
	conn := &stubDesktopConn{media: media}
	ctrl := &stubCongestionSession{}
	res := &desktopResource{
		owner:    &session{conn: conn},
		channel:  1,
		session:  ctrl,
		codec:    "h264",
		useMedia: true,
	}

	pFrame := []byte{0x00, 0x00, 0x00, 0x01, 0x41, 0x9a, 0x01, 0x02}
	idrFrame := []byte{0x00, 0x00, 0x00, 0x01, 0x65, 0x88, 0x84, 0x00}

	// Congested P-frame must be dropped without failing SendVideo.
	if err := res.SendVideo(pFrame); err != nil {
		t.Fatalf("congested P-frame returned error: %v", err)
	}
	if len(media.sent) != 0 {
		t.Fatalf("expected congested P-frame to be dropped, sent=%d", len(media.sent))
	}
	if ctrl.keyframes != 1 || ctrl.congested != 1 {
		t.Fatalf("expected keyframe+congestion feedback, got kf=%d cong=%d", ctrl.keyframes, ctrl.congested)
	}

	// Even after buffer drains, subsequent P-frames stay dropped until an IDR arrives.
	media.buffered = 0
	if err := res.SendVideo(pFrame); err != nil {
		t.Fatalf("post-drop P-frame returned error: %v", err)
	}
	if len(media.sent) != 0 {
		t.Fatalf("expected P-frame before recovery IDR to be dropped, sent=%d", len(media.sent))
	}

	// Recovery IDR clears drop gate and resumes sending.
	if err := res.SendVideo(idrFrame); err != nil {
		t.Fatalf("recovery IDR returned error: %v", err)
	}
	if len(media.sent) != 1 {
		t.Fatalf("expected recovery IDR to be sent, sent=%d", len(media.sent))
	}
	if err := res.SendVideo(pFrame); err != nil {
		t.Fatalf("post-IDR P-frame returned error: %v", err)
	}
	if len(media.sent) != 2 {
		t.Fatalf("expected post-IDR P-frame to be sent, sent=%d", len(media.sent))
	}
}

func TestDesktopResourceAllowsPFrameAfterLargeKeyframe(t *testing.T) {
	const keyframeBytes = 700 << 10
	media := &stubMediaChannel{}
	conn := &stubDesktopConn{media: media}
	ctrl := &stubCongestionSession{}
	res := &desktopResource{
		owner:    &session{conn: conn},
		channel:  1,
		session:  ctrl,
		codec:    "h265",
		useMedia: true,
	}

	// A high-bitrate H.265 IDR alone is close to the old 512 KiB P-frame
	// threshold. Its following P-frame must still be admitted, otherwise the
	// server drops the GOP and enters a one-IDR-per-second recovery loop.
	media.buffered = keyframeBytes
	idrFrame := []byte{0x00, 0x00, 0x00, 0x01, 0x26, 0x01, 0xaf}
	if err := res.SendVideo(idrFrame); err != nil {
		t.Fatalf("large IDR returned error: %v", err)
	}
	pFrame := []byte{0x00, 0x00, 0x00, 0x01, 0x02, 0x01, 0xd0}
	if err := res.SendVideo(pFrame); err != nil {
		t.Fatalf("P-frame after large IDR returned error: %v", err)
	}
	if len(media.sent) != 2 {
		t.Fatalf("expected IDR and following P-frame to be sent, sent=%d", len(media.sent))
	}
	if ctrl.keyframes != 0 {
		t.Fatalf("unexpected keyframe request after large IDR: %d", ctrl.keyframes)
	}
}

func TestDesktopResourceIgnoresReliableBackpressureAndOversizedFrames(t *testing.T) {
	conn := &stubDesktopConn{sendErr: datachannel.ErrBackpressure}
	ctrl := &stubCongestionSession{}
	res := &desktopResource{
		owner:    &session{conn: conn},
		channel:  1,
		session:  ctrl,
		codec:    "h264",
		useMedia: false,
	}

	pFrame := []byte{0x00, 0x00, 0x00, 0x01, 0x41, 0x9a, 0x01, 0x02}
	if err := res.SendVideo(pFrame); err != nil {
		t.Fatalf("reliable backpressure must not kill capture, got: %v", err)
	}
	oversized := make([]byte, wire.MaxFrameSize+16)
	if err := res.SendVideo(oversized); err != nil {
		t.Fatalf("oversized frame must be dropped cleanly, got: %v", err)
	}
}
