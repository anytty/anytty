package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestSessionAcceptorRejectsSignedGrantAbsentFromAccessStoreOverSession(t *testing.T) {
	identity, credential, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
	unknown, err := remoteauth.Issue(identity.PrivateKey, remoteauth.Claims{
		GrantID: "grant-not-registered", IssuerDeviceID: identity.DeviceID,
		SubjectKeyFingerprint: credential.Identity.Fingerprint, Policy: remoteauth.DefaultPersistentPolicy(),
		IssuedAt: now.Add(-time.Minute), NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour),
		RevocationID: "grant-not-registered", Nonce: "unregistered-grant-nonce",
	})
	if err != nil {
		t.Fatal(err)
	}
	credential.CapabilityGrant = unknown
	authBinding, transportBinding := sessionModeBindings(t)
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
	})
	bound := &sessionModeBoundSession{Session: serverSession, binding: transportBinding}
	core := newRecordingSessionCore()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- (SessionAcceptor{SessionCore: core, Identity: identity, AccessStore: store, Now: fixedSessionNow(now)}).
			ServeSession(ctx, bound)
	}()

	control := openSessionModeControl(t, ctx, clientSession)
	carrier, err := remoteauth.NewMessageStreamTransport(control, clientSession.Done())
	if err != nil {
		t.Fatalf("client carrier: %v", err)
	}
	_, clientErr := (remoteauth.ClientHandshake{Now: fixedSessionNow(now)}).Authenticate(ctx, carrier, remoteauth.ClientHandshakeRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		Credential: credential, ChannelBinding: authBinding,
	})
	if clientErr == nil || !strings.Contains(clientErr.Error(), "REVOKED") {
		t.Fatalf("unregistered signed grant client error = %v", clientErr)
	}
	if serverErr := <-done; serverErr == nil || !strings.Contains(serverErr.Error(), "revoked") {
		t.Fatalf("unregistered signed grant server error = %v", serverErr)
	}
	if core.calls.Load() != 0 {
		t.Fatalf("unregistered signed grant reached core %d times", core.calls.Load())
	}
	select {
	case <-clientSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("rejected Session did not close the peer Session")
	}
}

func TestSessionAcceptorRejectsLocalUnixBindingBeforeCore(t *testing.T) {
	identity, _, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer clientSession.Close()
	defer serverSession.Close()

	core := newRecordingSessionCore()
	err = (SessionAcceptor{SessionCore: core, Identity: identity, AccessStore: store, Now: fixedSessionNow(now)}).
		ServeSession(context.Background(), serverSession)
	if err == nil || !strings.Contains(err.Error(), "rejects local Unix") {
		t.Fatalf("generic local Unix ingress error = %v", err)
	}
	if core.calls.Load() != 0 {
		t.Fatalf("local Unix session reached core %d times", core.calls.Load())
	}
}

func TestSessionPeerBindingConvertsIntoExistingAccountRequest(t *testing.T) {
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer clientSession.Close()
	defer serverSession.Close()

	peerBinding, err := clientSession.PeerBinding()
	if err != nil {
		t.Fatalf("PeerBinding: %v", err)
	}
	authBinding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		t.Fatalf("ChannelBindingFromTransport: %v", err)
	}
	// ClientAccountRequest still takes the proto-backed remoteauth.ChannelBinding;
	// the handshake signature and wire proto are unchanged.
	request := remoteauth.ClientAccountRequest{
		ExpectedDeviceID:          "device-1",
		ExpectedDeviceFingerprint: "device-fingerprint",
		ChannelBinding:            authBinding,
	}
	if request.ChannelBinding.Kind != remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX {
		t.Fatalf("account request binding kind = %s, want LOCAL_UNIX", request.ChannelBinding.Kind)
	}
	if err := request.ChannelBinding.Validate(); err != nil {
		t.Fatalf("account request binding is invalid: %v", err)
	}
	if roundTripped := request.ChannelBinding.TransportBinding(); roundTripped != peerBinding {
		t.Fatalf("account request binding round trip = %#v, want %#v", roundTripped, peerBinding)
	}
}

func sessionFixture(t *testing.T, policy remoteauth.AccessPolicy) (remoteauth.Identity, remoteauth.ClientAccessCredential, *remoteauth.AccessStore, time.Time) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate identity: %v", err)
	}
	identity, err := remoteauth.NewIdentity("device-1", privateKey)
	if err != nil {
		t.Fatalf("NewIdentity: %v", err)
	}
	if !bytes.Equal(identity.PublicKey, publicKey) {
		t.Fatal("identity public key mismatch")
	}
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("endpoint-1", rand.Reader)
	if err != nil {
		t.Fatalf("GenerateClientAccessIdentity: %v", err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{Now: fixedSessionNow(now)})
	if err != nil {
		t.Fatalf("LoadAccessStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, _, err := store.IssuePairingBundle(remoteauth.PairingIssueOptions{Policy: policy, TicketTTL: time.Hour, GrantLifetime: time.Hour, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := remoteauth.EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.RedeemPairingBundle(payload, clientIdentity.PublicKey, "session-fixture", now)
	if err != nil {
		t.Fatal(err)
	}
	return identity, remoteauth.ClientAccessCredential{
		Version: 3, EndpointID: clientIdentity.EndpointID, Identity: clientIdentity,
		CapabilityGrant: result.Grant, UpdatedAt: now,
	}, store, now
}

func sessionDTLSBinding(t *testing.T) remoteauth.ChannelBinding {
	t.Helper()
	binding, err := remoteauth.DTLSChannelBinding(sessionDTLSFingerprint())
	if err != nil {
		t.Fatal(err)
	}
	return binding
}

func sessionDTLSFingerprint() string {
	return "sha-256:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11:11"
}

func fixedSessionNow(now time.Time) func() time.Time {
	return func() time.Time { return now }
}

var _ transport.Session = (*sessionModeBoundSession)(nil)
