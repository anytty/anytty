package accountpairing

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cloudadapter "github.com/anytty/anytty/access/engine/adapter/cloud"
	"github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/access/engine/port"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/access/transport/ticket"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestPairPersistsAccountGrantCloudMaterialRoutesAndEndpoint(t *testing.T) {
	fixture := newPairFixture(t)
	result, err := Pair(context.Background(), fixture.options())
	if err != nil {
		t.Fatal(err)
	}
	if result.Endpoint.DaemonIdentity != fixture.identity || result.Endpoint.ID != endpoint.EndpointID(fixture.daemonID) {
		t.Fatalf("paired endpoint = %+v", result.Endpoint)
	}
	if len(result.Endpoint.Routes) == 0 {
		t.Fatal("paired endpoint has no routes")
	}
	for _, route := range result.Endpoint.Routes {
		if route.CredentialRef == "" {
			t.Fatalf("route %q has no credential ref", route.ID)
		}
	}
	if len(result.Credential.CloudRouteGrant) == 0 || len(result.Credential.CloudEdgeLocator) == 0 || len(result.Credential.AccountRoute) == 0 {
		t.Fatalf("credential route material = %+v", result.Credential)
	}
	if claims, err := ticket.VerifyCloudRouteGrant(
		mustEnvelope(t, result.Credential.CloudRouteGrant), fixture.daemonPublicKey, fixture.daemonID, fixture.now,
	); err != nil || claims.GetClientPublicKey() == nil {
		t.Fatalf("stored CloudRouteGrant = %+v err=%v", claims, err)
	}
	loaded, err := endpoint.Load(fixture.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	stored, ok := loaded.Endpoints[endpoint.EndpointID(fixture.daemonID)]
	if !ok || stored.DaemonIdentity != fixture.identity {
		t.Fatalf("registry endpoint = %+v", stored)
	}
}

func TestPairSecondCallDoesNotRequestAnotherAttestation(t *testing.T) {
	fixture := newPairFixture(t)
	first, err := Pair(context.Background(), fixture.options())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Pair(context.Background(), fixture.options())
	if err != nil {
		t.Fatal(err)
	}
	if fixture.attestationCalls.Load() != 1 || fixture.bootstrapCalls.Load() != 1 {
		t.Fatalf("attestation calls=%d bootstrap calls=%d", fixture.attestationCalls.Load(), fixture.bootstrapCalls.Load())
	}
	if first.Credential.Identity.Fingerprint != second.Credential.Identity.Fingerprint || second.Endpoint.ID != first.Endpoint.ID {
		t.Fatalf("second pair changed identity: first=%+v second=%+v", first.Endpoint, second.Endpoint)
	}
}

func TestPairRegistryFailureThenRetryReusesCredential(t *testing.T) {
	fixture := newPairFixture(t)
	realUpdate := endpoint.UpdateContext
	updateCalls := 0
	fixture.optionsUpdateRegistry = func(ctx context.Context, path string, create bool, mutate func(endpoint.Registry) (endpoint.Registry, error)) (endpoint.Registry, error) {
		updateCalls++
		if updateCalls == 1 {
			_, err := realUpdate(ctx, path, create, func(registry endpoint.Registry) (endpoint.Registry, error) {
				if _, err := mutate(registry); err != nil {
					return endpoint.Registry{}, err
				}
				return endpoint.Registry{}, errors.New("simulated registry commit failure")
			})
			return endpoint.Registry{}, err
		}
		return realUpdate(ctx, path, create, mutate)
	}
	if _, err := Pair(context.Background(), fixture.options()); err == nil {
		t.Fatal("first pair unexpectedly succeeded")
	}
	if fixture.attestationCalls.Load() != 1 || fixture.bootstrapCalls.Load() != 1 {
		t.Fatalf("first pair calls attestation=%d bootstrap=%d", fixture.attestationCalls.Load(), fixture.bootstrapCalls.Load())
	}
	result, err := Pair(context.Background(), fixture.options())
	if err != nil {
		t.Fatal(err)
	}
	if fixture.attestationCalls.Load() != 1 || fixture.bootstrapCalls.Load() != 1 {
		t.Fatalf("retry requested attestation again: attestation=%d bootstrap=%d", fixture.attestationCalls.Load(), fixture.bootstrapCalls.Load())
	}
	if result.Endpoint.DaemonIdentity != fixture.identity {
		t.Fatalf("retry endpoint = %+v", result.Endpoint)
	}
}

