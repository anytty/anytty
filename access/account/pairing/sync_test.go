package accountpairing

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cloudadapter "github.com/anytty/anytty/access/engine/adapter/cloud"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
)

func TestSyncAccountDevicesPairsOnlineSkipsSelfAndReportsOfflineWithBackupLocators(t *testing.T) {
	onlineFix := newPairFixture(t)
	onlineFix.daemonID = "daemon-online"
	onlineFix.managed.Daemon.DaemonId = "daemon-online"
	onlineFix.managed.Daemon.DisplayName = "Workstation Online"
	onlineFix.locator = &cloudv1.EdgeLocator{
		EdgeId: "edge-us", Name: "US Edge", Region: "us",
		PublicEndpoint: "us.edge.example:41102", ServerName: "us.edge.example", CaCertificatePem: []byte("ca-us"),
	}
	onlineFix.managed.Runtime = &cloudv1.DaemonRuntimeProjection{Online: true, EdgeId: "edge-us"}
	onlineFix.managed.EdgeLocator = proto.Clone(onlineFix.locator).(*cloudv1.EdgeLocator)

	// Self daemon on a second Edge so its locator becomes a backup Edge locator for peers.
	selfLocator := &cloudv1.EdgeLocator{
		EdgeId: "edge-eu", Name: "EU Edge", Region: "eu",
		PublicEndpoint: "eu.edge.example:41102", ServerName: "eu.edge.example", CaCertificatePem: []byte("ca-eu"),
	}
	selfDaemon := &cloudv1.ManagedDaemon{
		Daemon: &cloudv1.DaemonRecord{
			DaemonId: "daemon-self", AccountId: onlineFix.accountID, DisplayName: "This Laptop",
			DeviceId: "device-self", DeviceFingerprint: "ed25519-sha256:self", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
		},
		Runtime:     &cloudv1.DaemonRuntimeProjection{Online: true, EdgeId: "edge-eu"},
		EdgeLocator: selfLocator,
	}

	// Offline daemon without Edge locator.
	offlineDaemon := &cloudv1.ManagedDaemon{
		Daemon: &cloudv1.DaemonRecord{
			DaemonId: "daemon-offline", AccountId: onlineFix.accountID, DisplayName: "Home NAS",
			DeviceId: "device-offline", DeviceFingerprint: "ed25519-sha256:offline", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
		},
		Runtime: &cloudv1.DaemonRuntimeProjection{Online: false},
	}

	// Deleted daemon must be skipped.
	deletedDaemon := &cloudv1.ManagedDaemon{
		Daemon: &cloudv1.DaemonRecord{
			DaemonId: "daemon-deleted", AccountId: onlineFix.accountID, DisplayName: "Old Box",
			DeviceId: "device-deleted", DeviceFingerprint: "ed25519-sha256:deleted", State: cloudv1.DaemonState_DAEMON_STATE_DELETED,
		},
		Runtime: &cloudv1.DaemonRuntimeProjection{Online: false},
	}

	var listCalls atomic.Int32
	listDaemons := func(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
		listCalls.Add(1)
		return &cloudv1.ListDaemonsResponse{
			Daemons: []*cloudv1.ManagedDaemon{selfDaemon, onlineFix.managed, offlineDaemon, deletedDaemon},
		}, nil
	}

	onlineFix.requestAttestation = func(_ context.Context, token, requestedDaemon string, clientPublicKey ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
		if token != onlineFix.accessToken || requestedDaemon != "daemon-online" {
			t.Errorf("unexpected attestation request: daemon=%q", requestedDaemon)
		}
		return onlineFix.attestationFor(clientPublicKey), nil
	}

	opts := SyncOptions{
		AccessToken:   onlineFix.accessToken,
		LocalDaemonID: "daemon-self",
		Product:       cloudv1.ClientProduct_CLIENT_PRODUCT_TUI,
		Credentials:   onlineFix.credentials,
		RegistryPath:  onlineFix.registryPath,
		Cloud:         &cloudclient.Client{},
		Now:           func() time.Time { return onlineFix.now },
		ListDaemons:   listDaemons,
		RequestAttestation: func(ctx context.Context, token, daemonID string, key ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
			onlineFix.attestationCalls.Add(1)
			return onlineFix.requestAttestation(ctx, token, daemonID, key)
		},
		Bootstrap: func(ctx context.Context, cloud *cloudclient.Client, req cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
			onlineFix.bootstrapCalls.Add(1)
			return onlineFix.validResult(t, req, true), nil
		},
	}

	report, err := SyncAccountDevices(context.Background(), opts)
	if err != nil {
		t.Fatalf("SyncAccountDevices() error = %v", err)
	}
	if listCalls.Load() != 1 {
		t.Fatalf("ListDaemons calls = %d, want 1", listCalls.Load())
	}
	if !reflect.DeepEqual(report.PairedDaemonIDs, []string{"daemon-online"}) {
		t.Fatalf("PairedDaemonIDs = %v, want [daemon-online]", report.PairedDaemonIDs)
	}
	if !reflect.DeepEqual(report.OfflineDaemonIDs, []string{"daemon-offline"}) {
		t.Fatalf("OfflineDaemonIDs = %v, want [daemon-offline]", report.OfflineDaemonIDs)
	}
	if !reflect.DeepEqual(report.SkippedDaemonIDs, []string{"daemon-deleted", "daemon-self"}) {
		t.Fatalf("SkippedDaemonIDs = %v, want [daemon-deleted daemon-self]", report.SkippedDaemonIDs)
	}
	if len(report.Failed) != 0 {
		t.Fatalf("Failed = %+v, want none", report.Failed)
	}
	if report.BackupEdgeCount != 2 {
		t.Fatalf("BackupEdgeCount = %d, want 2", report.BackupEdgeCount)
	}

	// Verify backup Edge locators were saved on the online daemon's credential.
	registry, err := endpoint.Load(onlineFix.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	ep, ok := registry.Endpoints["daemon-online"]
	if !ok {
		t.Fatalf("paired endpoint missing: %+v", registry.Endpoints)
	}
	cloudRef := cloudCredentialRefForEndpoint(ep)
	cred, err := onlineFix.credentials.Resolve(cloudRef)
	if err != nil {
		t.Fatalf("Resolve(%q): %v", cloudRef, err)
	}
	if len(cred.BackupCloudEdgeLocators) != 2 {
		t.Fatalf("saved backup locators = %d, want 2", len(cred.BackupCloudEdgeLocators))
	}
	edgeIDs := map[string]bool{}
	for _, raw := range cred.BackupCloudEdgeLocators {
		loc, decodeErr := cloudclient.DecodeEdgeLocator(raw)
		if decodeErr != nil {
			t.Fatalf("DecodeEdgeLocator: %v", decodeErr)
		}
		edgeIDs[loc.GetEdgeId()] = true
	}
	if !edgeIDs["edge-us"] || !edgeIDs["edge-eu"] {
		t.Fatalf("backup edge IDs = %v, want edge-us and edge-eu", edgeIDs)
	}

	// Idempotent second sync reuses valid credentials without another attestation.
	report2, err := SyncAccountDevices(context.Background(), opts)
	if err != nil {
		t.Fatalf("second SyncAccountDevices() error = %v", err)
	}
	if !reflect.DeepEqual(report2.PairedDaemonIDs, []string{"daemon-online"}) {
		t.Fatalf("second PairedDaemonIDs = %v", report2.PairedDaemonIDs)
	}
	if onlineFix.attestationCalls.Load() != 1 || onlineFix.bootstrapCalls.Load() != 1 {
		t.Fatalf("idempotent sync re-attested: attestation=%d bootstrap=%d", onlineFix.attestationCalls.Load(), onlineFix.bootstrapCalls.Load())
	}
}

func TestSyncAccountDevicesMergesCloudRouteIntoOfflineDirectEndpointAndPreservesUserLabel(t *testing.T) {
	fixture := newPairFixture(t)
	offlineRef := "offline-pair-cred"
	existing := endpoint.Endpoint{
		ID:             "my-studio",
		Label:          "My Custom Studio",
		LabelSource:    endpoint.SourceUser,
		DaemonIdentity: fixture.identity,
		ConnectMode:    endpoint.ConnectAuto,
		Enabled:        true,
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{
			"direct": {
				ID:                 "direct",
				Kind:               endpoint.RouteDirectQUIC,
				Enabled:            true,
				Source:             endpoint.SourceBootstrap,
				PolicySource:       endpoint.SourceUser,
				CredentialRef:      offlineRef,
				SignalingAddresses: []string{"10.0.0.5:41120"},
				ICETCPAddresses:    []string{"10.0.0.5:41121"},
			},
		},
	}
	if err := endpoint.Save(fixture.registryPath, endpoint.Registry{
		Version:   endpoint.RegistryVersion,
		Default:   existing.ID,
		Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{existing.ID: existing},
	}); err != nil {
		t.Fatal(err)
	}

	report, err := SyncAccountDevices(context.Background(), SyncOptions{
		AccessToken:  fixture.accessToken,
		Product:      cloudv1.ClientProduct_CLIENT_PRODUCT_TUI,
		Credentials:  fixture.credentials,
		RegistryPath: fixture.registryPath,
		Cloud:        &cloudclient.Client{},
		Now:          func() time.Time { return fixture.now },
		ListDaemons: func(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
			return &cloudv1.ListDaemonsResponse{Daemons: []*cloudv1.ManagedDaemon{fixture.managed}}, nil
		},
		RequestAttestation: fixture.requestAttestation,
		Bootstrap: func(_ context.Context, _ *cloudclient.Client, req cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
			return fixture.validResult(t, req, true), nil
		},
	})
	if err != nil {
		t.Fatalf("SyncAccountDevices() error = %v", err)
	}
	if !reflect.DeepEqual(report.PairedDaemonIDs, []string{fixture.daemonID}) {
		t.Fatalf("PairedDaemonIDs = %v", report.PairedDaemonIDs)
	}

	loaded, err := endpoint.Load(fixture.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Endpoints) != 1 {
		t.Fatalf("expected merged single endpoint, got %d: %+v", len(loaded.Endpoints), loaded.Endpoints)
	}
	merged, ok := loaded.Endpoints["my-studio"]
	if !ok {
		t.Fatalf("existing endpoint ID was not preserved: %+v", loaded.Endpoints)
	}
	if merged.Label != "My Custom Studio" || merged.LabelSource != endpoint.SourceUser {
		t.Fatalf("user label overwritten: label=%q source=%q", merged.Label, merged.LabelSource)
	}
	directRoute, ok := merged.Routes["direct"]
	if !ok || directRoute.Kind != endpoint.RouteDirectQUIC || directRoute.CredentialRef != offlineRef ||
		!reflect.DeepEqual(directRoute.SignalingAddresses, []string{"10.0.0.5:41120"}) {
		t.Fatalf("offline direct-quic route was modified: %+v", directRoute)
	}
	cloudRoute, ok := merged.Routes["cloud"]
	if !ok || cloudRoute.Kind != endpoint.RouteCloudQUIC || cloudRoute.Source != endpoint.SourceCloud || !strings.HasPrefix(cloudRoute.CredentialRef, "account-") {
		t.Fatalf("cloud-quic route was not merged with account-* ref: %+v", cloudRoute)
	}
}

// Regression test for P0: offline QR pairing (SourceBootstrap + managed-<hash>)
// -> Account A login/sync (SourceCloud + account-<hash>) -> Account A logout
// must keep both routes distinct during sync and leave the original offline QR
// grant and direct-quic route 100% intact after logout.
func TestOfflineQRPairThenAccountSyncThenLogoutPreservesQRGrantAndRoute(t *testing.T) {
	fixture := newPairFixture(t)
	// Offline QR pairing uses managed-<hash> with SourceBootstrap.
	qrRef := "managed-qr-offline-1234"
	qrCred, err := fixture.credentials.LoadOrCreateIdentity(qrRef, "qr-studio", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	qrGrant, err := remoteauth.Issue(fixture.daemonPrivateKey, remoteauth.Claims{
		Version: 3, GrantID: "grant-qr-offline", IssuerDeviceID: fixture.identity.DeviceID, IssuerDeviceFingerprint: fixture.identity.DeviceFingerprint,
		SubjectKeyFingerprint: qrCred.Identity.Fingerprint,
		Policy:                remoteauth.AccessPolicy{Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginQRClaim},
		IssuedAt:              fixture.now, NotBefore: fixture.now.Add(-time.Minute), ExpiresAt: fixture.now.Add(90 * 24 * time.Hour),
		RevocationID: "grant-qr-offline", Nonce: "nonce-qr-offline",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.credentials.BindGrant(qrRef, qrGrant, fixture.identity.DeviceFingerprint, fixture.now, remoteauth.BindGrantOptions{}); err != nil {
		t.Fatal(err)
	}
	existing := endpoint.Endpoint{
		ID:             "qr-studio",
		Label:          "QR Studio",
		LabelSource:    endpoint.SourceUser,
		DaemonIdentity: fixture.identity,
		ConnectMode:    endpoint.ConnectOnDemand,
		Enabled:        true,
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{
			"direct": {
				ID:                 "direct",
				Kind:               endpoint.RouteDirectQUIC,
				Enabled:            true,
				Source:             endpoint.SourceBootstrap,
				PolicySource:       endpoint.SourceLocal,
				CredentialRef:      qrRef,
				SignalingAddresses: []string{"192.0.2.55:41120"},
				ICETCPAddresses:    []string{"192.0.2.55:41121"},
			},
		},
	}
	if err := endpoint.Save(fixture.registryPath, endpoint.Registry{
		Version:   endpoint.RegistryVersion,
		Default:   existing.ID,
		Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{existing.ID: existing},
	}); err != nil {
		t.Fatal(err)
	}

	// Step 1: Account A login + SyncAccountDevices.
	syncReport, err := SyncAccountDevices(context.Background(), SyncOptions{
		AccessToken:  fixture.accessToken,
		Product:      cloudv1.ClientProduct_CLIENT_PRODUCT_TUI,
		Credentials:  fixture.credentials,
		RegistryPath: fixture.registryPath,
		Cloud:        &cloudclient.Client{},
		Now:          func() time.Time { return fixture.now },
		ListDaemons: func(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
			return &cloudv1.ListDaemonsResponse{Daemons: []*cloudv1.ManagedDaemon{fixture.managed}}, nil
		},
		RequestAttestation: fixture.requestAttestation,
		Bootstrap: func(_ context.Context, _ *cloudclient.Client, req cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
			return fixture.validResult(t, req, true), nil
		},
	})
	if err != nil || len(syncReport.PairedDaemonIDs) != 1 {
		t.Fatalf("SyncAccountDevices() = %+v err=%v", syncReport, err)
	}

	afterSync, err := endpoint.Load(fixture.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	ep := afterSync.Endpoints["qr-studio"]
	directRoute := ep.Routes["direct"]
	cloudRoute := ep.Routes["cloud"]
	if directRoute.Source != endpoint.SourceBootstrap || directRoute.CredentialRef != qrRef {
		t.Fatalf("offline QR direct route overwritten: %+v", directRoute)
	}
	if cloudRoute.Source != endpoint.SourceCloud || !strings.HasPrefix(cloudRoute.CredentialRef, "account-") || cloudRoute.CredentialRef == qrRef {
		t.Fatalf("cloud route did not receive distinct account-* ref: %+v", cloudRoute)
	}
	accountRef := cloudRoute.CredentialRef
	// Original QR grant must remain untouched in CredentialStore.
	qrAfterSync, err := fixture.credentials.Resolve(qrRef)
	if err != nil || qrAfterSync.CapabilityGrant != qrGrant {
		t.Fatalf("offline QR grant mutated during sync: %+v err=%v", qrAfterSync, err)
	}

	// Step 2: Account A logout -> CleanupAccountState.
	cleanupReport, err := CleanupAccountState(context.Background(), CleanupOptions{
		Credentials:  fixture.credentials,
		RegistryPath: fixture.registryPath,
	})
	if err != nil {
		t.Fatalf("CleanupAccountState() error = %v", err)
	}
	if cleanupReport.RemovedRoutes != 1 || !reflect.DeepEqual(cleanupReport.RemovedCredentials, []string{accountRef}) {
		t.Fatalf("cleanupReport = %+v, want 1 route and [%s]", cleanupReport, accountRef)
	}
	afterLogout, err := endpoint.Load(fixture.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	epAfter := afterLogout.Endpoints["qr-studio"]
	if _, hasCloud := epAfter.Routes["cloud"]; hasCloud {
		t.Fatal("cloud-quic route survived logout")
	}
	if d, hasDirect := epAfter.Routes["direct"]; !hasDirect || d.Source != endpoint.SourceBootstrap || d.CredentialRef != qrRef {
		t.Fatalf("offline QR direct route damaged on logout: %+v", d)
	}
	if _, err := fixture.credentials.Resolve(accountRef); err == nil {
		t.Fatalf("account credential %q survived logout", accountRef)
	}
	qrAfterLogout, err := fixture.credentials.Resolve(qrRef)
	if err != nil || qrAfterLogout.CapabilityGrant != qrGrant {
		t.Fatalf("offline QR credential damaged on logout: %+v err=%v", qrAfterLogout, err)
	}
}

func TestCleanupAccountStateRemovesCloudRoutesAndAccountCredsWhilePreservingOfflineRoutes(t *testing.T) {
	dir := t.TempDir()
	registryPath := filepath.Join(dir, "endpoints.yaml")
	credStore := remoteauth.NewCredentialStore(filepath.Join(dir, "creds"))

	daemonPub, daemonPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	createCred := func(ref, endpointID string) {
		t.Helper()
		cred, loadErr := credStore.LoadOrCreateIdentity(ref, endpointID, rand.Reader)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		grant, issueErr := remoteauth.Issue(daemonPriv, remoteauth.Claims{
			GrantID: "grant-" + ref, IssuerDeviceID: "dev-1", IssuerDeviceFingerprint: remoteauth.Fingerprint(daemonPub),
			SubjectKeyFingerprint: cred.Identity.Fingerprint, Policy: remoteauth.DefaultPersistentPolicy(),
			IssuedAt: now, NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour), RevocationID: "rev-" + ref, Nonce: "nonce-" + ref,
		})
		if issueErr != nil {
			t.Fatal(issueErr)
		}
		if _, bindErr := credStore.BindGrant(ref, grant, remoteauth.Fingerprint(daemonPub), now, remoteauth.BindGrantOptions{}); bindErr != nil {
			t.Fatal(bindErr)
		}
	}

	createCred("account-cloud-only", "cloud-box")
	createCred("account-merged-cloud", "hybrid-box")
	createCred("pair-offline-direct", "hybrid-box")
	createCred("managed-manual-cloud", "manual-cloud-box")

	idCloudOnly := endpoint.DaemonIdentity{DeviceID: "dev-cloud-only", DeviceFingerprint: "ed25519-sha256:cloudonly"}
	idHybrid := endpoint.DaemonIdentity{DeviceID: "dev-hybrid", DeviceFingerprint: "ed25519-sha256:hybrid"}
	idSSH := endpoint.DaemonIdentity{DeviceID: "dev-ssh", DeviceFingerprint: "ed25519-sha256:ssh"}
	idManualCloud := endpoint.DaemonIdentity{DeviceID: "dev-manual-cloud", DeviceFingerprint: "ed25519-sha256:manualcloud"}

	localEP := endpoint.NewLocalEndpoint("local", "Local", "auto", endpoint.ConnectAuto)
	cloudOnlyEP := endpoint.NewManagedEndpoint("cloud-box", "Cloud Box", idCloudOnly, idCloudOnly.DeviceID, "account-cloud-only", endpoint.RelayAuto, endpoint.ConnectOnDemand)
	manualCloudEP := endpoint.Endpoint{
		ID:             "manual-cloud-box",
		Label:          "Manual Cloud",
		LabelSource:    endpoint.SourceManual,
		DaemonIdentity: idManualCloud,
		ConnectMode:    endpoint.ConnectOnDemand,
		Enabled:        true,
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{
			"cloud": {
				ID:             "cloud",
				Kind:           endpoint.RouteCloudQUIC,
				Enabled:        true,
				Source:         endpoint.SourceManual,
				PolicySource:   endpoint.SourceManual,
				TargetDeviceID: idManualCloud.DeviceID,
				CredentialRef:  "managed-manual-cloud",
				RelayMode:      endpoint.RelayAuto,
				RelayTransport: endpoint.RelayTransportTCP,
			},
		},
	}
	hybridEP := endpoint.Endpoint{
		ID:             "hybrid-box",
		Label:          "Hybrid Studio",
		LabelSource:    endpoint.SourceUser,
		DaemonIdentity: idHybrid,
		ConnectMode:    endpoint.ConnectOnDemand,
		Enabled:        true,
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{
			"direct": {
				ID:                 "direct",
				Kind:               endpoint.RouteDirectQUIC,
				Enabled:            true,
				Source:             endpoint.SourceManual,
				PolicySource:       endpoint.SourceManual,
				CredentialRef:      "pair-offline-direct",
				SignalingAddresses: []string{"192.0.2.20:41120"},
				ICETCPAddresses:    []string{"192.0.2.20:41121"},
			},
			"cloud": {
				ID:             "cloud",
				Kind:           endpoint.RouteCloudQUIC,
				Enabled:        true,
				Source:         endpoint.SourceCloud,
				PolicySource:   endpoint.SourceLocal,
				TargetDeviceID: idHybrid.DeviceID,
				CredentialRef:  "account-merged-cloud",
				RelayMode:      endpoint.RelayAuto,
				RelayTransport: endpoint.RelayTransportTCP,
			},
		},
	}
	sshEP := endpoint.Endpoint{
		ID:             "ssh-box",
		Label:          "SSH Server",
		LabelSource:    endpoint.SourceManual,
		DaemonIdentity: idSSH,
		ConnectMode:    endpoint.ConnectOnDemand,
		Enabled:        true,
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{
			"ssh": {
				ID:           "ssh",
				Kind:         endpoint.RouteSSHTCP,
				Enabled:      true,
				Source:       endpoint.SourceManual,
				PolicySource: endpoint.SourceManual,
				Host:                   "ssh.example.com",
				Port:                   22,
				User:                   "ops",
				RemoteSignalingAddress: "127.0.0.1:41120",
				RemoteICETCPAddress:    "127.0.0.1:41121",
			},
		},
	}

	if err := endpoint.Save(registryPath, endpoint.Registry{
		Version: endpoint.RegistryVersion,
		Default: "cloud-box",
		Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{
			localEP.ID:       localEP,
			cloudOnlyEP.ID:   cloudOnlyEP,
			hybridEP.ID:      hybridEP,
			sshEP.ID:         sshEP,
			manualCloudEP.ID: manualCloudEP,
		},
	}); err != nil {
		t.Fatal(err)
	}

	report, err := CleanupAccountState(context.Background(), CleanupOptions{
		Credentials:  credStore,
		RegistryPath: registryPath,
	})
	if err != nil {
		t.Fatalf("CleanupAccountState() error = %v", err)
	}
	if report.RemovedRoutes != 2 {
		t.Fatalf("RemovedRoutes = %d, want 2", report.RemovedRoutes)
	}
	if !reflect.DeepEqual(report.RemovedEndpoints, []endpoint.EndpointID{"cloud-box"}) {
		t.Fatalf("RemovedEndpoints = %v, want [cloud-box]", report.RemovedEndpoints)
	}
	if !reflect.DeepEqual(report.RemovedCredentials, []string{"account-cloud-only", "account-merged-cloud"}) {
		t.Fatalf("RemovedCredentials = %v, want [account-cloud-only account-merged-cloud]", report.RemovedCredentials)
	}

	loaded, err := endpoint.Load(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := loaded.Endpoints["cloud-box"]; exists {
		t.Fatal("cloud-only endpoint was not deleted")
	}
	if loaded.Default != "local" {
		t.Fatalf("default endpoint = %q, want local", loaded.Default)
	}
	if _, exists := loaded.Endpoints["local"]; !exists {
		t.Fatal("local-unix endpoint was deleted")
	}
	if _, exists := loaded.Endpoints["ssh-box"]; !exists {
		t.Fatal("ssh-tcp endpoint was deleted")
	}
	keptHybrid, exists := loaded.Endpoints["hybrid-box"]
	if !exists {
		t.Fatal("hybrid endpoint with offline direct-quic route was deleted")
	}
	if keptHybrid.Label != "Hybrid Studio" || keptHybrid.LabelSource != endpoint.SourceUser {
		t.Fatalf("hybrid label changed: %+v", keptHybrid)
	}
	if _, hasCloud := keptHybrid.Routes["cloud"]; hasCloud {
		t.Fatal("cloud-quic route was not removed from hybrid endpoint")
	}
	if direct, hasDirect := keptHybrid.Routes["direct"]; !hasDirect || direct.CredentialRef != "pair-offline-direct" {
		t.Fatalf("offline direct-quic route was damaged: %+v", keptHybrid.Routes)
	}

	// Verify SourceManual cloud-quic route with managed-* ref is preserved!
	keptManualCloud, exists := loaded.Endpoints["manual-cloud-box"]
	if !exists {
		t.Fatal("manual cloud-quic endpoint with managed-* ref was deleted")
	}
	if route, ok := keptManualCloud.Routes["cloud"]; !ok || route.CredentialRef != "managed-manual-cloud" {
		t.Fatalf("manual cloud-quic route was damaged: %+v", keptManualCloud.Routes)
	}

	// Verify orphaned account credentials were deleted and offline/manual credentials survived.
	if _, err := credStore.Resolve("account-cloud-only"); err == nil {
		t.Fatal("account-cloud-only credential still exists")
	}
	if _, err := credStore.Resolve("account-merged-cloud"); err == nil {
		t.Fatal("account-merged-cloud credential still exists")
	}
	if survived, err := credStore.Resolve("pair-offline-direct"); err != nil || !survived.Ready() {
		t.Fatalf("offline direct credential was damaged: %+v err=%v", survived, err)
	}
	if survived, err := credStore.Resolve("managed-manual-cloud"); err != nil || !survived.Ready() {
		t.Fatalf("manual managed-* credential was damaged: %+v err=%v", survived, err)
	}

	// Idempotent second cleanup is a clean no-op.
	second, err := CleanupAccountState(context.Background(), CleanupOptions{
		Credentials:  credStore,
		RegistryPath: registryPath,
	})
	if err != nil || second.RemovedRoutes != 0 || len(second.RemovedEndpoints) != 0 || len(second.RemovedCredentials) != 0 {
		t.Fatalf("second cleanup = %+v err=%v", second, err)
	}
}

func TestCleanupAccountStateScansOrphanedAccountCredentialsWhenRegistryMissing(t *testing.T) {
	dir := t.TempDir()
	missingRegistry := filepath.Join(dir, "does-not-exist-endpoints.yaml")
	credStore := remoteauth.NewCredentialStore(filepath.Join(dir, "creds"))

	daemonPub, daemonPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	// 1. Orphaned account-* credential (even incomplete/awaiting pairing) -> must be deleted.
	if _, err := credStore.LoadOrCreateIdentity("account-orphaned-1", "ep-1", rand.Reader); err != nil {
		t.Fatal(err)
	}
	// 2. Unreferenced offline QR managed-* credential (no AccountRoute) -> must be preserved!
	qrCred, err := credStore.LoadOrCreateIdentity("managed-offline-qr", "ep-qr", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	qrGrant, err := remoteauth.Issue(daemonPriv, remoteauth.Claims{
		GrantID: "g-qr", IssuerDeviceID: "dev-qr", IssuerDeviceFingerprint: remoteauth.Fingerprint(daemonPub),
		SubjectKeyFingerprint: qrCred.Identity.Fingerprint, Policy: remoteauth.DefaultPersistentPolicy(),
		IssuedAt: now, NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour), RevocationID: "r-qr", Nonce: "n-qr",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := credStore.BindGrant("managed-offline-qr", qrGrant, remoteauth.Fingerprint(daemonPub), now, remoteauth.BindGrantOptions{}); err != nil {
		t.Fatal(err)
	}

	report, err := CleanupAccountState(context.Background(), CleanupOptions{
		Credentials:  credStore,
		RegistryPath: missingRegistry,
	})
	if err != nil {
		t.Fatalf("CleanupAccountState() with missing registry error = %v", err)
	}
	if !reflect.DeepEqual(report.RemovedCredentials, []string{"account-orphaned-1"}) {
		t.Fatalf("RemovedCredentials = %v, want [account-orphaned-1]", report.RemovedCredentials)
	}
	if _, err := credStore.Resolve("account-orphaned-1"); err == nil {
		t.Fatal("orphaned account-* credential was not removed")
	}
	if survived, err := credStore.Resolve("managed-offline-qr"); err != nil || !survived.Ready() {
		t.Fatalf("offline QR managed-* credential was unexpectedly removed: %+v err=%v", survived, err)
	}
}
