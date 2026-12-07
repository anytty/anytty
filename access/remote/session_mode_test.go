package remote

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/sessions"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

type sessionModeBoundSession struct {
	transport.Session
	binding transport.ChannelBinding
	accepts atomic.Int32
}

func (session *sessionModeBoundSession) PeerBinding() (transport.ChannelBinding, error) {
	return session.binding, nil
}

func (session *sessionModeBoundSession) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	session.accepts.Add(1)
	return session.Session.AcceptStream(ctx)
}

type recordingSessionCore struct {
	calls    atomic.Int32
	entered  chan struct{}
	session  transport.Session
	control  transport.MessageStream
	info     sessions.RemoteSessionInfo
	hasInfo  bool
	returned error
}

func newRecordingSessionCore() *recordingSessionCore {
	return &recordingSessionCore{entered: make(chan struct{}, 1)}
}

func (core *recordingSessionCore) ServeSession(context.Context, transport.Session) error {
	core.calls.Add(1)
	return core.returned
}

func (core *recordingSessionCore) ServeSessionWithControl(ctx context.Context, session transport.Session, control transport.MessageStream) error {
	core.calls.Add(1)
	core.session = session
	core.control = control
	core.info, core.hasInfo = sessions.RemoteSessionInfoFromContext(ctx)
	core.entered <- struct{}{}
	return core.returned
}

func sessionModeBindings(t *testing.T) (remoteauth.ChannelBinding, transport.ChannelBinding) {
	t.Helper()
	authBinding := sessionDTLSBinding(t)
	return authBinding, transport.ChannelBinding{
		Kind: transport.ChannelBindingDTLSCertSHA256,
		Hash: authBinding.Hash,
	}
}

func openSessionModeControl(t *testing.T, ctx context.Context, client transport.Session) transport.MessageStream {
	t.Helper()
	control, err := client.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: "control",
		Priority:     1000,
	})
	if err != nil {
		t.Fatalf("open control stream: %v", err)
	}
	return control
}

func TestSessionAcceptorServesCapabilityOverOneControlStream(t *testing.T) {
	identity, credential, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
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
	claims, err := (remoteauth.ClientHandshake{Now: fixedSessionNow(now)}).Authenticate(ctx, carrier, remoteauth.ClientHandshakeRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		Credential: credential, ChannelBinding: authBinding,
	})
	if err != nil {
		t.Fatalf("Authenticate over Session control: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("ServeSession: %v", err)
	}
	select {
	case <-core.entered:
	default:
		t.Fatal("session core was not invoked")
	}
	if core.calls.Load() != 1 {
		t.Fatalf("session core calls = %d, want 1", core.calls.Load())
	}
	if !core.hasInfo || core.info.GrantID != claims.GrantID || core.info.PrincipalID != credential.Identity.Fingerprint {
		t.Fatalf("core remote info = %+v (has=%v), claims = %+v", core.info, core.hasInfo, claims)
	}
	if core.control == nil || core.control.Spec().StreamID != "control" {
		t.Fatalf("core control stream = %#v, want the authenticated control stream", core.control)
	}
	if got := bound.accepts.Load(); got != 1 {
		t.Fatalf("AcceptStream calls = %d, want exactly 1 (control only)", got)
	}

	// The same control stream must still carry application frames after auth.
	payload := []byte("post-auth-frame")
	if err := control.Send(ctx, payload); err != nil {
		t.Fatalf("post-auth control send: %v", err)
	}
	frameCtx, frameCancel := context.WithTimeout(ctx, time.Second)
	defer frameCancel()
	received, err := core.control.Recv(frameCtx)
	if err != nil || string(received) != string(payload) {
		t.Fatalf("post-auth control recv = %q, %v", received, err)
	}
}

func TestSessionAcceptorRejectsRevokedGrantOverSession(t *testing.T) {
	identity, credential, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
	claims, err := remoteauth.Verify(credential.CapabilityGrant, identity.Fingerprint, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RevokeGrant(claims.GrantID); err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("client revoked capability error = %v", clientErr)
	}
	if serverErr := <-done; serverErr == nil || !strings.Contains(serverErr.Error(), "revoked") {
		t.Fatalf("server revoked capability error = %v", serverErr)
	}
	if core.calls.Load() != 0 {
		t.Fatalf("revoked Session reached core %d times", core.calls.Load())
	}
	if got := bound.accepts.Load(); got != 1 {
		t.Fatalf("AcceptStream calls = %d, want exactly 1", got)
	}
	select {
	case <-clientSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("rejected remote Session did not close the peer Session")
	}
}

