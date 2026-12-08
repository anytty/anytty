package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
)

type quicTestInputSession struct {
	inputs chan []byte
	done   chan struct{}
}

func (*quicTestInputSession) Start(context.Context) error  { return nil }
func (*quicTestInputSession) RequestKeyframe()             {}
func (*quicTestInputSession) SetViewOnly(bool) error       { return nil }
func (s *quicTestInputSession) Done() <-chan struct{}      { return s.done }
func (*quicTestInputSession) Close() error                 { return nil }
func (s *quicTestInputSession) HandleInput(payload []byte) { s.inputs <- append([]byte(nil), payload...) }

var _ desktop.EndpointInput = (*quicTestInputSession)(nil)

type quicTestFallbackMedia struct {
	sent int
}

func (m *quicTestFallbackMedia) SendFrame(context.Context, sharedtransport.MediaFrame) error {
	m.sent++
	return nil
}
func (*quicTestFallbackMedia) RecvFrame(context.Context) (sharedtransport.MediaFrame, error) {
	return sharedtransport.MediaFrame{}, sharedtransport.ErrStreamClosed
}
func (*quicTestFallbackMedia) RequestKeyframe()              {}
func (*quicTestFallbackMedia) SetBitrate(int64)              {}
func (*quicTestFallbackMedia) OnTargetBitrate(func(int64))   {}
func (*quicTestFallbackMedia) OnBackpressure(func(bool))     {}
func (*quicTestFallbackMedia) Stats() sharedtransport.MediaStats { return sharedtransport.MediaStats{} }
func (*quicTestFallbackMedia) Close() error                  { return nil }

