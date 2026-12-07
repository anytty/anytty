package webrtc

// Phase 1B boundary: the full transport contract suite runs in
// shared/transport/datachannel/contract_test.go over fake Channel endpoints.
// Running contracttest.Run over real Pion would create a PeerConnection and
// gather ICE for every case/subtest; this file instead proves the real
// Answerer/DataChannel wiring for streammux and complete-frame media. The
// datachannel contract suite remains the source of truth for Session semantics.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
	"github.com/anytty/anytty/shared/transport/streammux"
	pion "github.com/pion/webrtc/v4"
)

// sessionLoopbackHandler is the test-only bridge from the existing Answerer
// handler contract to the new Session adapter. It does not change Answerer
// behavior: the Answerer still hands over the same datachannel.Transport.
type sessionLoopbackHandler struct {
	sessions chan *Session
	failures chan error
}

func newSessionLoopbackHandler() *sessionLoopbackHandler {
	return &sessionLoopbackHandler{
		sessions: make(chan *Session, 1),
		failures: make(chan error, 1),
	}
}

func (handler *sessionLoopbackHandler) fail(err error) {
	select {
	case handler.failures <- err:
	default:
	}
}

func (handler *sessionLoopbackHandler) ServeDataChannel(ctx context.Context, connection transport.Transport, fingerprint string) error {
	reliable, ok := connection.(*datachannel.Transport)
	if !ok {
		err := fmt.Errorf("webrtc: Answerer handler received %T, want *datachannel.Transport", connection)
		handler.fail(err)
		return err
	}
	media, err := waitForLoopbackMedia(ctx, reliable)
	if err != nil {
		handler.fail(err)
		return err
	}
	binding, err := ChannelBindingFromDTLSFingerprint(fingerprint)
	if err != nil {
		handler.fail(err)
		return err
	}
	session, err := NewSession(reliable, media, binding, streammux.IDSpaceHigh)
	if err != nil {
		handler.fail(err)
		return err
	}
	defer session.Close()
	handler.sessions <- session
	<-ctx.Done()
	return ctx.Err()
}

