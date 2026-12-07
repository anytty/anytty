package webrtc

// Phase 0B baseline: lock the existing Pion answerer behavior without
// introducing transport.Session. The harness reuses the real Pion loopback
// helpers from answerer_test.go (createGatheredOffer, recordingAuthorizedHandler).

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	pion "github.com/pion/webrtc/v4"
)

func TestBaselineReliableProtocolChannelAndChannelPolicy(t *testing.T) {
	handler := &recordingAuthorizedHandler{called: make(chan struct{}), result: make(chan error, 1)}
	clientPeer, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("create client peer: %v", err)
	}
	defer clientPeer.Close()

	serverCreated := make(chan *pion.DataChannel, 1)
	clientPeer.OnDataChannel(func(channel *pion.DataChannel) {
		select {
		case serverCreated <- channel:
		default:
		}
	})

	protocolChannel, err := clientPeer.CreateDataChannel(protocolChannelLabel, nil)
	if err != nil {
		t.Fatalf("create protocol channel: %v", err)
	}
	protocolOpen := make(chan struct{})
	protocolChannel.OnOpen(func() { close(protocolOpen) })
	protocolMessages := make(chan []byte, 4)
	protocolChannel.OnMessage(baselineMessageSink(protocolMessages))

	// Unknown labels are not dynamically promoted into resource channels.
	unknownChannel, err := clientPeer.CreateDataChannel("files", nil)
	if err != nil {
		t.Fatalf("create unknown channel: %v", err)
	}
	unknownClosed := make(chan struct{})
	unknownChannel.OnClose(func() { close(unknownClosed) })

	baselineAnswerOffer(t, clientPeer, Answerer{Handler: handler}, "baseline-protocol")

	baselineWaitSignal(t, protocolOpen, "protocol channel open")
	baselineWaitSignal(t, handler.called, "authorized handler")
	baselineWaitSignal(t, unknownClosed, "unknown channel close")

	protocolTransport, _ := handler.snapshot()
	conn, ok := protocolTransport.(interface{ MediaChannel() transport.MediaChannel })
	if !ok {
		t.Fatalf("protocol transport %T has no MediaChannel accessor", protocolTransport)
	}
	if media := conn.MediaChannel(); media != nil {
		t.Fatal("protocol-only baseline unexpectedly attached a media channel")
	}

	clientFrames := [][]byte{
		{0x00, 0x00, 0x01, 0x65, 0x00, 0xff},
		[]byte(`{"type":"input","payload":"00 00 01 65"}`),
	}
	for _, frame := range clientFrames {
		if err := protocolChannel.Send(frame); err != nil {
			t.Fatalf("client protocol send: %v", err)
		}
	}
	for index, want := range clientFrames {
		got, err := protocolTransport.Recv()
		if err != nil {
			t.Fatalf("server protocol recv %d: %v", index, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("server protocol frame %d changed: got %x want %x", index, got, want)
		}
	}

	serverFrames := [][]byte{
		{0x00, 0x00, 0x00, 0x01, 0x41, 0x9a},
		[]byte("protocol-response"),
	}
	for _, frame := range serverFrames {
		if err := protocolTransport.Send(frame); err != nil {
			t.Fatalf("server protocol send: %v", err)
		}
	}
	for index, want := range serverFrames {
		got := baselineWaitMessage(t, protocolMessages, "client protocol recv")
		if !bytes.Equal(got, want) {
			t.Fatalf("client protocol frame %d changed: got %x want %x", index, got, want)
		}
	}

	select {
	case channel := <-serverCreated:
		t.Fatalf("answerer created a dynamic DataChannel %q", channel.Label())
	case <-time.After(50 * time.Millisecond):
	}

	handler.result <- nil
}

