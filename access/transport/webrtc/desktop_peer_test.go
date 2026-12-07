package webrtc

import (
	"testing"
	"time"

	pion "github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func TestSessionOfferReceivesAnswerAndInput(t *testing.T) {
	input := make(chan string, 1)
	session, err := NewDesktopPeer(DesktopSessionOptions{
		OnInput: func(message []byte) {
			input <- string(message)
		},
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = session.Close() }()

	offer, err := session.Offer()
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	client, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatalf("client peer: %v", err)
	}
	defer func() { _ = client.Close() }()

	remote := make(chan *pion.DataChannel, 1)
	client.OnDataChannel(func(channel *pion.DataChannel) {
		remote <- channel
	})

	if err := client.SetRemoteDescription(offer); err != nil {
		t.Fatalf("client SetRemoteDescription: %v", err)
	}
	answer, err := client.CreateAnswer(nil)
	if err != nil {
		t.Fatalf("CreateAnswer: %v", err)
	}
	if err := client.SetLocalDescription(answer); err != nil {
		t.Fatalf("SetLocalDescription: %v", err)
	}
	<-pion.GatheringCompletePromise(client)

	if err := session.SetAnswer(*client.LocalDescription()); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}

	var channel *pion.DataChannel
	select {
	case channel = <-remote:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for the desktop input data channel")
	}
	opened := make(chan struct{})
	channel.OnOpen(func() { close(opened) })
	select {
	case <-opened:
	case <-time.After(8 * time.Second):
		t.Fatal("input data channel did not open")
	}

	const message = `{"type":"pointer","x":0.5,"y":0.5,"button":"left","down":true}`
	if err := channel.SendText(message); err != nil {
		t.Fatalf("SendText: %v", err)
	}
	select {
	case got := <-input:
		if got != message {
			t.Fatalf("input = %q, want %q", got, message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("host did not receive the input message")
	}

	if session.VideoTrack() == nil {
		t.Fatal("desktop session has no video track")
	}
}

func TestSessionWriteSampleAfterCloseFails(t *testing.T) {
	session, err := NewDesktopPeer(DesktopSessionOptions{})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := session.WriteSample(media.Sample{}); err == nil {
		t.Fatal("WriteSample after Close must fail")
	}
}