func waitForLoopbackMedia(ctx context.Context, reliable *datachannel.Transport) (transport.MediaChannel, error) {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if media := reliable.MediaChannel(); media != nil {
			return media, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("webrtc: media DataChannel was not attached: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func TestSessionLoopbackProtocolAndMediaWithoutDynamicChannels(t *testing.T) {
	handler := newSessionLoopbackHandler()
	clientPeer, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("create client peer: %v", err)
	}
	t.Cleanup(func() { _ = clientPeer.Close() })

	// The Answerer must never create a DataChannel. Registering this before the
	// answer catches any attempt to add a third channel.
	remoteChannels := make(chan string, 4)
	clientPeer.OnDataChannel(func(channel *pion.DataChannel) {
		remoteChannels <- channel.Label()
	})

	protocolChannel, err := clientPeer.CreateDataChannel(protocolChannelLabel, nil)
	if err != nil {
		t.Fatalf("create protocol channel: %v", err)
	}
	ordered := false
	maxRetransmits := uint16(0)
	mediaChannel, err := clientPeer.CreateDataChannel(mediaChannelLabel, &pion.DataChannelInit{
		Ordered:        &ordered,
		MaxRetransmits: &maxRetransmits,
	})
	if err != nil {
		t.Fatalf("create media channel: %v", err)
	}
	protocolOpen := make(chan struct{})
	mediaOpen := make(chan struct{})
	protocolChannel.OnOpen(func() { close(protocolOpen) })
	mediaChannel.OnOpen(func() { close(mediaOpen) })

	baselineAnswerOffer(t, clientPeer, Answerer{Handler: handler}, "session-loopback")
	baselineWaitSignal(t, protocolOpen, "protocol channel open")
	baselineWaitSignal(t, mediaOpen, "media channel open")

	fingerprint, err := RemoteCertificateFingerprint(clientPeer)
	if err != nil {
		t.Fatalf("RemoteCertificateFingerprint: %v", err)
	}
	binding, err := ChannelBindingFromDTLSFingerprint(fingerprint)
	if err != nil {
		t.Fatalf("ChannelBindingFromDTLSFingerprint: %v", err)
	}

	clientReliable := datachannel.New(NewChannel(protocolChannel))
	clientMedia := NewChannel(mediaChannel)
	clientSession, err := NewSession(clientReliable, clientMedia, binding, streammux.IDSpaceLow)
	if err != nil {
		t.Fatalf("NewSession(client): %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	var serverSession *Session
	select {
	case serverSession = <-handler.sessions:
	case err := <-handler.failures:
		t.Fatalf("server Session construction failed: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("server Session was not constructed")
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	clientCaps := clientSession.Capabilities()
	if !clientCaps.ReliableStreams || !clientCaps.HalfClose || !clientCaps.UnreliableMedia {
		t.Fatalf("client capabilities = %+v", clientCaps)
	}
	if clientCaps.TransportKind != "webrtc-datachannel" {
		t.Fatalf("client TransportKind = %q", clientCaps.TransportKind)
	}
	if serverCaps := serverSession.Capabilities(); !serverCaps.UnreliableMedia {
		t.Fatalf("server capabilities = %+v", serverCaps)
	}
	peerBinding, err := serverSession.PeerBinding()
	if err != nil || peerBinding.Validate() != nil {
		t.Fatalf("server PeerBinding = %+v, %v", peerBinding, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	spec := transport.StreamSpec{
		StreamID:     "webrtc-session-loopback",
		ResourceKind: "terminal",
		OpaqueToken:  []byte{0x00, 0x01, 0xff, 0x10},
		Priority:     7,
		Metadata:     map[string]string{"mode": "pty"},
	}
	clientStream, err := clientSession.OpenStream(ctx, spec)
	if err != nil {
		t.Fatalf("client OpenStream: %v", err)
	}
	serverStream, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("server AcceptStream: %v", err)
	}
	assertLoopbackSpec(t, clientStream.Spec(), spec)
	assertLoopbackSpec(t, serverStream.Spec(), spec)

	for _, payload := range [][]byte{[]byte("protocol-hello"), bytes.Repeat([]byte{0x5a}, 32<<10)} {
		if err := clientStream.Send(ctx, payload); err != nil {
			t.Fatalf("client stream Send: %v", err)
		}
		got, err := serverStream.Recv(ctx)
		if err != nil {
			t.Fatalf("server stream Recv: %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("protocol payload changed: got %d bytes want %d", len(got), len(payload))
		}
	}
	reply := []byte("protocol-reply")
	if err := serverStream.Send(ctx, reply); err != nil {
		t.Fatalf("server stream Send: %v", err)
	}
	got, err := clientStream.Recv(ctx)
	if err != nil {
		t.Fatalf("client stream Recv: %v", err)
	}
	if !bytes.Equal(got, reply) {
		t.Fatalf("protocol reply = %q, want %q", got, reply)
	}

	mediaSpec := transport.MediaSpec{
		Track:         transport.MediaTrackVideo,
		Codec:         "h264",
		MaxFrameBytes: 1 << 20,
		BitrateBPS:    1_000_000,
	}
	clientMediaSession, err := clientSession.OpenMedia(ctx, mediaSpec)
	if err != nil {
		t.Fatalf("client OpenMedia: %v", err)
	}
	serverMediaSession, err := serverSession.AcceptMedia(ctx)
	if err != nil {
		t.Fatalf("server AcceptMedia: %v", err)
	}

	keyframe := transport.MediaFrame{
		Track:      transport.MediaTrackVideo,
		FrameID:    1,
		Codec:      "h264",
		IsKeyframe: true,
		Flags:      0x01,
		Timestamp:  time.Unix(1_700_000_000, 0).UTC(),
		Data:       append([]byte{0x00, 0x00, 0x00, 0x01, 0x67}, bytes.Repeat([]byte{0x11}, 32<<10)...),
	}
	if err := clientMediaSession.SendFrame(ctx, keyframe); err != nil {
		t.Fatalf("client SendFrame(keyframe): %v", err)
	}
	received, err := serverMediaSession.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("server RecvFrame(keyframe): %v", err)
	}
	assertLoopbackMediaFrame(t, received, keyframe)

	pframe := transport.MediaFrame{
		Track:     transport.MediaTrackVideo,
		FrameID:   2,
		Codec:     "h264",
		Timestamp: time.Unix(1_700_000_000, 16_000_000).UTC(),
		Data:      append([]byte{0x00, 0x00, 0x00, 0x01, 0x41}, bytes.Repeat([]byte{0x22}, 8<<10)...),
	}
	if err := serverMediaSession.SendFrame(ctx, pframe); err != nil {
		t.Fatalf("server SendFrame(pframe): %v", err)
	}
	received, err = clientMediaSession.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("client RecvFrame(pframe): %v", err)
	}
	assertLoopbackMediaFrame(t, received, pframe)

	probe, ok := clientMediaSession.(interface{ KeyframeRequestCount() uint64 })
	if !ok {
		t.Fatalf("client media session %T does not expose keyframe feedback", clientMediaSession)
	}
	before := probe.KeyframeRequestCount()
	serverMediaSession.RequestKeyframe()
	if !waitLoopbackCondition(time.Second, func() bool { return probe.KeyframeRequestCount() > before }) {
		t.Fatal("keyframe request was not observed over the media DataChannel")
	}

	if !protocolChannel.Ordered() {
		t.Fatal("protocol DataChannel is no longer ordered")
	}
	if mediaChannel.Ordered() {
		t.Fatal("media DataChannel unexpectedly became ordered")
	}
	select {
	case label := <-remoteChannels:
		t.Fatalf("Answerer created a dynamic DataChannel %q", label)
	case <-time.After(100 * time.Millisecond):
	}

	// CloseWithReason must travel over the same reliable protocol DataChannel
	// while preserving the Answerer's existing Pion lifecycle.
	if err := clientSession.CloseWithReason(transport.CloseReasonAuthRevoked); err != nil {
		t.Fatalf("client CloseWithReason: %v", err)
	}
	select {
	case <-serverSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("peer Session did not observe SessionClose")
	}
	if got := serverSession.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("peer CloseReason = %s, want auth_revoked", got)
	}
}

func TestChannelBindingFromDTLSFingerprint(t *testing.T) {
	digest := sha256.Sum256([]byte("anytty/webrtc/session-test"))
	plain := hex.EncodeToString(digest[:])
	parts := make([]string, len(digest))
	for index, octet := range digest {
		parts[index] = fmt.Sprintf("%02x", octet)
	}
	colon := strings.Join(parts, ":")

	for name, value := range map[string]string{
		"normalized": "sha-256:" + colon,
		"raw colon":  colon,
		"plain hex":  plain,
		"upper case": strings.ToUpper("sha-256:" + colon),
	} {
		binding, err := ChannelBindingFromDTLSFingerprint(value)
		if err != nil {
			t.Fatalf("%s fingerprint rejected: %v", name, err)
		}
		if binding.Kind != transport.ChannelBindingDTLSCertSHA256 {
			t.Fatalf("%s binding kind = %q", name, binding.Kind)
		}
		if binding.Hash != digest {
			t.Fatalf("%s binding hash does not match the certificate digest", name)
		}
		if err := binding.Validate(); err != nil {
			t.Fatalf("%s binding invalid: %v", name, err)
		}
	}

	for name, value := range map[string]string{
		"empty":         "",
		"sha-1":         "sha-1:" + plain,
		"short":         "sha-256:0011",
		"non-hex":       "sha-256:" + strings.Repeat("zz", 32),
		"garbage":       "made-up",
		"wrong version": "sha-512:" + plain,
	} {
		if _, err := ChannelBindingFromDTLSFingerprint(value); err == nil {
			t.Errorf("%s fingerprint was accepted", name)
		}
	}
}

func assertLoopbackSpec(t *testing.T, got, want transport.StreamSpec) {
	t.Helper()
	if got.StreamID != want.StreamID || got.ResourceKind != want.ResourceKind || got.Priority != want.Priority {
		t.Fatalf("stream spec = %+v, want %+v", got, want)
	}
	if !bytes.Equal(got.OpaqueToken, want.OpaqueToken) {
		t.Fatalf("opaque token = %x, want %x", got.OpaqueToken, want.OpaqueToken)
	}
	if len(got.Metadata) != len(want.Metadata) || got.Metadata["mode"] != want.Metadata["mode"] {
		t.Fatalf("metadata = %v, want %v", got.Metadata, want.Metadata)
	}
}

func assertLoopbackMediaFrame(t *testing.T, got, want transport.MediaFrame) {
	t.Helper()
	if got.Track != want.Track || got.FrameID != want.FrameID || got.Codec != want.Codec ||
		got.IsKeyframe != want.IsKeyframe || got.Flags != want.Flags {
		t.Fatalf("media frame metadata = %+v, want %+v", got, want)
	}
	if !got.Timestamp.Equal(want.Timestamp) {
		t.Fatalf("media timestamp = %s, want %s", got.Timestamp, want.Timestamp)
	}
	if !bytes.Equal(got.Data, want.Data) {
		t.Fatalf("media data length = %d, want %d", len(got.Data), len(want.Data))
	}
}

func waitLoopbackCondition(timeout time.Duration, check func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}
