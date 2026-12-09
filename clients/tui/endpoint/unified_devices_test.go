package endpoint

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	accesscontract "github.com/anytty/anytty/access/contract"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/proto"
)

// unifiedTestEndpoint is one endpoint of a test endpoints.yaml.
type unifiedTestEndpoint struct {
	ID       string
	Label    string
	Socket   string
	Identity clientendpoint.DaemonIdentity
	Direct   []string
	Managed  string
}

// writeUnifiedTestRegistry writes a normalized CLI-owned registry fixture with
// local, direct and optional managed routes. It is the single local truth the
// unified catalog reads.
func writeUnifiedTestRegistry(t *testing.T, path string, endpoints ...unifiedTestEndpoint) string {
	t.Helper()
	if len(endpoints) == 0 {
		t.Fatal("unified registry fixture needs at least one endpoint")
	}
	registry := clientendpoint.Registry{Version: clientendpoint.RegistryVersion, Endpoints: make(map[clientendpoint.EndpointID]clientendpoint.Endpoint, len(endpoints))}
	for _, entry := range endpoints {
		id := clientendpoint.EndpointID(entry.ID)
		label := entry.Label
		if strings.TrimSpace(label) == "" {
			label = entry.ID
		}
		target := clientendpoint.Endpoint{
			ID: id, Label: label, LabelSource: clientendpoint.SourceManual, ConnectMode: clientendpoint.ConnectAuto,
			Enabled: true, DaemonIdentity: entry.Identity, Routes: map[clientendpoint.RouteID]clientendpoint.AccessRoute{},
		}
		if entry.Socket != "" {
			target.Routes["local"] = clientendpoint.AccessRoute{
				ID: "local", Kind: clientendpoint.RouteLocalUnix, Enabled: true,
				Source: clientendpoint.SourceManual, PolicySource: clientendpoint.SourceManual, Socket: entry.Socket,
			}
		}
		if len(entry.Direct) > 0 {
			target.Routes["direct"] = clientendpoint.AccessRoute{
				ID: "direct", Kind: clientendpoint.RouteDirectQUIC, Enabled: true,
				Source: clientendpoint.SourceManual, PolicySource: clientendpoint.SourceManual,
				SignalingAddresses: append([]string(nil), entry.Direct...), ICETCPAddresses: append([]string(nil), entry.Direct...),
			}
		}
		if entry.Managed != "" {
			target.Routes["cloud"] = clientendpoint.AccessRoute{
				ID: "cloud", Kind: clientendpoint.RouteCloudQUIC, Enabled: true,
				Source: clientendpoint.SourceManual, PolicySource: clientendpoint.SourceManual,
				TargetDeviceID: entry.Identity.DeviceID, CredentialRef: entry.Managed,
				RelayMode: clientendpoint.RelayAuto, RelayTransport: clientendpoint.RelayTransportTCP,
			}
		}
		registry.Endpoints[id] = target
	}
	registry.Default = clientendpoint.EndpointID(endpoints[0].ID)
	if err := clientendpoint.Save(path, registry); err != nil {
		t.Fatalf("save unified registry fixture: %v", err)
	}
	return path
}

func unifiedTestManagedDaemon(daemonID, label string, identity clientendpoint.DaemonIdentity, state cloudv1.DaemonState, online bool) *cloudv1.ManagedDaemon {
	managed := &cloudv1.ManagedDaemon{
		Daemon: &cloudv1.DaemonRecord{
			DaemonId: daemonID, AccountId: "account-unified", DisplayName: label, DeviceId: identity.DeviceID,
			DeviceFingerprint: identity.DeviceFingerprint, State: state,
		},
		Runtime: &cloudv1.DaemonRuntimeProjection{Online: online},
	}
	if online {
		managed.EdgeLocator = &cloudv1.EdgeLocator{EdgeId: "edge-unified", Name: "Unified Edge", Region: "test"}
	}
	return managed
}