func TestPairRejectsInvalidAttestationBeforeSave(t *testing.T) {
	tests := []struct {
		name  string
		build func(t *testing.T, fixture *pairFixture) *cloudv1.AccountDeviceAttestation
	}{
		{name: "wrong account", build: func(t *testing.T, fixture *pairFixture) *cloudv1.AccountDeviceAttestation {
			return fixture.attestation("account-other", fixture.daemonID, fixture.now, fixture.now.Add(5*time.Minute))
		}},
		{name: "wrong daemon", build: func(t *testing.T, fixture *pairFixture) *cloudv1.AccountDeviceAttestation {
			return fixture.attestation(fixture.accountID, "daemon-other", fixture.now, fixture.now.Add(5*time.Minute))
		}},
		{name: "expired", build: func(t *testing.T, fixture *pairFixture) *cloudv1.AccountDeviceAttestation {
			return fixture.attestation(fixture.accountID, fixture.daemonID, fixture.now.Add(-10*time.Minute), fixture.now.Add(-5*time.Minute))
		}},
		{name: "tampered signature", build: func(t *testing.T, fixture *pairFixture) *cloudv1.AccountDeviceAttestation {
			attestation := fixture.attestation(fixture.accountID, fixture.daemonID, fixture.now, fixture.now.Add(5*time.Minute))
			attestation.Signature[0] ^= 0xff
			return attestation
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newPairFixture(t)
			attestation := test.build(t, fixture)
			fixture.requestAttestation = func(context.Context, string, string, ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
				return attestation, nil
			}
			if _, err := Pair(context.Background(), fixture.options()); err == nil {
				t.Fatal("invalid attestation was accepted")
			}
			if _, err := os.Stat(fixture.registryPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("registry was written after invalid attestation: %v", err)
			}
		})
	}
}

func TestPairRejectsCloudRouteGrantMismatch(t *testing.T) {
	tests := []struct {
		name  string
		build func(t *testing.T, fixture *pairFixture, base remoteauth.ClientAccountResult) remoteauth.ClientAccountResult
	}{
		{name: "wrong signer", build: func(t *testing.T, fixture *pairFixture, base remoteauth.ClientAccountResult) remoteauth.ClientAccountResult {
			_, otherKey, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			base.CloudRouteGrant = fixture.cloudRouteGrantWithClient(t, otherKey, fixture.daemonID, fixture.grantClientKey, cloudv1.ClientProduct_CLIENT_PRODUCT_TUI, fixture.now.Add(-time.Minute), fixture.now.Add(time.Hour))
			return base
		}},
		{name: "wrong client key", build: func(t *testing.T, fixture *pairFixture, base remoteauth.ClientAccountResult) remoteauth.ClientAccountResult {
			otherKey, _, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			base.CloudRouteGrant = fixture.cloudRouteGrantWithClient(t, fixture.daemonPrivateKey, fixture.daemonID, otherKey, cloudv1.ClientProduct_CLIENT_PRODUCT_TUI, fixture.now.Add(-time.Minute), fixture.now.Add(time.Hour))
			return base
		}},
		{name: "wrong product", build: func(t *testing.T, fixture *pairFixture, base remoteauth.ClientAccountResult) remoteauth.ClientAccountResult {
			base.CloudRouteGrant = fixture.cloudRouteGrantWithClient(t, fixture.daemonPrivateKey, fixture.daemonID, fixture.grantClientKey, cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID, fixture.now.Add(-time.Minute), fixture.now.Add(time.Hour))
			return base
		}},
		{name: "expired", build: func(t *testing.T, fixture *pairFixture, base remoteauth.ClientAccountResult) remoteauth.ClientAccountResult {
			base.CloudRouteGrant = fixture.cloudRouteGrantWithClient(t, fixture.daemonPrivateKey, fixture.daemonID, fixture.grantClientKey, cloudv1.ClientProduct_CLIENT_PRODUCT_TUI, fixture.now.Add(-2*time.Hour), fixture.now.Add(-time.Hour))
			return base
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newPairFixture(t)
			fixture.bootstrapOverride = func(ctx context.Context, peers cloudadapter.PeerFactory, cloud *cloudclient.Client, request cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
				base := fixture.validResult(t, request, true)
				return test.build(t, fixture, base), nil
			}
			if _, err := Pair(context.Background(), fixture.options()); err == nil {
				t.Fatal("invalid CloudRouteGrant was accepted")
			}
			if _, err := os.Stat(fixture.registryPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("registry was written after invalid CloudRouteGrant: %v", err)
			}
		})
	}
}