func TestBaselineProtocolAndOptionalUnorderedMediaChannels(t *testing.T) {
	handler := &recordingAuthorizedHandler{called: make(chan struct{}), result: make(chan error, 1)}
	clientPeer, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("create client peer: %v", err)
	}
	defer clientPeer.Close()

	protocolChannel, err := clientPeer.CreateDataChannel(protocolChannelLabel, nil)
	if err != nil {
		t.Fatalf("create protocol channel: %v", err)
	}
	if !protocolChannel.Ordered() {
		t.Fatal("protocol channel must be ordered")
	}
	protocolOpen := make(chan struct{})
	protocolChannel.OnOpen(func() { close(protocolOpen) })

	ordered := false
	maxRetransmits := uint16(0)
	mediaChannel, err := clientPeer.CreateDataChannel(mediaChannelLabel, &pion.DataChannelInit{
		Ordered:        &ordered,
		MaxRetransmits: &maxRetransmits,
	})
	if err != nil {
		t.Fatalf("create media channel: %v", err)
	}
	if mediaChannel.Ordered() {
		t.Fatal("baseline media channel must be unordered")
	}
	mediaOpen := make(chan struct{})
	mediaChannel.OnOpen(func() { close(mediaOpen) })
	clientMedia := make(chan []byte, 2)
	mediaChannel.OnMessage(baselineMessageSink(clientMedia))

	baselineAnswerOffer(t, clientPeer, Answerer{Handler: handler}, "baseline-media")

	baselineWaitSignal(t, protocolOpen, "protocol channel open")
	baselineWaitSignal(t, mediaOpen, "media channel open")
	baselineWaitSignal(t, handler.called, "authorized handler")
	protocolTransport, _ := handler.snapshot()
	media := baselineWaitMediaChannel(t, protocolTransport)

	protocolFrame := bytes.Repeat([]byte{0x00, 0x00, 0x01, 0x65, 0x7f}, 8<<10)
	if err := protocolChannel.Send(protocolFrame); err != nil {
		t.Fatalf("client protocol send: %v", err)
	}
	got, err := protocolTransport.Recv()
	if err != nil {
		t.Fatalf("server protocol recv: %v", err)
	}
	if !bytes.Equal(got, protocolFrame) {
		t.Fatalf("large protocol frame changed: got %d bytes want %d", len(got), len(protocolFrame))
	}

	mediaToClient := bytes.Repeat([]byte{0x00, 0x00, 0x00, 0x01, 0x26, 0x01, 0xaf}, 6<<10)
	if err := media.Send(mediaToClient); err != nil {
		t.Fatalf("server media send: %v", err)
	}
	got = baselineWaitMessage(t, clientMedia, "client media recv")
	if !bytes.Equal(got, mediaToClient) {
		t.Fatalf("server media frame changed: got %d bytes want %d", len(got), len(mediaToClient))
	}

	serverMedia := make(chan []byte, 2)
	media.SetMessageHandler(baselinePayloadSink(serverMedia))
	mediaToServer := bytes.Repeat([]byte{0x00, 0x00, 0x01, 0x02, 0x55}, 5<<10)
	if err := mediaChannel.Send(mediaToServer); err != nil {
		t.Fatalf("client media send: %v", err)
	}
	got = baselineWaitMessage(t, serverMedia, "server media recv")
	if !bytes.Equal(got, mediaToServer) {
		t.Fatalf("client media frame changed: got %d bytes want %d", len(got), len(mediaToServer))
	}

	handler.result <- nil
}

func baselineAnswerOffer(t *testing.T, clientPeer *pion.PeerConnection, answerer Answerer, sessionID string) *SignalingAnswer {
	t.Helper()
	offer := createGatheredOffer(t, clientPeer)
	answer, err := answerer.Answer(context.Background(), &SignalingOffer{SessionID: sessionID, SDP: offer.SDP}, nil)
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	t.Cleanup(answer.lifecycle.closeAndWait)
	if err := clientPeer.SetRemoteDescription(pion.SessionDescription{Type: pion.SDPTypeAnswer, SDP: answer.SDP}); err != nil {
		t.Fatalf("set remote answer: %v", err)
	}
	for _, candidate := range answer.Candidates {
		if err := clientPeer.AddICECandidate(pion.ICECandidateInit{
			Candidate:        candidate.Candidate,
			SDPMid:           stringPointer(candidate.SDPMid),
			SDPMLineIndex:    uint16Pointer(uint16(candidate.SDPMLineIndex)),
			UsernameFragment: stringPointer(candidate.UsernameFragment),
		}); err != nil {
			t.Fatalf("add remote candidate: %v", err)
		}
	}
	return answer
}

func baselineWaitSignal(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func baselineWaitMessage(t *testing.T, messages <-chan []byte, what string) []byte {
	t.Helper()
	select {
	case message := <-messages:
		return message
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return nil
	}
}

func baselineWaitMediaChannel(t *testing.T, conn transport.Transport) transport.MediaChannel {
	t.Helper()
	provider, ok := conn.(interface{ MediaChannel() transport.MediaChannel })
	if !ok {
		t.Fatalf("protocol transport %T has no MediaChannel accessor", conn)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if media := provider.MediaChannel(); media != nil {
			return media
		}
		if time.Now().After(deadline) {
			t.Fatal("protocol transport did not receive the media channel")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func baselineMessageSink(messages chan<- []byte) func(pion.DataChannelMessage) {
	return func(message pion.DataChannelMessage) {
		baselineSendPayload(messages, message.Data)
	}
}

func baselinePayloadSink(messages chan<- []byte) func([]byte) {
	return func(payload []byte) {
		baselineSendPayload(messages, payload)
	}
}

func baselineSendPayload(messages chan<- []byte, payload []byte) {
	select {
	case messages <- append([]byte(nil), payload...):
	default:
	}
}