func TestDesktopQUICHubUpgradeReplayRejectionAndFallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hub, err := startDesktopQUICHub(slog.Default())
	if err != nil {
		t.Fatalf("startDesktopQUICHub: %v", err)
	}
	defer func() { _ = hub.Close() }()

	fallback := &quicTestFallbackMedia{}
	inputSess := &quicTestInputSession{inputs: make(chan []byte, 4), done: make(chan struct{})}
	resource := &desktopResource{session: inputSess}
	resource.attachMedia(fallback)
	defer func() { _ = resource.Close() }()

	offerBytes, token, ok := hub.Register(resource)
	if !ok {
		t.Fatal("hub.Register returned ok=false")
	}
	var offer desktopQUICOffer
	if err := json.Unmarshal(offerBytes, &offer); err != nil {
		t.Fatalf("unmarshal offer: %v", err)
	}
	if offer.Type != desktopQUICOfferMsgType || offer.CertSHA256 == "" || offer.Token == "" {
		t.Fatalf("invalid offer: %+v", offer)
	}
	decodedToken, err := base64.RawStdEncoding.DecodeString(offer.Token)
	if err != nil || !bytes.Equal(decodedToken, token[:]) {
		t.Fatalf("decoded token mismatch: err=%v", err)
	}

	if len(offer.Addrs) == 0 {
		t.Fatal("offer.Addrs is empty")
	}
	_, portStr, err := net.SplitHostPort(offer.Addrs[0])
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", offer.Addrs[0], err)
	}
	dialAddr := fmt.Sprintf("127.0.0.1:%s", portStr)

	// 1. Dial with wrong token must be rejected.
	badSess, err := quictransport.DialPinnedContext(ctx, dialAddr, offer.CertSHA256, nil)
	if err != nil {
		t.Fatalf("DialPinnedContext (bad token): %v", err)
	}
	badAuth, err := badSess.OpenStream(ctx, sharedtransport.StreamSpec{StreamID: desktopQUICAuthStreamID, ResourceKind: "desktop"})
	if err != nil {
		t.Fatalf("OpenStream (bad token): %v", err)
	}
	if err := badAuth.Send(ctx, bytes.Repeat([]byte{0xee}, 32)); err != nil {
		t.Fatalf("Send bad token: %v", err)
	}
	if _, err := badAuth.Recv(ctx); err == nil {
		t.Fatal("expected bad token auth to fail")
	}
	_ = badSess.Close()

	// 2. Dial with valid single-use token upgrades resource.media to QUIC.
	clientSess, err := quictransport.DialPinnedContext(ctx, dialAddr, offer.CertSHA256, nil)
	if err != nil {
		t.Fatalf("DialPinnedContext (valid): %v", err)
	}
	defer func() { _ = clientSess.Close() }()

	authStream, err := clientSess.OpenStream(ctx, sharedtransport.StreamSpec{StreamID: desktopQUICAuthStreamID, ResourceKind: "desktop"})
	if err != nil {
		t.Fatalf("OpenStream (valid): %v", err)
	}
	if err := authStream.Send(ctx, token[:]); err != nil {
		t.Fatalf("Send valid token: %v", err)
	}
	reply, err := authStream.Recv(ctx)
	if err != nil || string(reply) != desktopQUICAuthReplyOK {
		t.Fatalf("auth reply = %q err=%v", reply, err)
	}
	_ = authStream.Close()

	clientMedia, err := clientSess.OpenMedia(ctx, sharedtransport.MediaSpec{Track: sharedtransport.MediaTrackVideo, Codec: "h265"})
	if err != nil {
		t.Fatalf("OpenMedia: %v", err)
	}
	defer func() { _ = clientMedia.Close() }()

	// Wait for server upgradeMedia to take effect.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if resource.mediaSession() != fallback {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if resource.mediaSession() == fallback {
		t.Fatal("resource.media did not upgrade to QUIC")
	}

	// 3. Replaying the consumed token must fail.
	if res := hub.consumeToken(token[:]); res != nil {
		t.Fatal("consumed token was accepted a second time")
	}

	// 4. Send a video frame through resource.SendFrame -> arrives over QUIC (not fallback).
	wantPayload := []byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01, 0xaa, 0xbb}
	if err := resource.SendFrame(ctx, sharedtransport.MediaFrame{
		Track:      sharedtransport.MediaTrackVideo,
		FrameID:    1,
		Codec:      "h265",
		IsKeyframe: true,
		Timestamp:  time.Now(),
		Data:       wantPayload,
	}); err != nil {
		t.Fatalf("SendFrame over QUIC: %v", err)
	}
	got, err := clientMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame over QUIC: %v", err)
	}
	if !bytes.Equal(got.Data, wantPayload) || got.FrameID != 1 {
		t.Fatalf("QUIC frame mismatch: id=%d data=%x", got.FrameID, got.Data)
	}

	// 4b. Send desktop input over QUIC control stream -> reaches resource.session.HandleInput directly.
	wantInput := []byte(`{"type":"text","text":"你好QUIC"}`)
	if err := clientMedia.(*quictransport.MediaSession).SendInput(wantInput); err != nil {
		t.Fatalf("SendInput over QUIC: %v", err)
	}
	select {
	case gotInput := <-inputSess.inputs:
		if !bytes.Equal(gotInput, wantInput) {
			t.Fatalf("QUIC input mismatch: got=%q want=%q", gotInput, wantInput)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for desktop input over QUIC")
	}

	// 5. Closing QUIC triggers automatic fallback to fallbackMedia on next SendFrame.
	_ = clientSess.Close()
	fallbackPayload := []byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01, 0xcc, 0xdd}
	fallbackDeadline := time.Now().Add(2 * time.Second)
	for frameID := uint64(2); time.Now().Before(fallbackDeadline); frameID++ {
		err := resource.SendFrame(ctx, sharedtransport.MediaFrame{
			Track:      sharedtransport.MediaTrackVideo,
			FrameID:    frameID,
			Codec:      "h265",
			IsKeyframe: true,
			Timestamp:  time.Now(),
			Data:       fallbackPayload,
		})
		if err != nil && !errors.Is(err, sharedtransport.ErrSessionClosed) && !errors.Is(err, sharedtransport.ErrStreamClosed) {
			t.Fatalf("SendFrame fallback error: %v", err)
		}
		if resource.mediaSession() == fallback {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if resource.mediaSession() != fallback {
		t.Fatal("resource.media did not fall back after QUIC close")
	}
}
