package assist

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestAssistHandshakeIssuesEphemeralViewOnlyGrant(t *testing.T) {
	identity, err := remoteauth.NewIdentity("assist-host", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x68}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	broker := NewBroker(BrokerOptions{Random: bytes.NewReader(bytes.Repeat([]byte{0x69}, 8192))})
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{MaxLevel: remoteauth.AccessLevelViewOnly})
	if err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("assist-client", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := remoteauth.NewPrivateClientAccessSigner(clientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := remoteauth.DTLSChannelBinding("sha-256:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22:22")
	if err != nil {
		t.Fatal(err)
	}
	clientConn, serverConn := memory.NewPair()
	defer clientConn.Close()
	defer serverConn.Close()
	serverDone := make(chan error, 1)
	go func() {
		_, err := (remoteauth.ServerHandshake{Identity: identity, AccessStore: store, Assist: broker}).Accept(context.Background(), serverConn, binding)
		serverDone <- err
	}()
	result, err := (remoteauth.ClientAssistHandshake{}).Join(context.Background(), clientConn, remoteauth.ClientAssistRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		AssistCode: code.Code, ClientLabel: "phone", RequestedLevel: remoteauth.AccessLevelFull,
		Identity: clientIdentity, Signer: signer, ChannelBinding: binding,
		OnWaitingConsent: func(requestID string, _ time.Time) {
			if err := broker.Decide(context.Background(), requestID, true, remoteauth.AccessLevelViewOnly); err != nil {
				t.Errorf("decide: %v", err)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.GrantID == "" || result.Policy.Mode != remoteauth.GrantModeEphemeral || result.Policy.Level != remoteauth.AccessLevelViewOnly {
		t.Fatalf("assist result = %#v", result)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}
