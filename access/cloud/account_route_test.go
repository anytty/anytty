package cloud

import (
	"bytes"
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/anytty/anytty/access/transport/ticket"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
)

func TestAccountCloudRouteGrantDoesNotRequireActiveEdge(t *testing.T) {
	identity, err := remoteauth.NewIdentity("daemon-account-route", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x31}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	locator := &cloudv1.EdgeLocator{EdgeId: "edge-account-route", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca")}
	locatorPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(locator)
	if err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{
		config: Config{Identity: identity},
		record: EnrollmentRecord{DaemonID: "daemon-account-route", EdgeLocator: locatorPayload},
	}
	if runtime.cloudActive() {
		t.Fatal("test runtime unexpectedly reported an active Edge")
	}
	issuedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	clientPublicKey := bytes.Repeat([]byte{0x32}, ed25519.PublicKeySize)
	grantPayload, returnedLocator, err := runtime.issueAccountCloudRouteGrant(clientPublicKey, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_CLI), issuedAt, issuedAt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(returnedLocator, locatorPayload) {
		t.Fatal("account CloudRouteGrant returned a different Edge locator")
	}
	envelope := &cloudv1.SignedEnvelope{}
	if err := proto.Unmarshal(grantPayload, envelope); err != nil {
		t.Fatal(err)
	}
	claims, err := ticket.VerifyCloudRouteGrant(envelope, identity.PublicKey, "daemon-account-route", issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	if claims.GetProduct() != cloudv1.ClientProduct_CLIENT_PRODUCT_UNSPECIFIED {
		t.Fatalf("CLI account route grant product = %v, want unspecified wildcard", claims.GetProduct())
	}
	if !bytes.Equal(claims.GetClientPublicKey(), clientPublicKey) {
		t.Fatal("account CloudRouteGrant targeted another client key")
	}
	androidPayload, _, err := runtime.issueAccountCloudRouteGrant(clientPublicKey, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID), issuedAt, issuedAt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	androidEnvelope := &cloudv1.SignedEnvelope{}
	if err := proto.Unmarshal(androidPayload, androidEnvelope); err != nil {
		t.Fatal(err)
	}
	androidClaims, err := ticket.VerifyCloudRouteGrant(androidEnvelope, identity.PublicKey, "daemon-account-route", issuedAt)
	if err != nil || androidClaims.GetProduct() != cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID {
		t.Fatalf("Android account route product = %v err=%v", androidClaims.GetProduct(), err)
	}
}

func TestAccountCloudRouteIssuerPlugsIntoAccessStoreWithoutActiveEdge(t *testing.T) {
	identity, err := remoteauth.NewIdentity("daemon-account-store", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x37}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	locatorPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.EdgeLocator{
		EdgeId: "edge-account-store", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca"),
	})
	if err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{
		config: Config{Identity: identity},
		record: EnrollmentRecord{DaemonID: "daemon-account-store", EdgeLocator: locatorPayload},
	}
	if err := store.ConfigureManagedAccountRouteIssuer(runtime.issueAccountCloudRouteGrant); err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("account-store-client", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI",
		remoteauth.AccessPolicy{Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginAccountAttested},
		time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now)
	if err != nil {
		t.Fatal(err)
	}
	if !store.GrantActive(result.GrantID, result.ExpiresAt, now) || len(result.CloudRouteGrant) == 0 || !bytes.Equal(result.CloudEdgeLocator, locatorPayload) {
		t.Fatalf("account store result = %+v", result)
	}
	if result.AccountRoute == nil || len(result.AccountRoute.GetRoutes()) != 1 {
		t.Fatalf("account route projection = %+v", result.AccountRoute)
	}
	if managed := result.AccountRoute.GetRoutes()[0].GetManagedWebrtc(); managed == nil || managed.GetTargetDeviceId() != identity.DeviceID {
		t.Fatalf("managed account route = %+v", result.AccountRoute.GetRoutes()[0])
	}
}

func TestAccountCloudRouteGrantRejectsInvalidProductOrLocator(t *testing.T) {
	identity, err := remoteauth.NewIdentity("daemon-account-route-invalid", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x33}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	validLocator, err := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.EdgeLocator{
		EdgeId: "edge-account-route-invalid", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca"),
	})
	if err != nil {
		t.Fatal(err)
	}
	clientPublicKey := bytes.Repeat([]byte{0x34}, ed25519.PublicKeySize)
	issuedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		record  EnrollmentRecord
		product uint32
	}{
		{name: "unspecified product", record: EnrollmentRecord{DaemonID: "daemon-account-route-invalid", EdgeLocator: validLocator}, product: 0},
		{name: "unknown product", record: EnrollmentRecord{DaemonID: "daemon-account-route-invalid", EdgeLocator: validLocator}, product: 99},
		{name: "missing daemon", record: EnrollmentRecord{EdgeLocator: validLocator}, product: uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI)},
		{name: "missing locator", record: EnrollmentRecord{DaemonID: "daemon-account-route-invalid"}, product: uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI)},
		{name: "incomplete locator", record: EnrollmentRecord{DaemonID: "daemon-account-route-invalid", EdgeLocator: mustMarshalCloud(t, &cloudv1.EdgeLocator{EdgeId: "edge"})}, product: uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runtime := &Runtime{config: Config{Identity: identity}, record: test.record}
			if _, _, err := runtime.issueAccountCloudRouteGrant(clientPublicKey, test.product, issuedAt, issuedAt.Add(time.Hour)); err == nil {
				t.Fatal("invalid account route input was accepted")
			}
		})
	}
}

func TestPairingCloudRouteGrantStillRequiresActiveEdge(t *testing.T) {
	identity, err := remoteauth.NewIdentity("daemon-pairing-route-gate", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x35}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	locatorPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.EdgeLocator{
		EdgeId: "edge-pairing-route-gate", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca"),
	})
	if err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{
		config: Config{Identity: identity},
		record: EnrollmentRecord{DaemonID: "daemon-pairing-route-gate", EdgeLocator: locatorPayload},
		daemonState: &cloudv1.DaemonStateRecord{
			DaemonId: "daemon-pairing-route-gate", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1,
		},
		cloudSessions: make(map[string]*cloudSession),
	}
	clientPublicKey := bytes.Repeat([]byte{0x36}, ed25519.PublicKeySize)
	issuedAt := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if _, _, err := runtime.issueCloudRouteGrant(clientPublicKey, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), issuedAt, issuedAt.Add(time.Hour)); err == nil {
		t.Fatal("pairing CloudRouteGrant was issued without an active Edge")
	}
	runtime.markAgentReady("connection")
	runtime.markLifecycleAcknowledged("connection", 1)
	if _, _, err := runtime.issueCloudRouteGrant(clientPublicKey, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), issuedAt, issuedAt.Add(time.Hour)); err != nil {
		t.Fatalf("pairing CloudRouteGrant with active Edge = %v", err)
	}
}

func mustMarshalCloud(t *testing.T, message proto.Message) []byte {
	t.Helper()
	payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
