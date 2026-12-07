package endpoint

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	accesscontract "github.com/anytty/anytty/access/contract"
	cloudadapter "github.com/anytty/anytty/access/engine/adapter/cloud"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// unifiedPairFixture supplies the Controller/daemon fakes the shared
// accountpairing.Pair expects. It never opens a network connection: the TUI
// seam replaces the top-level Pair call (for count/timing assertions) and the
// wrapper injects the same narrow Options seams the CLI pairing tests use.
type unifiedPairFixture struct {
	now                  time.Time
	accountID            string
	daemonID             string
	identity             clientendpoint.DaemonIdentity
	daemonPublicKey      ed25519.PublicKey
	daemonPrivateKey     ed25519.PrivateKey
	controllerPublicKey  ed25519.PublicKey
	controllerPrivateKey ed25519.PrivateKey
	managed              *cloudv1.ManagedDaemon
	pairCalls            atomic.Int32
	attestationCalls     atomic.Int32
	bootstrapCalls       atomic.Int32
}

func newUnifiedPairFixture(t *testing.T) *unifiedPairFixture {
	t.Helper()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	daemon, err := remoteauth.NewIdentity("device-unified-pair", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x31}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	fixture := &unifiedPairFixture{
		now: now, accountID: "account-unified", daemonID: "daemon-unified-pair",
		identity:             clientendpoint.DaemonIdentity{DeviceID: daemon.DeviceID, DeviceFingerprint: daemon.Fingerprint},
		daemonPublicKey:      append(ed25519.PublicKey(nil), daemon.PublicKey...),
		daemonPrivateKey:     daemon.PrivateKey,
		controllerPublicKey:  controllerPublic,
		controllerPrivateKey: controllerPrivate,
	}
	fixture.managed = unifiedTestManagedDaemon(fixture.daemonID, "Paired Studio", fixture.identity,
		cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true)
	fixture.managed.Daemon.AccountId = fixture.accountID
	return fixture
}

func (fixture *unifiedPairFixture) listDaemons(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
	return &cloudv1.ListDaemonsResponse{Daemons: []*cloudv1.ManagedDaemon{fixture.managed}}, nil
}

func (fixture *unifiedPairFixture) requestAttestation(_ context.Context, _ string, daemonID string, clientPublicKey ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
	fixture.attestationCalls.Add(1)
	if daemonID != fixture.daemonID {
		return nil, errors.New("unexpected daemon ID")
	}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: fixture.accountID, DaemonId: daemonID, ClientPublicKey: append([]byte(nil), clientPublicKey...),
		IssuedAt: timestamppb.New(fixture.now), ExpiresAt: timestamppb.New(fixture.now.Add(5 * time.Minute)),
	}
	if err := remoteauth.SignAccountDeviceAttestation(fixture.controllerPrivateKey, "controller-unified", attestation); err != nil {
		return nil, err
	}
	return attestation, nil
}

