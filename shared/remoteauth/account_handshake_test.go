package remoteauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/transport/memory"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type testAccountVerifier struct {
	accountID string
	daemonID  string
	publicKey ed25519.PublicKey
	now       time.Time
}

func (verifier testAccountVerifier) VerifyAccountDeviceAttestation(_ context.Context, attestation *cloudv1.AccountDeviceAttestation, clientKey ed25519.PublicKey) (AccountAttestationClaims, error) {
	if err := VerifyAccountDeviceAttestation(attestation, verifier.publicKey, verifier.accountID, verifier.daemonID, verifier.now); err != nil {
		return AccountAttestationClaims{}, err
	}
	if string(attestation.GetClientPublicKey()) != string(clientKey) {
		return AccountAttestationClaims{}, ErrAccountMismatch
	}
	return AccountAttestationClaims{AccountID: verifier.accountID, DaemonID: verifier.daemonID, ClientPublicKey: clientKey}, nil
}

type accountTestFixture struct {
	now              time.Time
	identity         Identity
	store            *AccessStore
	controllerPublic ed25519.PublicKey
	clientIdentity   ClientAccessIdentity
	signer           ClientAccessSigner
	attestation      *cloudv1.AccountDeviceAttestation
	binding          ChannelBinding
}

func newAccountTestFixture(t *testing.T, label string) accountTestFixture {
	t.Helper()
	now := time.Now().UTC()
	identity, err := NewIdentity(label, ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := LoadAccessStore(t.TempDir(), identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := GenerateClientAccessIdentity(label+"-client", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewPrivateClientAccessSigner(clientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: "account-1", DaemonId: identity.DeviceID, ClientPublicKey: clientIdentity.PublicKey,
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(5 * time.Minute)),
	}
	if err := SignAccountDeviceAttestation(controllerPrivate, "controller-account-key", attestation); err != nil {
		t.Fatal(err)
	}
	binding, err := DTLSChannelBinding("sha-256:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44:44")
	if err != nil {
		t.Fatal(err)
	}
	return accountTestFixture{
		now: now, identity: identity, store: store, controllerPublic: controllerPublic,
		clientIdentity: clientIdentity, signer: signer, attestation: attestation, binding: binding,
	}
}

func (fixture accountTestFixture) verifier() testAccountVerifier {
	return testAccountVerifier{accountID: "account-1", daemonID: fixture.identity.DeviceID, publicKey: fixture.controllerPublic, now: fixture.now}
}

func (fixture accountTestFixture) request(product cloudv1.ClientProduct) ClientAccountRequest {
	return ClientAccountRequest{
		ExpectedDeviceID: fixture.identity.DeviceID, ExpectedDeviceFingerprint: fixture.identity.Fingerprint,
		Attestation: fixture.attestation, ClientLabel: "CLI", Product: product,
		Identity: fixture.clientIdentity, Signer: fixture.signer, ChannelBinding: fixture.binding,
	}
}

func TestAccountOpenIssuesPersistentGrantAndClientVerifiesIt(t *testing.T) {
	fixture := newAccountTestFixture(t, "account-host")
	locator := accountTestEdgeLocator(t)
	locatorPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(locator)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.ConfigureManagedAccountRouteIssuer(func(_ ed25519.PublicKey, product uint32, _, _ time.Time) ([]byte, []byte, error) {
		if product != uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_CLI) {
			return nil, nil, fmt.Errorf("unexpected product %d", product)
		}
		return []byte("signed-cloud-route"), locatorPayload, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.ConfigureAccountRouteProjector(func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
		return []*remoteauthpb.EndpointRouteConfigV1{accountTestDirectRoute()}, nil
	}); err != nil {
		t.Fatal(err)
	}
	clientConn, serverConn := memory.NewPair()
	serverDone := make(chan error, 1)
	go func() {
		_, err := (ServerHandshake{Identity: fixture.identity, AccessStore: fixture.store, Account: fixture.verifier()}).Accept(context.Background(), serverConn, fixture.binding)
		serverDone <- err
	}()
	result, err := (ClientAccountHandshake{Now: func() time.Time { return fixture.now }}).Join(context.Background(), clientConn, fixture.request(cloudv1.ClientProduct_CLIENT_PRODUCT_CLI))
	if err != nil {
		t.Fatal(err)
	}
	if result.Grant == "" || result.GrantID == "" || result.Policy.Mode != GrantModePersistent || result.Policy.Origin != GrantOriginAccountAttested {
		t.Fatalf("account result = %+v", result)
	}
	if !fixture.store.GrantActive(result.GrantID, result.ExpiresAt, fixture.now) {
		t.Fatal("account grant was not persisted")
	}
	if string(result.CloudRouteGrant) != "signed-cloud-route" || !bytes.Equal(result.CloudEdgeLocator, locatorPayload) {
		t.Fatalf("account cloud route material = %q %q", result.CloudRouteGrant, result.CloudEdgeLocator)
	}
	if result.AccountRoute == nil || result.AccountRoute.GetIdentity().GetDeviceId() != fixture.identity.DeviceID ||
		result.AccountRoute.GetIdentity().GetDeviceFingerprint() != fixture.identity.Fingerprint {
		t.Fatalf("account route projection = %+v", result.AccountRoute)
	}
	if len(result.AccountRoute.GetRoutes()) != 2 {
		t.Fatalf("account routes = %+v", result.AccountRoute.GetRoutes())
	}
	if managed := result.AccountRoute.GetRoutes()[0].GetManagedWebrtc(); managed == nil || managed.GetTargetDeviceId() != fixture.identity.DeviceID {
		t.Fatalf("managed account route = %+v", result.AccountRoute.GetRoutes()[0])
	}
	if direct := result.AccountRoute.GetRoutes()[1].GetDirectWebrtcTcp(); direct == nil {
		t.Fatalf("direct account route = %+v", result.AccountRoute.GetRoutes()[1])
	}
	if _, err := decodeAccountEdgeLocator(result.CloudEdgeLocator); err != nil {
		t.Fatalf("returned Edge locator = %v", err)
	}
	if !bytes.Equal(result.DevicePublicKey, fixture.identity.PublicKey) {
		t.Fatalf("returned DeviceHello public key = %x", result.DevicePublicKey)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
	record := fixture.store.grants[result.GrantID]
	if len(record.AccountRoute) == 0 || len(record.CloudRouteGrant) == 0 || len(record.CloudEdgeLocator) == 0 {
		t.Fatalf("persisted route material = %+v", record)
	}
}

func TestAccountOpenWithoutRouteMaterialStillIssuesGrant(t *testing.T) {
	fixture := newAccountTestFixture(t, "account-host-local-only")
	clientConn, serverConn := memory.NewPair()
	serverDone := make(chan error, 1)
	go func() {
		_, err := (ServerHandshake{Identity: fixture.identity, AccessStore: fixture.store, Account: fixture.verifier()}).Accept(context.Background(), serverConn, fixture.binding)
		serverDone <- err
	}()
	result, err := (ClientAccountHandshake{Now: func() time.Time { return fixture.now }}).Join(context.Background(), clientConn, fixture.request(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI))
	if err != nil {
		t.Fatal(err)
	}
	if result.Grant == "" || !fixture.store.GrantActive(result.GrantID, result.ExpiresAt, fixture.now) {
		t.Fatalf("local account grant = %+v", result)
	}
	if len(result.CloudRouteGrant) != 0 || len(result.CloudEdgeLocator) != 0 || result.AccountRoute != nil {
		t.Fatalf("unexpected route material = %+v", result)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}

func TestAccountOpenRejectsTamperedAttestation(t *testing.T) {
	fixture := newAccountTestFixture(t, "account-host-2")
	fixture.attestation.AccountId = "account-other"
	clientConn, serverConn := memory.NewPair()
	go func() {
		_, _ = (ServerHandshake{Identity: fixture.identity, AccessStore: fixture.store, Account: fixture.verifier()}).Accept(context.Background(), serverConn, fixture.binding)
	}()
	_, err := (ClientAccountHandshake{Now: func() time.Time { return fixture.now }}).Join(context.Background(), clientConn, fixture.request(cloudv1.ClientProduct_CLIENT_PRODUCT_CLI))
	if err == nil || HandshakeCodeOf(err) != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID {
		t.Fatalf("tampered account error = %v", err)
	}
}

func TestAccountOpenRejectsInvalidProduct(t *testing.T) {
	fixture := newAccountTestFixture(t, "account-host-product")
	for _, product := range []cloudv1.ClientProduct{cloudv1.ClientProduct_CLIENT_PRODUCT_UNSPECIFIED, cloudv1.ClientProduct(99)} {
		clientConn, serverConn := memory.NewPair()
		_, err := (ClientAccountHandshake{Now: func() time.Time { return fixture.now }}).Join(context.Background(), clientConn, fixture.request(product))
		_ = serverConn.Close()
		if HandshakeCodeOf(err) != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL {
			t.Fatalf("product %d error = %v", product, err)
		}
	}
}

func TestServerAccountOpenRejectsInvalidProduct(t *testing.T) {
	fixture := newAccountTestFixture(t, "account-host-server-product")
	clientConn, serverConn := memory.NewPair()
	serverDone := make(chan error, 1)
	go func() {
		_, err := (ServerHandshake{Identity: fixture.identity, AccessStore: fixture.store, Account: fixture.verifier()}).Accept(context.Background(), serverConn, fixture.binding)
		serverDone <- err
	}()
	hello, err := receiveAuthEnvelope(context.Background(), clientConn)
	if err != nil {
		t.Fatal(err)
	}
	attestationPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(fixture.attestation)
	if err != nil {
		t.Fatal(err)
	}
	clientNonce := bytes.Repeat([]byte{0x91}, authNonceBytes)
	proof, err := SignClientProof(fixture.clientIdentity, remoteauthpb.AuthOpenKind_AUTH_OPEN_KIND_ACCOUNT,
		attestationPayload, hello.GetAuthSessionId(), hello.GetDeviceHello().GetServerNonce(), clientNonce, fixture.binding)
	if err != nil {
		t.Fatal(err)
	}
	if err := sendAuthEnvelope(context.Background(), clientConn, &remoteauthpb.AuthEnvelope{
		Protocol: AuthProtocol, Version: AuthVersion, AuthSessionId: hello.GetAuthSessionId(),
		Payload: &remoteauthpb.AuthEnvelope_AccountOpen{AccountOpen: &remoteauthpb.AccountOpen{
			Attestation: attestationPayload, ClientPublicKey: fixture.clientIdentity.PublicKey, ClientLabel: "CLI",
			ClientNonce: clientNonce, Proof: proof, ClientProduct: 0,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	rejected, err := receiveAuthEnvelope(context.Background(), clientConn)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.GetCapabilityRejected().GetCode() != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL {
		t.Fatalf("invalid product rejection = %+v", rejected)
	}
	if serverErr := <-serverDone; HandshakeCodeOf(serverErr) != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL {
		t.Fatalf("invalid product server error = %v", serverErr)
	}
}

func TestAccountRouteMaterialRejectsPartialOrForeignProjection(t *testing.T) {
	fixture := newAccountTestFixture(t, "account-host-route-validation")
	locator := accountTestEdgeLocator(t)
	locatorPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(locator)
	if err != nil {
		t.Fatal(err)
	}
	validProjection := func() *remoteauthpb.AccountRouteProjection {
		return &remoteauthpb.AccountRouteProjection{
			Identity: &remoteauthpb.EndpointDaemonIdentity{
				DeviceId: fixture.identity.DeviceID, DevicePublicKey: fixture.identity.PublicKey, DeviceFingerprint: fixture.identity.Fingerprint,
			},
			SuggestedLabel: "CLI",
			Routes:         []*remoteauthpb.EndpointRouteConfigV1{accountTestDirectRoute()},
		}
	}
	tests := []struct {
		name     string
		accepted *remoteauthpb.CapabilityAccepted
	}{
		{name: "grant without locator", accepted: &remoteauthpb.CapabilityAccepted{CloudRouteGrant: []byte("grant")}},
		{name: "locator without grant", accepted: &remoteauthpb.CapabilityAccepted{CloudEdgeLocator: locatorPayload}},
		{name: "invalid CA", accepted: &remoteauthpb.CapabilityAccepted{
			CloudRouteGrant: []byte("grant"), CloudEdgeLocator: mustMarshal(t, &cloudv1.EdgeLocator{EdgeId: "edge", PublicEndpoint: "edge:1", ServerName: "edge", CaCertificatePem: []byte("ca")}),
		}},
		{name: "foreign daemon identity", accepted: &remoteauthpb.CapabilityAccepted{
			CloudRouteGrant: []byte("grant"), CloudEdgeLocator: locatorPayload,
			AccountRoute: &remoteauthpb.AccountRouteProjection{Identity: &remoteauthpb.EndpointDaemonIdentity{DeviceId: "another-daemon", DeviceFingerprint: fixture.identity.Fingerprint}},
		}},
		{name: "foreign managed target", accepted: &remoteauthpb.CapabilityAccepted{
			CloudRouteGrant: []byte("grant"), CloudEdgeLocator: locatorPayload,
			AccountRoute: func() *remoteauthpb.AccountRouteProjection {
				projection := validProjection()
				projection.Routes = []*remoteauthpb.EndpointRouteConfigV1{{
					SchemaVersion: 1, RouteId: "cloud", Enabled: true,
					Route: &remoteauthpb.EndpointRouteConfigV1_ManagedWebrtc{ManagedWebrtc: &remoteauthpb.ManagedWebRTCRouteConfig{TargetDeviceId: "another-daemon"}},
				}}
				return projection
			}(),
		}},
		{name: "managed route without Cloud material", accepted: &remoteauthpb.CapabilityAccepted{
			AccountRoute: func() *remoteauthpb.AccountRouteProjection {
				projection := validProjection()
				projection.Routes = []*remoteauthpb.EndpointRouteConfigV1{managedAccountRoute(fixture.identity.DeviceID)}
				return projection
			}(),
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := validateClientAccountRouteMaterial(test.accepted, fixture.identity.DeviceID, fixture.identity.Fingerprint, fixture.identity.PublicKey); err == nil {
				t.Fatal("invalid account route material was accepted")
			}
		})
	}
	valid := &remoteauthpb.CapabilityAccepted{CloudRouteGrant: []byte("grant"), CloudEdgeLocator: locatorPayload, AccountRoute: validProjection()}
	if _, projection, err := validateClientAccountRouteMaterial(valid, fixture.identity.DeviceID, fixture.identity.Fingerprint, fixture.identity.PublicKey); err != nil || projection == nil {
		t.Fatalf("valid account route material = %+v err=%v", projection, err)
	}
}

func accountTestEdgeLocator(t *testing.T) *cloudv1.EdgeLocator {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "account-test-edge-ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, privateKey.Public(), privateKey)
	if err != nil {
		t.Fatal(err)
	}
	return &cloudv1.EdgeLocator{
		EdgeId: "edge-account-test", PublicEndpoint: "edge.example:41102", ServerName: "edge.example",
		CaCertificatePem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
	}
}

func accountTestDirectRoute() *remoteauthpb.EndpointRouteConfigV1 {
	return &remoteauthpb.EndpointRouteConfigV1{
		SchemaVersion: 1, RouteId: "direct", Enabled: true, Source: remoteauthpb.EndpointSource_ENDPOINT_SOURCE_LAN,
		Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{
			SignalingAddresses: []string{"192.0.2.10:41120"}, IceTcpAddresses: []string{"192.0.2.10:41120"},
			AdvertisedAddresses: []string{"192.0.2.10:41120"},
		}},
	}
}

func mustMarshal(t *testing.T, message proto.Message) []byte {
	t.Helper()
	payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
