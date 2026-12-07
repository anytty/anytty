package remoteauth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
	"github.com/anytty/anytty/shared/transport/streammux"
)

func openCarrierPair(t *testing.T) (clientSession, serverSession *memory.Session, clientStream, serverStream transport.MessageStream) {
	t.Helper()
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	clientStream, err = clientSession.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: streammux.ControlResourceKind,
		Priority:     streammux.PriorityControl,
	})
	if err != nil {
		t.Fatalf("client OpenStream: %v", err)
	}
	serverStream, err = serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("server AcceptStream: %v", err)
	}
	return clientSession, serverSession, clientStream, serverStream
}

func TestMessageStreamTransportCapabilityHandshakeOverControlStream(t *testing.T) {
	identity, credential, store, now := handshakeFixture(t, managePolicy())
	binding := fixtureDTLSBinding(t, 0x11)
	clientSession, serverSession, clientStream, serverStream := openCarrierPair(t)

	clientCarrier, err := NewMessageStreamTransport(clientStream, clientSession.Done())
	if err != nil {
		t.Fatalf("client carrier: %v", err)
	}
	serverCarrier, err := NewMessageStreamTransport(serverStream, serverSession.Done())
	if err != nil {
		t.Fatalf("server carrier: %v", err)
	}
	t.Cleanup(func() {
		_ = clientCarrier.Close()
		_ = serverCarrier.Close()
	})

	type serverResult struct {
		result ServerHandshakeResult
		err    error
	}
	serverDone := make(chan serverResult, 1)
	go func() {
		result, acceptErr := (ServerHandshake{Identity: identity, AccessStore: store, Now: fixedNow(now)}).
			Accept(context.Background(), serverCarrier, binding)
		serverDone <- serverResult{result: result, err: acceptErr}
	}()

	claims, err := (ClientHandshake{Now: fixedNow(now)}).Authenticate(context.Background(), clientCarrier, ClientHandshakeRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		Credential: credential, ChannelBinding: binding,
	})
	if err != nil {
		t.Fatalf("Authenticate over MessageStream: %v", err)
	}
	server := <-serverDone
	if server.err != nil || server.result.Mode != ServerHandshakeModeCapability {
		t.Fatalf("server handshake result=%+v err=%v", server.result, server.err)
	}
	if server.result.Claims.GrantID != claims.GrantID || server.result.Claims.SubjectKeyFingerprint != credential.Identity.Fingerprint {
		t.Fatalf("server claims = %+v, client claims = %+v", server.result.Claims, claims)
	}

	// The handshake must not consume the control stream: the next complete
	// frame sent through the same MessageStream is application data.
	postAuth := bytes.Repeat([]byte{0x42, 0x17}, 512)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := clientStream.Send(ctx, postAuth); err != nil {
		t.Fatalf("send post-auth frame: %v", err)
	}
	received, err := serverStream.Recv(ctx)
	if err != nil {
		t.Fatalf("recv post-auth frame: %v", err)
	}
	if !bytes.Equal(received, postAuth) {
		t.Fatalf("post-auth frame changed: got %d bytes want %d", len(received), len(postAuth))
	}

	// Only the control stream was opened; the server side must not have a
	// second accepted stream waiting.
	extraCtx, extraCancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer extraCancel()
	if extra, err := serverSession.AcceptStream(extraCtx); err == nil || extra != nil {
		t.Fatalf("unexpected extra accepted stream: %v", extra)
	}
}

