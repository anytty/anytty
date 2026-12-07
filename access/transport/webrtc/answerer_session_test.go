package webrtc

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
	"github.com/anytty/anytty/shared/transport/streammux"
	pion "github.com/pion/webrtc/v4"
)

type answererSessionHandler struct {
	sessions      chan transport.Session
	failures      chan error
	requiresMedia bool
	block         bool
}

func newAnswererSessionHandler(requiresMedia, block bool) *answererSessionHandler {
	return &answererSessionHandler{
		sessions:      make(chan transport.Session, 1),
		failures:      make(chan error, 1),
		requiresMedia: requiresMedia,
		block:         block,
	}
}

func (handler *answererSessionHandler) SessionRequiresMedia() bool {
	return handler.requiresMedia
}

func (handler *answererSessionHandler) ServeSession(ctx context.Context, session transport.Session) error {
	handler.sessions <- session
	if handler.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

func (handler *answererSessionHandler) fail(err error) {
	select {
	case handler.failures <- err:
	default:
	}
}

func TestAnswererSessionHandlerWaitsForMediaAndUsesDTLSBinding(t *testing.T) {
	handler := newAnswererSessionHandler(false, true)
	answerer := Answerer{
		SessionHandler:    handler,
		RequireMedia:      true,
		MediaReadyTimeout: 5 * time.Second,
	}
	clientPeer, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("create client peer: %v", err)
	}
	defer clientPeer.Close()
	protocolChannel, err := clientPeer.CreateDataChannel(protocolChannelLabel, nil)
	if err != nil {
		t.Fatalf("create protocol channel: %v", err)
	}
	ordered := false
	maxRetransmits := uint16(0)
	mediaChannel, err := clientPeer.CreateDataChannel(mediaChannelLabel, &pion.DataChannelInit{
		Ordered: &ordered, MaxRetransmits: &maxRetransmits,
	})
	if err != nil {
		t.Fatalf("create media channel: %v", err)
	}
	protocolOpen := make(chan struct{})
	mediaOpen := make(chan struct{})
	protocolChannel.OnOpen(func() { close(protocolOpen) })
	mediaChannel.OnOpen(func() { close(mediaOpen) })

	baselineAnswerOffer(t, clientPeer, answerer, "session-handler-media")
	baselineWaitSignal(t, protocolOpen, "protocol channel open")
	baselineWaitSignal(t, mediaOpen, "media channel open")

	var serverSession transport.Session
	select {
	case serverSession = <-handler.sessions:
	case err := <-handler.failures:
		t.Fatalf("session handler construction failed: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("session handler was not invoked")
	}
	if caps := serverSession.Capabilities(); !caps.UnreliableMedia || !caps.ReliableStreams {
		t.Fatalf("server Session capabilities = %+v", caps)
	}

	fingerprint, err := RemoteCertificateFingerprint(clientPeer)
	if err != nil {
		t.Fatalf("RemoteCertificateFingerprint: %v", err)
	}
	wantBinding, err := ChannelBindingFromDTLSFingerprint(fingerprint)
	if err != nil {
		t.Fatalf("ChannelBindingFromDTLSFingerprint: %v", err)
	}
	gotBinding, err := serverSession.PeerBinding()
	if err != nil || gotBinding != wantBinding {
		t.Fatalf("server Session PeerBinding = %#v, %v; want %#v", gotBinding, err, wantBinding)
	}

	clientReliable := datachannel.New(NewChannel(protocolChannel))
	clientMedia := NewChannel(mediaChannel)
	clientSession, err := NewSession(clientReliable, clientMedia, wantBinding, streammux.IDSpaceLow)
	if err != nil {
		t.Fatalf("client NewSession: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	if err := clientSession.CloseWithReason(transport.CloseReasonAuthRevoked); err != nil {
		t.Fatalf("client CloseWithReason: %v", err)
	}
	select {
	case <-serverSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("server Session did not observe the peer SessionClose")
	}
	if got := serverSession.CloseReason(); got != transport.CloseReasonAuthRevoked {
		t.Fatalf("server Session CloseReason = %s, want auth_revoked", got)
	}
}

func TestAnswererSessionHandlerWithoutMediaDoesNotWait(t *testing.T) {
	handler := newAnswererSessionHandler(false, true)
	answerer := Answerer{SessionHandler: handler}
	clientPeer, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("create client peer: %v", err)
	}
	defer clientPeer.Close()
	protocolChannel, err := clientPeer.CreateDataChannel(protocolChannelLabel, nil)
	if err != nil {
		t.Fatalf("create protocol channel: %v", err)
	}
	protocolOpen := make(chan struct{})
	protocolChannel.OnOpen(func() { close(protocolOpen) })

	baselineAnswerOffer(t, clientPeer, answerer, "session-handler-no-media")
	baselineWaitSignal(t, protocolOpen, "protocol channel open")

	// defaultMediaReadyTimeout is 5s; a non-media connection must construct the
	// Session immediately instead of waiting for a media channel that never
	// opens.
	select {
	case serverSession := <-handler.sessions:
		if caps := serverSession.Capabilities(); caps.UnreliableMedia {
			t.Fatalf("non-media Session capabilities = %+v", caps)
		}
	case err := <-handler.failures:
		t.Fatalf("non-media session handler failed: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("non-media Session waited for a media DataChannel")
	}
}

func TestAnswererSessionHandlerMediaRequirementTimesOut(t *testing.T) {
	handler := newAnswererSessionHandler(true, true)
	sessionErrors := make(chan error, 1)
	answerer := Answerer{
		SessionHandler:    handler,
		MediaReadyTimeout: 150 * time.Millisecond,
		OnSessionError:    func(err error) { sessionErrors <- err },
	}
	clientPeer, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("create client peer: %v", err)
	}
	defer clientPeer.Close()
	protocolChannel, err := clientPeer.CreateDataChannel(protocolChannelLabel, nil)
	if err != nil {
		t.Fatalf("create protocol channel: %v", err)
	}
	protocolOpen := make(chan struct{})
	protocolChannel.OnOpen(func() { close(protocolOpen) })

	baselineAnswerOffer(t, clientPeer, answerer, "session-handler-media-timeout")
	baselineWaitSignal(t, protocolOpen, "protocol channel open")

	select {
	case err := <-sessionErrors:
		if err == nil || !strings.Contains(err.Error(), "media DataChannel was not ready") {
			t.Fatalf("media timeout error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("bounded media wait did not fail the connection")
	}
	select {
	case session := <-handler.sessions:
		t.Fatalf("session handler ran without required media: %T", session)
	default:
	}
}