func TestSessionAcceptorPairingOverSessionNeverEntersCore(t *testing.T) {
	identity, _, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
	issued, err := store.IssuePairingClaim(remoteauth.PairingIssueOptions{
		Policy: remoteauth.DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: 24 * time.Hour,
		Routes: []*remoteauthpb.EndpointRouteConfigV1{{SchemaVersion: 1, RouteId: "direct", Enabled: true, Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{SignalingAddresses: []string{"127.0.0.1:4040"}, IceTcpAddresses: []string{"127.0.0.1:4041"}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("endpoint-1", nil)
	if err != nil {
		t.Fatal(err)
	}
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
	result, err := (remoteauth.ClientPairingHandshake{Now: fixedSessionNow(now)}).Redeem(ctx, carrier, remoteauth.ClientPairingRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		PairingClaimOffer: issued.OfferPayload, Identity: clientIdentity, ChannelBinding: authBinding,
	})
	if err != nil || result.Grant == "" {
		t.Fatalf("pairing over Session result=%#v err=%v", result, err)
	}
	if err := <-done; err != nil {
		t.Fatalf("ServeSession pairing: %v", err)
	}
	if core.calls.Load() != 0 {
		t.Fatalf("pairing Session reached core %d times", core.calls.Load())
	}
	select {
	case <-clientSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("pairing Session was not closed after PairingAccepted")
	}
}

func TestPairingAcceptorServesSessionOverControlStream(t *testing.T) {
	identity, _, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
	issued, err := store.IssuePairingClaim(remoteauth.PairingIssueOptions{
		Policy: remoteauth.DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: 24 * time.Hour,
		Routes: []*remoteauthpb.EndpointRouteConfigV1{{SchemaVersion: 1, RouteId: "direct", Enabled: true, Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{SignalingAddresses: []string{"127.0.0.1:4040"}, IceTcpAddresses: []string{"127.0.0.1:4041"}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("endpoint-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
	})
	peerBinding, err := serverSession.PeerBinding()
	if err != nil {
		t.Fatalf("PeerBinding: %v", err)
	}
	authBinding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		t.Fatalf("ChannelBindingFromTransport: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- (PairingAcceptor{Identity: identity, AccessStore: store, Now: fixedSessionNow(now)}).
			ServeSession(ctx, serverSession)
	}()
	control := openSessionModeControl(t, ctx, clientSession)
	carrier, err := remoteauth.NewMessageStreamTransport(control, clientSession.Done())
	if err != nil {
		t.Fatalf("client carrier: %v", err)
	}
	result, err := (remoteauth.ClientPairingHandshake{Now: fixedSessionNow(now)}).Redeem(ctx, carrier, remoteauth.ClientPairingRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		PairingClaimOffer: issued.OfferPayload, Identity: clientIdentity, ChannelBinding: authBinding,
	})
	if err != nil || result.Grant == "" {
		t.Fatalf("pairing over Session result=%#v err=%v", result, err)
	}
	if err := <-done; err != nil {
		t.Fatalf("PairingAcceptor.ServeSession: %v", err)
	}
	select {
	case <-clientSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("pairing acceptor did not close the Session")
	}
}

func TestPairingAcceptorSessionRejectsCapabilityMode(t *testing.T) {
	identity, credential, store, now := sessionFixture(t, remoteauth.DefaultPersistentPolicy())
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
	})
	peerBinding, err := serverSession.PeerBinding()
	if err != nil {
		t.Fatalf("PeerBinding: %v", err)
	}
	authBinding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		t.Fatalf("ChannelBindingFromTransport: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- (PairingAcceptor{Identity: identity, AccessStore: store, Now: fixedSessionNow(now)}).
			ServeSession(ctx, serverSession)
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
	if clientErr == nil || !strings.Contains(clientErr.Error(), "PROTOCOL") {
		t.Fatalf("pairing-only capability error = %v", clientErr)
	}
	if serverErr := <-done; serverErr == nil || !strings.Contains(serverErr.Error(), "pairing-only") {
		t.Fatalf("pairing-only server error = %v", serverErr)
	}
	select {
	case <-clientSession.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("rejected pairing Session was not closed")
	}
}