func unifiedTestSession(origin, accessToken string, now time.Time) account.Session {
	return account.Session{
		SchemaVersion: account.SessionSchemaVersion, ControllerOrigin: origin,
		Profile:     account.Profile{AccountID: "account-unified", Email: "unified@example.com"},
		AccessToken: accessToken, AccessExpiresAt: now.Add(time.Hour),
		RefreshID: "refresh-unified", RefreshToken: []byte("refresh-token-unified"), RefreshExpiresAt: now.Add(24 * time.Hour),
		UpdatedAt: now,
	}
}

func writeUnifiedTestSession(t *testing.T, path string, session account.Session) string {
	t.Helper()
	if err := account.SaveSession(path, session); err != nil {
		t.Fatalf("save unified session fixture: %v", err)
	}
	return path
}

func unifiedDevicesByID(list UnifiedDeviceList) map[string]UnifiedDevice {
	byID := make(map[string]UnifiedDevice, len(list.Devices))
	for _, device := range list.Devices {
		byID[device.EndpointID] = device
	}
	return byID
}

// assertUnifiedDeviceListsEqual compares the public projection only. The list
// intentionally carries an unexported local snapshot with function seams, so a
// whole-struct reflect.DeepEqual would compare closure pointers instead of
// product state.
func assertUnifiedDeviceListsEqual(t *testing.T, first, second UnifiedDeviceList) {
	t.Helper()
	if first.Cloud != second.Cloud || first.AccountSessionAvailable != second.AccountSessionAvailable ||
		first.CloudDetail != second.CloudDetail || !reflect.DeepEqual(first.CloudQuota, second.CloudQuota) ||
		!reflect.DeepEqual(first.Warnings, second.Warnings) {
		t.Fatalf("list metadata differs:\nfirst=%+v\nsecond=%+v", first, second)
	}
	if len(first.Devices) != len(second.Devices) {
		t.Fatalf("device counts differ: %d vs %d", len(first.Devices), len(second.Devices))
	}
	for index := range first.Devices {
		left, right := first.Devices[index], second.Devices[index]
		if left.EndpointID != right.EndpointID || left.Label != right.Label || left.Identity != right.Identity ||
			left.NeedsAccountPair != right.NeedsAccountPair || left.Quota != right.Quota ||
			left.CloudDetail != right.CloudDetail || !reflect.DeepEqual(left.Reachability, right.Reachability) {
			t.Fatalf("device %d differs:\nfirst=%+v\nsecond=%+v", index, left, right)
		}
		if (left.LocalConfig == nil) != (right.LocalConfig == nil) ||
			(left.LocalConfig != nil && !reflect.DeepEqual(*left.LocalConfig, *right.LocalConfig)) {
			t.Fatalf("device %d local config differs:\nfirst=%+v\nsecond=%+v", index, left.LocalConfig, right.LocalConfig)
		}
		if (left.CloudDaemon == nil) != (right.CloudDaemon == nil) ||
			(left.CloudDaemon != nil && !proto.Equal(left.CloudDaemon, right.CloudDaemon)) {
			t.Fatalf("device %d Cloud metadata differs:\nfirst=%+v\nsecond=%+v", index, left.CloudDaemon, right.CloudDaemon)
		}
	}
}