func (fixture *unifiedPairFixture) bootstrap(_ context.Context, _ cloudadapter.PeerFactory, _ *cloudclient.Client, request cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
	fixture.bootstrapCalls.Add(1)
	if request.DaemonIdentity != fixture.identity {
		return remoteauth.ClientAccountResult{}, errors.New("bootstrap identity mismatch")
	}
	if err := remoteauth.VerifyAccountDeviceAttestation(request.Attestation, fixture.controllerPublicKey, fixture.accountID, fixture.daemonID, fixture.now); err != nil {
		return remoteauth.ClientAccountResult{}, err
	}
	claims := remoteauth.Claims{
		Version: 3, GrantID: "grant-unified-pair", IssuerDeviceID: fixture.daemonID, IssuerDeviceFingerprint: fixture.identity.DeviceFingerprint,
		SubjectKeyFingerprint: request.Identity.Fingerprint,
		Policy:                remoteauth.AccessPolicy{Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginAccountAttested},
		IssuedAt:              fixture.now, NotBefore: fixture.now.Add(-time.Minute), ExpiresAt: fixture.now.Add(90 * 24 * time.Hour),
		RevocationID: "grant-unified-pair", Nonce: "nonce-unified-pair",
	}
	grant, err := remoteauth.Issue(fixture.daemonPrivateKey, claims)
	if err != nil {
		return remoteauth.ClientAccountResult{}, err
	}
	projection := &remoteauthpb.AccountRouteProjection{
		Identity: &remoteauthpb.EndpointDaemonIdentity{
			DeviceId: fixture.identity.DeviceID, DevicePublicKey: append([]byte(nil), fixture.daemonPublicKey...),
			DeviceFingerprint: fixture.identity.DeviceFingerprint,
		},
		Routes: []*remoteauthpb.EndpointRouteConfigV1{{
			SchemaVersion: 1, RouteId: "direct", Enabled: true, Source: remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD,
			Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{
				SignalingAddresses: []string{"192.0.2.20:41120"}, IceTcpAddresses: []string{"192.0.2.20:41121"},
			}},
		}},
	}
	return remoteauth.ClientAccountResult{
		Grant: grant, GrantID: claims.GrantID, SubjectKeyFingerprint: claims.SubjectKeyFingerprint,
		Policy: claims.Policy, ExpiresAt: claims.ExpiresAt,
		DevicePublicKey: append([]byte(nil), fixture.daemonPublicKey...), AccountRoute: projection,
	}, nil
}

func (fixture *unifiedPairFixture) pairOptions(registry, credentialDir, sessionPath string) PairingOptions {
	return PairingOptions{
		RegistryPaths: []string{registry}, RegistryPath: registry,
		CredentialDir: credentialDir, SessionPath: sessionPath,
		Timeout: 10 * time.Second, Now: func() time.Time { return fixture.now },
		Pair: func(ctx context.Context, options accountpairing.Options) (accountpairing.Result, error) {
			fixture.pairCalls.Add(1)
			options.ListDaemons = fixture.listDaemons
			options.RequestAttestation = fixture.requestAttestation
			options.Bootstrap = fixture.bootstrap
			options.Now = func() time.Time { return fixture.now }
			return accountpairing.Pair(ctx, options)
		},
	}
}