func TestPairQuotaLimitedDirectOnlyStillSavesLocalGrantAndRoute(t *testing.T) {
	fixture := newPairFixture(t)
	fixture.bootstrapOverride = func(_ context.Context, _ cloudadapter.PeerFactory, _ *cloudclient.Client, request cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
		return fixture.validResult(t, request, false), nil
	}
	result, err := Pair(context.Background(), fixture.options())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Credential.CloudRouteGrant) != 0 || len(result.Credential.CloudEdgeLocator) != 0 {
		t.Fatalf("quota-limited pair invented Cloud material: %+v", result.Credential)
	}
	if !result.Credential.Ready() {
		t.Fatal("quota-limited pair did not save the local grant")
	}
	direct, ok := result.Endpoint.Routes["direct"]
	if !ok || direct.Kind != endpoint.RouteDirectWebRTCTCP || direct.CredentialRef == "" {
		t.Fatalf("quota-limited endpoint routes = %+v", result.Endpoint.Routes)
	}
	if !result.Endpoint.Enabled {
		t.Fatal("quota-limited pair disabled the endpoint")
	}
}

func TestPairRejectsEndpointIdentityConflictBeforeAttestation(t *testing.T) {
	fixture := newPairFixture(t)
	otherIdentity := endpoint.DaemonIdentity{DeviceID: "device-other", DeviceFingerprint: "ed25519-sha256:other"}
	conflict := endpoint.NewManagedEndpoint(endpoint.EndpointID(fixture.daemonID), "other", otherIdentity, otherIdentity.DeviceID, "managed-other", endpoint.RelayAuto, endpoint.ConnectOnDemand)
	if err := endpoint.Save(fixture.registryPath, endpoint.Registry{Version: endpoint.RegistryVersion, Default: conflict.ID, Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{conflict.ID: conflict}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Pair(context.Background(), fixture.options()); err == nil {
		t.Fatal("endpoint identity conflict was accepted")
	}
	if fixture.attestationCalls.Load() != 0 || fixture.bootstrapCalls.Load() != 0 {
		t.Fatalf("conflict contacted Cloud: attestation=%d bootstrap=%d", fixture.attestationCalls.Load(), fixture.bootstrapCalls.Load())
	}
}

func TestPairRejectsInactiveDaemonWithoutTouchingLocalState(t *testing.T) {
	for _, state := range []cloudv1.DaemonState{cloudv1.DaemonState_DAEMON_STATE_BLOCKED, cloudv1.DaemonState_DAEMON_STATE_DELETED} {
		fixture := newPairFixture(t)
		fixture.managed.Daemon.State = state
		local := endpoint.NewLocalEndpoint("local", "local", "auto", endpoint.ConnectAuto)
		if err := endpoint.Save(fixture.registryPath, endpoint.Registry{Version: endpoint.RegistryVersion, Default: local.ID, Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{local.ID: local}}); err != nil {
			t.Fatal(err)
		}
		if _, err := Pair(context.Background(), fixture.options()); !errors.Is(err, ErrDaemonUnavailable) {
			t.Fatalf("state %s error = %v", state, err)
		}
		if fixture.attestationCalls.Load() != 0 || fixture.bootstrapCalls.Load() != 0 {
			t.Fatalf("state %s contacted Cloud", state)
		}
		registry, err := endpoint.Load(fixture.registryPath)
		if err != nil || len(registry.Endpoints) != 1 || !registry.Endpoints["local"].Enabled {
			t.Fatalf("state %s changed local registry: %+v err=%v", state, registry, err)
		}
	}
}

func TestPairWithoutEdgeLocatorDoesNotTouchExistingRoutes(t *testing.T) {
	fixture := newPairFixture(t)
	local := endpoint.NewLocalEndpoint("local", "local", "auto", endpoint.ConnectAuto)
	if err := endpoint.Save(fixture.registryPath, endpoint.Registry{Version: endpoint.RegistryVersion, Default: local.ID, Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{local.ID: local}}); err != nil {
		t.Fatal(err)
	}
	fixture.managed.Runtime = &cloudv1.DaemonRuntimeProjection{Online: false}
	fixture.managed.EdgeLocator = nil
	if _, err := Pair(context.Background(), fixture.options()); !errors.Is(err, ErrCloudRouteUnavailable) {
		t.Fatalf("offline daemon error = %v", err)
	}
	if fixture.attestationCalls.Load() != 0 {
		t.Fatal("offline daemon requested an attestation")
	}
	registry, err := endpoint.Load(fixture.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Endpoints["local"]; !ok || !registry.Endpoints["local"].Enabled {
		t.Fatalf("local endpoint changed: %+v", registry.Endpoints["local"])
	}
}

func TestPairNetworkSetupDoesNotHoldRegistryTransaction(t *testing.T) {
	fixture := newPairFixture(t)
	started := make(chan struct{})
	release := make(chan struct{})
	fixture.bootstrapOverride = func(_ context.Context, _ cloudadapter.PeerFactory, _ *cloudclient.Client, request cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
		close(started)
		<-release
		return fixture.validResult(t, request, true), nil
	}
	type pairResult struct {
		result Result
		err    error
	}
	pairDone := make(chan pairResult, 1)
	go func() {
		result, err := Pair(context.Background(), fixture.options())
		pairDone <- pairResult{result: result, err: err}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("account bootstrap did not start")
	}

	writerDone := make(chan error, 1)
	go func() {
		_, err := endpoint.UpdateContext(context.Background(), fixture.registryPath, true, func(registry endpoint.Registry) (endpoint.Registry, error) {
			if registry.Endpoints == nil {
				registry.Endpoints = make(map[endpoint.EndpointID]endpoint.Endpoint)
			}
			local := endpoint.NewLocalEndpoint("local", "local", "auto", endpoint.ConnectAuto)
			registry.Endpoints[local.ID] = local
			registry.Default = local.ID
			return registry, nil
		})
		writerDone <- err
	}()
	select {
	case err := <-writerDone:
		if err != nil {
			t.Fatalf("concurrent registry writer failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("registry writer was blocked by pairing network setup")
	}

	close(release)
	select {
	case result := <-pairDone:
		if result.err != nil {
			t.Fatalf("pair after concurrent writer failed: %v", result.err)
		}
		if result.result.Endpoint.ID != endpoint.EndpointID(fixture.daemonID) {
			t.Fatalf("paired endpoint = %+v", result.result.Endpoint)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pairing did not finish after bootstrap released")
	}
	loaded, err := endpoint.Load(fixture.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.Endpoints["local"]; !ok {
		t.Fatalf("concurrent writer endpoint was lost: %+v", loaded.Endpoints)
	}
	if _, ok := loaded.Endpoints[endpoint.EndpointID(fixture.daemonID)]; !ok {
		t.Fatalf("paired endpoint was not committed: %+v", loaded.Endpoints)
	}
}

func TestPairConcurrentIdentityConflictIsDeterministic(t *testing.T) {
	fixture := newPairFixture(t)
	started := make(chan struct{})
	release := make(chan struct{})
	fixture.bootstrapOverride = func(_ context.Context, _ cloudadapter.PeerFactory, _ *cloudclient.Client, request cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
		close(started)
		<-release
		return fixture.validResult(t, request, true), nil
	}
	pairDone := make(chan error, 1)
	go func() {
		_, err := Pair(context.Background(), fixture.options())
		pairDone <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("account bootstrap did not start")
	}
	otherIdentity := endpoint.DaemonIdentity{DeviceID: "device-other", DeviceFingerprint: "ed25519-sha256:other"}
	if err := endpoint.Save(fixture.registryPath, endpoint.Registry{
		Version: endpoint.RegistryVersion,
		Default: endpoint.EndpointID(fixture.daemonID),
		Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{
			endpoint.EndpointID(fixture.daemonID): endpoint.NewManagedEndpoint(
				endpoint.EndpointID(fixture.daemonID), "other", otherIdentity, otherIdentity.DeviceID,
				"managed-other", endpoint.RelayAuto, endpoint.ConnectOnDemand,
			),
		},
	}); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case err := <-pairDone:
		if err == nil || !strings.Contains(err.Error(), "pinned to a different pool identity") {
			t.Fatalf("concurrent conflict error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pairing deadlocked on concurrent identity conflict")
	}
}

func TestAccountBootstrapRequestHasNoAccountTokenFields(t *testing.T) {
	typ := reflect.TypeOf(cloudadapter.AccountBootstrapRequest{})
	for index := 0; index < typ.NumField(); index++ {
		name := strings.ToLower(typ.Field(index).Name)
		if strings.Contains(name, "token") || strings.Contains(name, "jwt") || strings.Contains(name, "refresh") {
			t.Fatalf("bootstrap request exposes forbidden field %q", typ.Field(index).Name)
		}
	}
	if reflect.TypeOf(cloudadapter.AccountBootstrapRequest{}).NumField() == 0 {
		t.Fatal("bootstrap request is empty")
	}
}

type pairFixture struct {
	t                *testing.T
	now              time.Time
	accountID        string
	daemonID         string
	identity         endpoint.DaemonIdentity
	daemonPublicKey  ed25519.PublicKey
	daemonPrivateKey ed25519.PrivateKey
	controllerPublic ed25519.PublicKey
	controllerKey    ed25519.PrivateKey
	controllerKeyID  string
	managed          *cloudv1.ManagedDaemon
	locator          *cloudv1.EdgeLocator
	credentials      *remoteauth.CredentialStore
	registryPath     string
	accessToken      string

	requestAttestation    RequestAttestationFunc
	bootstrapOverride     BootstrapFunc
	attestationCalls      atomic.Int32
	bootstrapCalls        atomic.Int32
	attestationClientKey  ed25519.PublicKey
	grantClientKey        ed25519.PublicKey
	optionsUpdateRegistry UpdateRegistryFunc
}

func newPairFixture(t *testing.T) *pairFixture {
	t.Helper()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	daemonIdentity, err := remoteauth.NewIdentity("account-pair-daemon", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x21}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const accountID, daemonID = "account-pair", "daemon-pair"
	fixture := &pairFixture{
		t: t, now: now, accountID: accountID, daemonID: daemonID,
		identity:         endpoint.DaemonIdentity{DeviceID: daemonIdentity.DeviceID, DeviceFingerprint: daemonIdentity.Fingerprint},
		daemonPublicKey:  append(ed25519.PublicKey(nil), daemonIdentity.PublicKey...),
		daemonPrivateKey: daemonIdentity.PrivateKey, controllerPublic: controllerPublic, controllerKey: controllerPrivate, controllerKeyID: "controller-account-key",
		locator:      &cloudv1.EdgeLocator{EdgeId: "edge-pair", Name: "Edge", Region: "test", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("test-ca")},
		credentials:  remoteauth.NewCredentialStore(t.TempDir()),
		registryPath: filepath.Join(t.TempDir(), "endpoints.yaml"),
		accessToken:  "access-token-must-not-leave-controller",
	}
	fixture.managed = &cloudv1.ManagedDaemon{
		Daemon: &cloudv1.DaemonRecord{
			DaemonId: daemonID, AccountId: accountID, DisplayName: "Account Pair", DeviceId: daemonIdentity.DeviceID,
			DeviceFingerprint: daemonIdentity.Fingerprint, State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
		},
		Runtime:     &cloudv1.DaemonRuntimeProjection{Online: true, EdgeId: fixture.locator.GetEdgeId()},
		EdgeLocator: proto.Clone(fixture.locator).(*cloudv1.EdgeLocator),
	}
	fixture.requestAttestation = func(_ context.Context, token, requestedDaemon string, clientPublicKey ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
		if token != fixture.accessToken || requestedDaemon != daemonID {
			return nil, errors.New("unexpected attestation request")
		}
		return fixture.attestationFor(clientPublicKey), nil
	}
	return fixture
}

func (fixture *pairFixture) options() Options {
	options := Options{
		AccessToken: fixture.accessToken, DaemonID: fixture.daemonID, Product: cloudv1.ClientProduct_CLIENT_PRODUCT_TUI,
		Credentials: fixture.credentials, RegistryPath: fixture.registryPath, Now: func() time.Time { return fixture.now },
		ListDaemons: func(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
			return &cloudv1.ListDaemonsResponse{Daemons: []*cloudv1.ManagedDaemon{fixture.managed}}, nil
		},
		RequestAttestation: func(ctx context.Context, token, daemonID string, publicKey ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
			fixture.attestationCalls.Add(1)
			return fixture.requestAttestation(ctx, token, daemonID, publicKey)
		},
		Bootstrap: func(ctx context.Context, peers cloudadapter.PeerFactory, cloud *cloudclient.Client, request cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
			fixture.bootstrapCalls.Add(1)
			if err := remoteauth.VerifyAccountDeviceAttestation(request.Attestation, fixture.controllerPublic, fixture.accountID, fixture.daemonID, fixture.now); err != nil {
				return remoteauth.ClientAccountResult{}, err
			}
			if fixture.bootstrapOverride != nil {
				return fixture.bootstrapOverride(ctx, peers, cloud, request)
			}
			return fixture.validResult(fixture.t, request, true), nil
		},
		Peers: pairPeerFactory{}, Cloud: &cloudclient.Client{},
	}
	if fixture.optionsUpdateRegistry != nil {
		options.UpdateRegistry = fixture.optionsUpdateRegistry
	}
	return options
}

type pairPeerFactory struct{}

func (pairPeerFactory) OpenCloudPeer(context.Context, port.WebRTCConfig) (port.WebRTCPeer, error) {
	return nil, errors.New("test peer factory is not used")
}

func (fixture *pairFixture) attestationFor(clientPublicKey ed25519.PublicKey) *cloudv1.AccountDeviceAttestation {
	fixture.attestationClientKey = append(ed25519.PublicKey(nil), clientPublicKey...)
	return fixture.attestation(fixture.accountID, fixture.daemonID, fixture.now, fixture.now.Add(5*time.Minute))
}

func (fixture *pairFixture) attestation(accountID, daemonID string, issuedAt, expiresAt time.Time) *cloudv1.AccountDeviceAttestation {
	clientPublicKey := fixture.attestationClientKey
	if len(clientPublicKey) == 0 {
		clientPublicKey = bytes.Repeat([]byte{0x22}, ed25519.PublicKeySize)
	}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: accountID, DaemonId: daemonID, ClientPublicKey: append([]byte(nil), clientPublicKey...),
		IssuedAt: timestamppb.New(issuedAt), ExpiresAt: timestamppb.New(expiresAt),
	}
	if err := remoteauth.SignAccountDeviceAttestation(fixture.controllerKey, fixture.controllerKeyID, attestation); err != nil {
		panic(err)
	}
	return attestation
}

func (fixture *pairFixture) validResult(t *testing.T, request cloudadapter.AccountBootstrapRequest, withCloud bool) remoteauth.ClientAccountResult {
	t.Helper()
	fixture.grantClientKey = append(ed25519.PublicKey(nil), request.Identity.PublicKey...)
	claims := remoteauth.Claims{
		Version: 3, GrantID: "grant-account-pair", IssuerDeviceID: fixture.daemonID, IssuerDeviceFingerprint: fixture.identity.DeviceFingerprint,
		SubjectKeyFingerprint: request.Identity.Fingerprint, Policy: remoteauth.AccessPolicy{Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginAccountAttested},
		IssuedAt: fixture.now, NotBefore: fixture.now.Add(-time.Minute), ExpiresAt: fixture.now.Add(90 * 24 * time.Hour), RevocationID: "grant-account-pair", Nonce: "nonce-account-pair",
	}
	grant, err := remoteauth.Issue(fixture.daemonPrivateKey, claims)
	if err != nil {
		t.Fatal(err)
	}
	result := remoteauth.ClientAccountResult{
		Grant: grant, GrantID: claims.GrantID, SubjectKeyFingerprint: claims.SubjectKeyFingerprint, Policy: claims.Policy, ExpiresAt: claims.ExpiresAt,
		DevicePublicKey: append([]byte(nil), fixture.daemonPrivateKey.Public().(ed25519.PublicKey)...),
	}
	projection := &remoteauthpb.AccountRouteProjection{
		Identity: &remoteauthpb.EndpointDaemonIdentity{DeviceId: fixture.identity.DeviceID, DevicePublicKey: result.DevicePublicKey, DeviceFingerprint: fixture.identity.DeviceFingerprint},
		Routes: []*remoteauthpb.EndpointRouteConfigV1{{
			SchemaVersion: 1, RouteId: "direct", Enabled: true, Source: remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD,
			Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{SignalingAddresses: []string{"192.0.2.10:41120"}, IceTcpAddresses: []string{"192.0.2.10:41121"}}},
		}},
	}
	if withCloud {
		projection.Routes = append([]*remoteauthpb.EndpointRouteConfigV1{{
			SchemaVersion: 1, RouteId: "cloud", Enabled: true, Source: remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD,
			Route: &remoteauthpb.EndpointRouteConfigV1_ManagedWebrtc{ManagedWebrtc: &remoteauthpb.ManagedWebRTCRouteConfig{TargetDeviceId: fixture.identity.DeviceID, RelayMode: remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_AUTO}},
		}}, projection.Routes...)
		result.CloudRouteGrant = fixture.cloudRouteGrantWithClient(t, fixture.daemonPrivateKey, fixture.daemonID, fixture.grantClientKey, cloudv1.ClientProduct_CLIENT_PRODUCT_TUI, fixture.now.Add(-time.Minute), fixture.now.Add(time.Hour))
		result.CloudEdgeLocator, err = proto.MarshalOptions{Deterministic: true}.Marshal(fixture.locator)
		if err != nil {
			t.Fatal(err)
		}
	}
	result.AccountRoute = projection
	return result
}

func (fixture *pairFixture) cloudRouteGrantWithClient(t *testing.T, key ed25519.PrivateKey, daemonID string, clientPublicKey ed25519.PublicKey, product cloudv1.ClientProduct, issuedAt, expiresAt time.Time) []byte {
	t.Helper()
	identity, err := remoteauth.NewIdentity("cloud-route-signer", key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := ticket.SignCloudRouteGrant(identity, &cloudv1.CloudRouteGrantClaims{
		GrantId: "cloud-route-account-pair", DaemonId: daemonID, ClientPublicKey: append([]byte(nil), clientPublicKey...), Product: product,
		IssuedAt: timestamppb.New(issuedAt), ExpiresAt: timestamppb.New(expiresAt),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func mustEnvelope(t *testing.T, payload []byte) *cloudv1.SignedEnvelope {
	t.Helper()
	envelope := &cloudv1.SignedEnvelope{}
	if err := proto.Unmarshal(payload, envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}