// T1: no account session means local devices only, zero Cloud fetches and no
// login wall. The loader returns a normal list, not an authentication error.
func TestUnifiedDevicesUnauthenticatedReturnsLocalOnlyWithoutCloudCalls(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local-dev", Label: "Local Dev", Socket: "/tmp/unified-local.sock"})

	cloudCalls := 0
	catalog := func(context.Context, account.Session) (CloudCatalog, error) {
		cloudCalls++
		return CloudCatalog{Route: accesscontract.CloudRouteReady}, nil
	}
	options := UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   filepath.Join(dir, "cloud_account.json"),
		CloudCatalog:  catalog,
	}
	list := LoadUnifiedDevices(t.Context(), options)
	if cloudCalls != 0 {
		t.Fatalf("unauthenticated load performed %d Cloud catalog calls, want 0", cloudCalls)
	}
	if list.AccountSessionAvailable {
		t.Fatal("unauthenticated load reported an account session")
	}
	if list.Cloud != accesscontract.CloudRouteUnauthenticated {
		t.Fatalf("Cloud state = %q, want unauthenticated", list.Cloud)
	}
	if len(list.Devices) != 1 {
		t.Fatalf("devices = %+v, want the single local device", list.Devices)
	}
	device := list.Devices[0]
	if device.EndpointID != "local-dev" || device.LocalConfig == nil || device.CloudDaemon != nil {
		t.Fatalf("local device = %+v, want local-only", device)
	}
	if !device.Reachability.Local || !device.Reachability.Reachable {
		t.Fatalf("local reachability = %+v, want reachable local-unix", device.Reachability)
	}
	if device.Quota != accesscontract.CloudRouteUnauthenticated {
		t.Fatalf("device quota = %q, want unauthenticated", device.Quota)
	}
	if len(list.Warnings) != 0 {
		t.Fatalf("warnings = %q, want none", list.Warnings)
	}
}

// The first-paint loader must stay network-free even when a session exists.
func TestUnifiedDevicesLocalNeverLoadsCloud(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "studio", Label: "Studio", Socket: "/tmp/studio.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", now))

	cloudCalls := 0
	list := LoadUnifiedDevicesLocal(UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
		CloudCatalog: func(context.Context, account.Session) (CloudCatalog, error) {
			cloudCalls++
			return CloudCatalog{}, nil
		},
	})
	if cloudCalls != 0 {
		t.Fatalf("local loader performed %d Cloud calls, want 0", cloudCalls)
	}
	if !list.AccountSessionAvailable || list.Cloud != accesscontract.CloudRouteDegraded {
		t.Fatalf("local list cloud = %q available=%v, want degraded/pending", list.Cloud, list.AccountSessionAvailable)
	}
	if len(list.Devices) != 1 || list.Devices[0].LocalConfig == nil {
		t.Fatalf("local devices = %+v", list.Devices)
	}
}

// T2: the same pinned DaemonIdentity in endpoints.yaml and the account list is
// one device; local routes, IDs, labels and identity survive, and a matching
// display label alone never merges two different identities.
func TestUnifiedDevicesMergeByDaemonIdentityPreservesLocalRoutes(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	identity := clientendpoint.DaemonIdentity{DeviceID: "device-studio", DeviceFingerprint: "ed25519-sha256:studio"}
	otherIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-other", DeviceFingerprint: "ed25519-sha256:other"}
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "studio", Label: "Studio", Socket: "/tmp/studio.sock", Identity: identity, Direct: []string{"192.0.2.10:41120"}},
		unifiedTestEndpoint{ID: "other", Label: "Other", Socket: "/tmp/other.sock"})
	before, err := os.ReadFile(registry)
	if err != nil {
		t.Fatal(err)
	}
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", now))
	catalog := func(context.Context, account.Session) (CloudCatalog, error) {
		return CloudCatalog{
			Route: accesscontract.CloudRouteReady,
			Daemons: []*cloudv1.ManagedDaemon{
				unifiedTestManagedDaemon("daemon-studio", "Cloud Studio", identity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
				// Same display label as the local "Studio" endpoint, but a
				// different pinned identity: it must stay a separate device.
				unifiedTestManagedDaemon("daemon-other", "Studio", otherIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
			},
		}, nil
	}
	options := UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
		CloudCatalog:  catalog,
	}
	local := LoadUnifiedDevicesLocal(options)
	if len(local.Devices) != 2 || local.Cloud != accesscontract.CloudRouteDegraded {
		t.Fatalf("first-paint list = %+v, want local-only/degraded", local)
	}
	list := RefreshUnifiedDevicesCloud(t.Context(), local)
	if len(list.Devices) != 3 {
		t.Fatalf("devices = %+v, want studio, other and one Cloud-only device", list.Devices)
	}
	byID := unifiedDevicesByID(list)
	studio, ok := byID["studio"]
	if !ok {
		t.Fatalf("merged device missing: %+v", list.Devices)
	}
	if studio.Label != "Studio" || studio.Identity != identity {
		t.Fatalf("merged label/identity = %q/%+v, want the local values", studio.Label, studio.Identity)
	}
	if studio.LocalConfig == nil || studio.LocalConfig.Socket != "/tmp/studio.sock" {
		t.Fatalf("merged local config = %+v, want the local-unix route", studio.LocalConfig)
	}
	if studio.CloudDaemon == nil || studio.CloudDaemon.GetDaemon().GetDaemonId() != "daemon-studio" {
		t.Fatalf("merged Cloud metadata = %+v", studio.CloudDaemon)
	}
	if studio.NeedsAccountPair {
		t.Fatal("a locally merged device must not require account pairing")
	}
	if !studio.Reachability.Local || !studio.Reachability.LAN || !studio.Reachability.Reachable {
		t.Fatalf("merged reachability = %+v, want local+LAN reachable", studio.Reachability)
	}
	cloudOnly, ok := byID["daemon-other"]
	if !ok || cloudOnly.LocalConfig != nil || !cloudOnly.CloudOnly() || !cloudOnly.NeedsAccountPair {
		t.Fatalf("label-only match merged identities: %+v", cloudOnly)
	}
	after, err := os.ReadFile(registry)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("unified load modified the CLI-owned endpoints.yaml")
	}
}