// T3: an unpaired active Cloud device is pairable on demand. The first call
// runs the shared accountpairing.Pair flow exactly once; a second call for the
// same pinned identity is a no-op. Local/LAN state is never rewritten.
func TestEnsureUnifiedDevicePairedCallsPairOnceAndPreservesLocalRoutes(t *testing.T) {
	dir := t.TempDir()
	fixture := newUnifiedPairFixture(t)
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", fixture.now))
	credentialDir := filepath.Join(dir, "credentials")
	catalog := func(context.Context, account.Session) (CloudCatalog, error) {
		return CloudCatalog{Route: accesscontract.CloudRouteReady, Daemons: []*cloudv1.ManagedDaemon{fixture.managed}}, nil
	}
	list := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
		RegistryPaths: []string{registry}, CredentialDir: credentialDir, SessionPath: sessionPath,
		Now: func() time.Time { return fixture.now }, CloudCatalog: catalog,
	})
	cloudDevice, ok := unifiedDevicesByID(list)[fixture.daemonID]
	if !ok || !cloudDevice.NeedsAccountPair || cloudDevice.LocalConfig != nil {
		t.Fatalf("Cloud-only device = %+v, want NeedsAccountPair", cloudDevice)
	}
	localBefore := unifiedDevicesByID(list)["local"]
	if !localBefore.Reachability.Reachable {
		t.Fatalf("local device before pairing = %+v", localBefore)
	}

	pairOptions := fixture.pairOptions(registry, credentialDir, sessionPath)
	paired, err := EnsureUnifiedDevicePaired(t.Context(), cloudDevice, pairOptions)
	if err != nil {
		t.Fatalf("first pair: %v", err)
	}
	if fixture.pairCalls.Load() != 1 || fixture.attestationCalls.Load() != 1 || fixture.bootstrapCalls.Load() != 1 {
		t.Fatalf("pair calls=%d attestation=%d bootstrap=%d, want 1/1/1",
			fixture.pairCalls.Load(), fixture.attestationCalls.Load(), fixture.bootstrapCalls.Load())
	}
	if paired.NeedsAccountPair || paired.EndpointID != fixture.daemonID || paired.Identity != fixture.identity {
		t.Fatalf("paired device = %+v", paired)
	}
	if paired.LocalConfig == nil || paired.LocalConfig.ConnectMode != ConnectDirectWebRTC {
		t.Fatalf("paired local config = %+v, want a direct route", paired.LocalConfig)
	}
	if !paired.Reachability.LAN || !paired.Reachability.Reachable {
		t.Fatalf("paired reachability = %+v, want reachable direct route", paired.Reachability)
	}

	// The original Cloud-only device still says NeedsAccountPair=true. The
	// second call must detect the committed endpoint+credential and skip Pair.
	second, err := EnsureUnifiedDevicePaired(t.Context(), cloudDevice, pairOptions)
	if err != nil {
		t.Fatalf("second pair: %v", err)
	}
	if fixture.pairCalls.Load() != 1 || fixture.attestationCalls.Load() != 1 || fixture.bootstrapCalls.Load() != 1 {
		t.Fatalf("second call repeated pairing: pair=%d attestation=%d bootstrap=%d",
			fixture.pairCalls.Load(), fixture.attestationCalls.Load(), fixture.bootstrapCalls.Load())
	}
	if second.EndpointID != paired.EndpointID || second.LocalConfig == nil {
		t.Fatalf("second result = %+v, want the already paired device", second)
	}

	reloaded := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
		RegistryPaths: []string{registry}, CredentialDir: credentialDir, SessionPath: sessionPath,
		Now: func() time.Time { return fixture.now }, CloudCatalog: catalog,
	})
	if len(reloaded.Devices) != 2 {
		t.Fatalf("reloaded devices = %+v, want local + paired daemon", reloaded.Devices)
	}
	byID := unifiedDevicesByID(reloaded)
	merged, ok := byID[fixture.daemonID]
	if !ok || merged.LocalConfig == nil || merged.CloudDaemon == nil || merged.NeedsAccountPair {
		t.Fatalf("reloaded paired device = %+v, want merged local+Cloud", merged)
	}
	localAfter := byID["local"]
	stored, err := clientendpoint.Load(registry)
	if err != nil {
		t.Fatal(err)
	}
	localEndpoint, ok := stored.Endpoints["local"]
	if !ok {
		t.Fatal("local endpoint disappeared after pairing")
	}
	if route := localEndpoint.Routes["local"]; route.Socket != "/tmp/tui-local.sock" {
		t.Fatalf("local route = %+v, want the original socket", route)
	}
	if localEndpoint.DaemonIdentity != localAfter.Identity || !localAfter.Reachability.Reachable {
		t.Fatalf("local device changed after pairing: %+v", localAfter)
	}
}

// A device that does not need pairing is a no-op even without a session.
func TestEnsureUnifiedDevicePairedSkipsAlreadyLocalDevice(t *testing.T) {
	fixture := newUnifiedPairFixture(t)
	device := UnifiedDevice{EndpointID: "local", Label: "Local", NeedsAccountPair: false}
	options := fixture.pairOptions(filepath.Join(t.TempDir(), "missing.yaml"), filepath.Join(t.TempDir(), "credentials"), filepath.Join(t.TempDir(), "session.json"))
	refreshed, err := EnsureUnifiedDevicePaired(t.Context(), device, options)
	if err != nil || refreshed.EndpointID != device.EndpointID || fixture.pairCalls.Load() != 0 {
		t.Fatalf("no-op pair = %+v, %v (calls=%d)", refreshed, err, fixture.pairCalls.Load())
	}
}