func TestMessageStreamTransportFailureKeepsControlScoped(t *testing.T) {
	identity, credential, store, now := handshakeFixture(t, DefaultPersistentPolicy())
	claims, err := Verify(credential.CapabilityGrant, identity.Fingerprint, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RevokeGrant(claims.GrantID); err != nil {
		t.Fatal(err)
	}
	binding := fixtureDTLSBinding(t, 0x11)
	clientSession, serverSession, clientStream, serverStream := openCarrierPair(t)
	clientCarrier, err := NewMessageStreamTransport(clientStream, clientSession.Done())
	if err != nil {
		t.Fatalf("client carrier: %v", err)
	}
	serverCarrier, err := NewMessageStreamTransport(serverStream, serverSession.Done())
	if err != nil {
		t.Fatalf("server carrier: %v", err)
	}

	serverDone := make(chan error, 1)
	go func() {
		_, acceptErr := (ServerHandshake{Identity: identity, AccessStore: store, Now: fixedNow(now)}).
			Accept(context.Background(), serverCarrier, binding)
		serverDone <- acceptErr
	}()
	_, clientErr := (ClientHandshake{Now: fixedNow(now)}).Authenticate(context.Background(), clientCarrier, ClientHandshakeRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		Credential: credential, ChannelBinding: binding,
	})
	if clientErr == nil || HandshakeCodeOf(clientErr) != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_CAPABILITY_REVOKED {
		t.Fatalf("revoked capability error = %v", clientErr)
	}
	if serverErr := <-serverDone; serverErr == nil || HandshakeCodeOf(serverErr) != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_CAPABILITY_REVOKED {
		t.Fatalf("server revoked capability error = %v", serverErr)
	}

	// Closing a failed handshake carrier is stream-scoped and idempotent; the
	// owning Session is still usable for a fresh control stream.
	if err := clientCarrier.Close(); err != nil {
		t.Fatalf("client carrier close: %v", err)
	}
	if err := clientCarrier.Close(); err != nil {
		t.Fatalf("second client carrier close: %v", err)
	}
	if err := serverCarrier.Close(); err != nil {
		t.Fatalf("server carrier close: %v", err)
	}
	if err := serverCarrier.Close(); err != nil {
		t.Fatalf("second server carrier close: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := clientStream.Close(); err != nil {
		t.Fatalf("client control stream close: %v", err)
	}
	secondClient, err := clientSession.OpenStream(ctx, transport.StreamSpec{StreamID: "second-control"})
	if err != nil {
		t.Fatalf("open second stream after handshake failure: %v", err)
	}
	secondServer, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("accept second stream after handshake failure: %v", err)
	}
	payload := []byte("session-still-alive")
	if err := secondClient.Send(ctx, payload); err != nil {
		t.Fatalf("second stream send: %v", err)
	}
	received, err := secondServer.Recv(ctx)
	if err != nil || !bytes.Equal(received, payload) {
		t.Fatalf("second stream recv = %q, %v", received, err)
	}
}

func TestMessageStreamTransportMapsCompleteFramesAndSessionDone(t *testing.T) {
	clientSession, serverSession, clientStream, serverStream := openCarrierPair(t)
	clientCarrier, err := NewMessageStreamTransport(clientStream, clientSession.Done())
	if err != nil {
		t.Fatalf("client carrier: %v", err)
	}
	serverCarrier, err := NewMessageStreamTransport(serverStream, serverSession.Done())
	if err != nil {
		t.Fatalf("server carrier: %v", err)
	}

	payloads := [][]byte{
		[]byte("one"),
		bytes.Repeat([]byte{0x00}, 4096),
		{},
		bytes.Repeat([]byte{0xff, 0x01}, 1024),
	}
	for index, payload := range payloads {
		if err := clientCarrier.Send(payload); err != nil {
			t.Fatalf("send frame %d: %v", index, err)
		}
		received, err := serverCarrier.Recv()
		if err != nil {
			t.Fatalf("recv frame %d: %v", index, err)
		}
		if !bytes.Equal(received, payload) {
			t.Fatalf("frame %d changed: got %d bytes want %d", index, len(received), len(payload))
		}
	}

	if err := clientSession.Close(); err != nil {
		t.Fatalf("close session: %v", err)
	}
	select {
	case <-clientCarrier.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("carrier Done did not follow Session Done")
	}
	if err := clientCarrier.Close(); err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("carrier close after session done: %v", err)
	}
}