// T4: quota/degraded only disables the Cloud route. Local/LAN remain reachable,
// a Cloud-only device is not a local offline, and no registry/credential/pool
// state is written.
func TestUnifiedDevicesCloudQuotaOnlyDegradesCloudRoute(t *testing.T) {
	for _, state := range []accesscontract.CloudRouteState{
		accesscontract.CloudRouteQuotaLimited, accesscontract.CloudRouteDegraded,
	} {
		t.Run(string(state), func(t *testing.T) {
			dir := t.TempDir()
			now := time.Now().UTC()
			localIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-local", DeviceFingerprint: "ed25519-sha256:local"}
			cloudOnlyIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-cloud", DeviceFingerprint: "ed25519-sha256:cloud"}
			registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
				unifiedTestEndpoint{ID: "studio", Label: "Studio", Socket: "/tmp/studio.sock", Identity: localIdentity, Direct: []string{"192.0.2.10:41120"}})
			before, err := os.ReadFile(registry)
			if err != nil {
				t.Fatal(err)
			}
			sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
				unifiedTestSession("https://cloud.example", "access-token", now))
			credentialDir := filepath.Join(dir, "credentials")
			detail := "AnyTTY Cloud route is degraded for the test"
			catalog := func(context.Context, account.Session) (CloudCatalog, error) {
				return CloudCatalog{
					Route: state, Detail: detail,
					Daemons: []*cloudv1.ManagedDaemon{
						unifiedTestManagedDaemon("daemon-local", "Studio Cloud", localIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
						unifiedTestManagedDaemon("daemon-cloud", "Cloud Only", cloudOnlyIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
					},
				}, nil
			}
			list := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
				RegistryPaths: []string{registry},
				CredentialDir: credentialDir,
				SessionPath:   sessionPath,
				Now:           func() time.Time { return now },
				CloudCatalog:  catalog,
			})
			if list.Cloud != state || list.CloudDetail != detail {
				t.Fatalf("list cloud = %q/%q, want %q/%q", list.Cloud, list.CloudDetail, state, detail)
			}
			if !list.AccountSessionAvailable {
				t.Fatal("session should remain available during a route-only degradation")
			}
			byID := unifiedDevicesByID(list)
			studio := byID["studio"]
			if !studio.Reachability.Local || !studio.Reachability.LAN || !studio.Reachability.Reachable {
				t.Fatalf("local/LAN reachability = %+v, want reachable", studio.Reachability)
			}
			if studio.Quota != state || studio.CloudDetail != detail {
				t.Fatalf("local device quota = %q/%q", studio.Quota, studio.CloudDetail)
			}
			cloudOnly := byID["daemon-cloud"]
			if !cloudOnly.CloudOnly() || cloudOnly.LocalConfig != nil {
				t.Fatalf("Cloud-only device = %+v, want no local config", cloudOnly)
			}
			if cloudOnly.Reachability.Reachable {
				t.Fatalf("Cloud-only device was reported as locally reachable: %+v", cloudOnly.Reachability)
			}
			if cloudOnly.Reachability.CloudUsable() || cloudOnly.Reachability.AnyRouteAvailable() {
				t.Fatalf("Cloud route usable under %q: %+v", state, cloudOnly.Reachability)
			}
			if cloudOnly.LocalOffline() {
				t.Fatalf("Cloud-only device was reported as locally offline: %+v", cloudOnly)
			}
			if studio.LocalOffline() {
				t.Fatalf("local+LAN device was reported offline under %q: %+v", state, studio)
			}
			if cloudOnly.CloudDetail != detail {
				t.Fatalf("Cloud-only detail = %q, want %q", cloudOnly.CloudDetail, detail)
			}
			after, err := os.ReadFile(registry)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatal("degraded Cloud read modified the local registry")
			}
			if _, err := os.Stat(credentialDir); !os.IsNotExist(err) {
				t.Fatalf("degraded Cloud read wrote credential state: %v", err)
			}
		})
	}
}