// Pairing failures stay typed and non-fatal, never touch the local registry,
// and never auto-pair an inactive/offline/foreign-account daemon.
func TestEnsureUnifiedDevicePairedRejectsUnavailableWithoutSideEffects(t *testing.T) {
	tests := []struct {
		name        string
		withSession bool
		mutate      func(*unifiedPairFixture)
		want        error
	}{
		{name: "no session", want: ErrUnifiedPairingUnauthenticated},
		{name: "inactive daemon", withSession: true, mutate: func(f *unifiedPairFixture) {
			f.managed.Daemon.State = cloudv1.DaemonState_DAEMON_STATE_BLOCKED
		}, want: ErrUnifiedPairingUnavailable},
		{name: "offline daemon", withSession: true, mutate: func(f *unifiedPairFixture) {
			f.managed.Runtime = &cloudv1.DaemonRuntimeProjection{Online: false}
			f.managed.EdgeLocator = nil
		}, want: ErrUnifiedPairingUnavailable},
		{name: "other account", withSession: true, mutate: func(f *unifiedPairFixture) {
			f.managed.Daemon.AccountId = "account-other"
		}, want: ErrUnifiedPairingUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			fixture := newUnifiedPairFixture(t)
			if test.mutate != nil {
				test.mutate(fixture)
			}
			registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
				unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
			before, err := os.ReadFile(registry)
			if err != nil {
				t.Fatal(err)
			}
			sessionPath := filepath.Join(dir, "cloud_account.json")
			if test.withSession {
				writeUnifiedTestSession(t, sessionPath, unifiedTestSession("https://cloud.example", "access-token", fixture.now))
			}
			device := unifiedCloudDevice(fixture.daemonID, fixture.managed, cloudProjection{Route: accesscontract.CloudRouteReady})
			// Simulate a caller that explicitly asks to pair (the catalog may
			// have loaded the device before a state change).
			device.NeedsAccountPair = true
			options := fixture.pairOptions(registry, filepath.Join(dir, "credentials"), sessionPath)
			refreshed, err := EnsureUnifiedDevicePaired(t.Context(), device, options)
			if !errors.Is(err, test.want) {
				t.Fatalf("pair error = %v, want %v", err, test.want)
			}
			if fixture.pairCalls.Load() != 0 {
				t.Fatalf("unavailable pair called Pair %d times", fixture.pairCalls.Load())
			}
			if refreshed.NeedsAccountPair != device.NeedsAccountPair {
				t.Fatalf("failed pair mutated the device: %+v", refreshed)
			}
			after, err := os.ReadFile(registry)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatal("failed pair modified the local registry")
			}
		})
	}
}

// A Cloud transport failure from the shared pairing layer is wrapped as a
// typed unavailable error while keeping accountpairing's sentinel.
func TestEnsureUnifiedDevicePairedWrapsCloudUnavailable(t *testing.T) {
	dir := t.TempDir()
	fixture := newUnifiedPairFixture(t)
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", fixture.now))
	device := unifiedCloudDevice(fixture.daemonID, fixture.managed, cloudProjection{Route: accesscontract.CloudRouteQuotaLimited})
	options := fixture.pairOptions(registry, filepath.Join(dir, "credentials"), sessionPath)
	options.Pair = func(context.Context, accountpairing.Options) (accountpairing.Result, error) {
		fixture.pairCalls.Add(1)
		return accountpairing.Result{}, accountpairing.ErrCloudRouteUnavailable
	}
	_, err := EnsureUnifiedDevicePaired(t.Context(), device, options)
	if !errors.Is(err, ErrUnifiedPairingUnavailable) || !errors.Is(err, accountpairing.ErrCloudRouteUnavailable) {
		t.Fatalf("pair error = %v, want unavailable + CloudRouteUnavailable", err)
	}
	if !strings.Contains(err.Error(), fixture.daemonID) {
		t.Fatalf("error does not name the daemon: %v", err)
	}
}