// T5: deterministic sorting and de-duplication plus non-fatal, de-duplicated
// warnings for duplicate identities, missing pins and endpoint-ID collisions.
func TestUnifiedDevicesDeterministicSortingDeduplicationAndWarnings(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	alphaIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-alpha", DeviceFingerprint: "ed25519-sha256:alpha"}
	betaIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-beta", DeviceFingerprint: "ed25519-sha256:beta"}
	zuluIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-zulu", DeviceFingerprint: "ed25519-sha256:zulu"}
	cloudOnlyIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-mango", DeviceFingerprint: "ed25519-sha256:mango"}
	collisionIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-collision", DeviceFingerprint: "ed25519-sha256:collision"}
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "zulu", Label: "Zulu", Socket: "/tmp/zulu.sock", Identity: zuluIdentity},
		unifiedTestEndpoint{ID: "alpha", Label: "alpha", Socket: "/tmp/alpha.sock", Identity: alphaIdentity},
		unifiedTestEndpoint{ID: "Beta", Label: "Beta", Socket: "/tmp/beta.sock", Identity: betaIdentity})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", now))
	catalog := func(context.Context, account.Session) (CloudCatalog, error) {
		return CloudCatalog{
			Route: accesscontract.CloudRouteReady,
			Daemons: []*cloudv1.ManagedDaemon{
				unifiedTestManagedDaemon("d2", "Alpha Cloud Duplicate", alphaIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
				unifiedTestManagedDaemon("d1", "Alpha Cloud", alphaIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
				unifiedTestManagedDaemon("m1", "Mango", cloudOnlyIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
				unifiedTestManagedDaemon("m2", "Mango Duplicate", cloudOnlyIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
				unifiedTestManagedDaemon("broken", "Broken", clientendpoint.DaemonIdentity{}, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
				// Same daemon ID as the local "alpha" endpoint with another
				// identity: must be renamed, never overwrite the local pin.
				unifiedTestManagedDaemon("alpha", "Nectar", collisionIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
			},
		}, nil
	}
	options := UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
		CloudCatalog:  catalog,
	}
	first := LoadUnifiedDevices(t.Context(), options)
	second := LoadUnifiedDevices(t.Context(), options)
	assertUnifiedDeviceListsEqual(t, first, second)
	labels := make([]string, 0, len(first.Devices))
	for _, device := range first.Devices {
		labels = append(labels, device.Label)
	}
	wantLabels := []string{"alpha", "Beta", "Mango", "Nectar", "Zulu"}
	if !reflect.DeepEqual(labels, wantLabels) {
		t.Fatalf("device order = %v, want %v", labels, wantLabels)
	}
	byID := unifiedDevicesByID(first)
	if _, ok := byID["alpha"]; !ok {
		t.Fatalf("local alpha endpoint was lost: %+v", first.Devices)
	}
	if _, ok := byID["cloud-alpha"]; !ok {
		t.Fatalf("colliding Cloud daemon was not renamed: %+v", first.Devices)
	}
	joined := strings.Join(first.Warnings, "\n")
	for _, want := range []string{"repeats the pool identity", "has no pinned device identity", "already exists with a different identity"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("warnings = %q, want %q", first.Warnings, want)
		}
	}
	seen := map[string]bool{}
	for _, warning := range first.Warnings {
		if seen[warning] {
			t.Fatalf("duplicate warning %q in %q", warning, first.Warnings)
		}
		seen[warning] = true
	}
	if len(first.Devices) != 5 {
		t.Fatalf("device count = %d, want 5: %+v", len(first.Devices), first.Devices)
	}
}

func TestPreSyncUnifiedDevicesTriggersOnlyForOnlineUnpairedAndReusesDaemonList(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	localIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-local", DeviceFingerprint: "ed25519-sha256:local"}
	cloudOnlyIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-cloud", DeviceFingerprint: "ed25519-sha256:cloud"}
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "studio", Label: "Studio", Socket: "/tmp/studio.sock", Identity: localIdentity})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", now))

	daemons := []*cloudv1.ManagedDaemon{
		unifiedTestManagedDaemon("daemon-cloud", "Cloud Box", cloudOnlyIdentity, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true),
	}
	var syncCalls int
	var gotDaemonCount int
	options := UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
		CloudCatalog: func(context.Context, account.Session) (CloudCatalog, error) {
			return CloudCatalog{Route: accesscontract.CloudRouteReady, Daemons: daemons}, nil
		},
		PreSync: func(ctx context.Context, opts accountpairing.SyncOptions) (accountpairing.SyncReport, error) {
			syncCalls++
			if opts.ListDaemons == nil {
				t.Fatal("PreSync did not pass cached ListDaemons")
			}
			resp, err := opts.ListDaemons(ctx, opts.AccessToken)
			if err != nil {
				return accountpairing.SyncReport{}, err
			}
			gotDaemonCount = len(resp.GetDaemons())
			return accountpairing.SyncReport{PairedDaemonIDs: []string{"daemon-cloud"}}, nil
		},
	}

	list := LoadUnifiedDevices(t.Context(), options)
	if !UnifiedDevicesNeedPreSync(list) {
		t.Fatal("expected UnifiedDevicesNeedPreSync = true for online Cloud-only daemon")
	}
	report, ran := PreSyncUnifiedDevices(t.Context(), list)
	if !ran || syncCalls != 1 || gotDaemonCount != 1 || len(report.PairedDaemonIDs) != 1 {
		t.Fatalf("PreSyncUnifiedDevices = ran:%v calls:%d daemons:%d report:%+v", ran, syncCalls, gotDaemonCount, report)
	}

	// Degraded Cloud must not trigger pre-sync.
	degraded := list
	degraded.Cloud = accesscontract.CloudRouteDegraded
	if UnifiedDevicesNeedPreSync(degraded) {
		t.Fatal("degraded Cloud must not need pre-sync")
	}
	if _, ranDegraded := PreSyncUnifiedDevices(t.Context(), degraded); ranDegraded {
		t.Fatal("PreSyncUnifiedDevices unexpectedly ran while degraded")
	}
}
