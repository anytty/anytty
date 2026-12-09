package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/account"
	accesscontract "github.com/anytty/anytty/access/contract"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/clients/tui/endpoint"
	"github.com/anytty/anytty/clients/tui/pty"
	"github.com/anytty/anytty/clients/tui/runtime"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	wire "github.com/anytty/anytty/proto/ui"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// unifiedHostRegistryEndpoint builds one enabled endpoint with optional local,
// direct and SSH routes for the host-level D3 projections.
func unifiedHostRegistryEndpoint(id, label string, identity clientendpoint.DaemonIdentity, socket string, direct, ssh []string) clientendpoint.Endpoint {
	target := hostRegistryEndpoint(id, label, socket)
	target.DaemonIdentity = identity
	if socket == "" {
		delete(target.Routes, "local")
	}
	if len(direct) > 0 {
		target.Routes["direct"] = clientendpoint.AccessRoute{
			ID: "direct", Kind: clientendpoint.RouteDirectQUIC, Enabled: true,
			Source: clientendpoint.SourceManual, PolicySource: clientendpoint.SourceManual,
			SignalingAddresses: append([]string(nil), direct...), ICETCPAddresses: append([]string(nil), direct...),
		}
	}
	if len(ssh) > 0 {
		host := "192.0.2.20"
		if len(ssh) > 1 {
			host = ssh[0]
		}
		target.Routes["ssh"] = clientendpoint.AccessRoute{
			ID: "ssh", Kind: clientendpoint.RouteSSHTCP, Enabled: true,
			Source: clientendpoint.SourceManual, PolicySource: clientendpoint.SourceManual,
			Host: host, RemoteSignalingAddress: ssh[0], RemoteICETCPAddress: ssh[len(ssh)-1],
		}
	}
	return target
}

func unifiedHostManagedDaemon(daemonID, label string, identity clientendpoint.DaemonIdentity) *cloudv1.ManagedDaemon {
	return &cloudv1.ManagedDaemon{
		Daemon: &cloudv1.DaemonRecord{
			DaemonId: daemonID, AccountId: "account-unified", DisplayName: label,
			DeviceId: identity.DeviceID, DeviceFingerprint: identity.DeviceFingerprint,
			State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
		},
		Runtime:     &cloudv1.DaemonRuntimeProjection{Online: true},
		EdgeLocator: &cloudv1.EdgeLocator{EdgeId: "edge-unified", Name: "Unified Edge", Region: "test"},
	}
}

func unifiedHostSession(t *testing.T, path string, now time.Time) {
	t.Helper()
	if err := account.SaveSession(path, account.Session{
		SchemaVersion:    account.SessionSchemaVersion,
		ControllerOrigin: "https://cloud.example",
		Profile:          account.Profile{AccountID: "account-unified", Email: "unified@example.com"},
		AccessToken:      "access-token", AccessExpiresAt: now.Add(time.Hour),
		RefreshID: "refresh-unified", RefreshToken: []byte("refresh-token"),
		RefreshExpiresAt: now.Add(24 * time.Hour), UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save unified session: %v", err)
	}
}

func unifiedHostManager(t *testing.T) *endpoint.Manager {
	t.Helper()
	mgr := endpoint.NewManager(endpoint.Options{
		RegistryPath: filepath.Join(t.TempDir(), "missing.yaml"),
		DialTimeout:  20 * time.Millisecond, CallTimeout: 50 * time.Millisecond,
	})
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr
}

func unifiedSourceByID(host *Host, id string) *pb.Source {
	items, _ := host.snapshotSources()
	for _, source := range items {
		if source.GetId() == id {
			return source
		}
	}
	return nil
}

// T1: no account session means the local/paired list paints normally, the
// host never starts a Cloud refresh, and no login prompt/notice appears.
func TestHostUnifiedDevicesUnauthenticatedStaysLocalFirst(t *testing.T) {
	dir := t.TempDir()
	registry := writeHostRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		hostRegistryEndpoint("local-dev", "Local Dev", filepath.Join(dir, "local.sock")),
		hostRegistryEndpoint("paired-dev", "Paired Dev", filepath.Join(dir, "paired.sock")))
	mgr := unifiedHostManager(t)
	var cloudCalls atomic.Int32
	var logs logCollector
	host := NewHost(Options{
		Endpoints: mgr, RegistryPaths: []string{registry}, UnifiedDevices: true,
		UnifiedDeviceOptions: endpoint.UnifiedDeviceOptions{
			CredentialDir: filepath.Join(dir, "credentials"),
			SessionPath:   filepath.Join(dir, "missing-session.json"),
		},
		UnifiedDevicesCloud: func(context.Context, endpoint.UnifiedDeviceList) endpoint.UnifiedDeviceList {
			cloudCalls.Add(1)
			return endpoint.UnifiedDeviceList{}
		},
		Logf: logs.logf,
	})
	t.Cleanup(func() { _ = host.endpoints.Close() })

	time.Sleep(50 * time.Millisecond)
	if got := cloudCalls.Load(); got != 0 {
		t.Fatalf("unauthenticated startup performed %d Cloud refreshes, want 0", got)
	}
	list, ok := host.unifiedSnapshot()
	if !ok || list.Cloud != accesscontract.CloudRouteUnauthenticated {
		t.Fatalf("unified snapshot = %+v ok=%v, want unauthenticated", list.Cloud, ok)
	}
	for _, name := range []string{"local-dev", "paired-dev"} {
		if kind, ok := mgr.Kind(name); !ok || kind != endpoint.KindDaemon {
			t.Fatalf("local endpoint %q not registered (kind=%q ok=%v)", name, kind, ok)
		}
		source := unifiedSourceByID(host, "endpoint:"+name)
		if source == nil {
			t.Fatalf("missing endpoint source for %q", name)
		}
		if got := source.GetTags()[wire.SourceTagDeviceStatus]; got != "local" {
			t.Fatalf("device %q status=%q, want local", name, got)
		}
		if source.GetTags()[wire.SourceTagDeviceNeedsAccountPair] != "false" {
			t.Fatalf("local device %q marked as needing pairing: %v", name, source.GetTags())
		}
	}
	if cloud := unifiedSourceByID(host, "cloud:account"); cloud == nil || cloud.GetTags()[wire.SourceTagCloudRoute] != "unauthenticated" {
		t.Fatalf("cloud status source = %+v, want unauthenticated", cloud)
	}
	if text := strings.ToLower(logs.String()); strings.Contains(text, "login required") || strings.Contains(text, "sign in to continue") {
		t.Fatalf("unauthenticated startup produced a login wall notice: %s", logs.String())
	}
}

// T2: the same pinned DaemonIdentity from the local registry and the account
// list is one device; the local route/config survives a Cloud refresh and no
// duplicate Cloud-only row is synthesized.
func TestHostUnifiedDevicesMergesSameIdentityWithoutDuplicate(t *testing.T) {
	dir := t.TempDir()
	identity := clientendpoint.DaemonIdentity{DeviceID: "device-studio", DeviceFingerprint: "ed25519-sha256:studio"}
	registry := writeHostRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedHostRegistryEndpoint("studio", "Studio", identity, filepath.Join(dir, "studio.sock"), nil, nil))
	mgr := unifiedHostManager(t)
	list := endpoint.UnifiedDeviceList{
		Devices: []endpoint.UnifiedDevice{{
			EndpointID: "studio", Label: "Studio", Identity: identity,
			LocalConfig: &endpoint.Config{Name: "studio", Label: "Studio", Kind: endpoint.KindDaemon, ConnectMode: endpoint.ConnectLocalUnix, Socket: filepath.Join(dir, "studio.sock")},
			CloudDaemon: unifiedHostManagedDaemon("daemon-studio", "Studio Cloud", identity),
			Quota:       accesscontract.CloudRouteReady,
			Reachability: clientendpoint.EndpointReachability{
				EndpointID: "studio", CloudRoute: accesscontract.CloudRouteReady,
				Local: true, Cloud: true, Reachable: true,
			},
		}},
		Cloud: accesscontract.CloudRouteReady, AccountSessionAvailable: true,
	}
	refreshed := make(chan struct{})
	host := NewHost(Options{
		Endpoints: mgr, RegistryPaths: []string{registry}, UnifiedDevices: true,
		UnifiedDevicesLocal: func(endpoint.UnifiedDeviceOptions) endpoint.UnifiedDeviceList { return list },
		UnifiedDevicesCloud: func(context.Context, endpoint.UnifiedDeviceList) endpoint.UnifiedDeviceList {
			close(refreshed)
			return list
		},
	})
	t.Cleanup(func() { _ = host.endpoints.Close() })
	select {
	case <-refreshed:
	case <-time.After(2 * time.Second):
		t.Fatal("Cloud refresh seam was not called")
	}
	waitFor(t, "cloud refresh merge", func() bool {
		snapshot, _ := host.unifiedSnapshot()
		return snapshot.Cloud == accesscontract.CloudRouteReady
	})
	items, _ := host.snapshotSources()
	count := 0
	for _, source := range items {
		if source.GetKind() != wire.SourceKindEndpoint || source.GetEndpoint() != "studio" {
			continue
		}
		count++
		if source.GetTags()[wire.SourceTagDeviceStatus] != "paired" {
			t.Fatalf("merged device tags = %v, want paired", source.GetTags())
		}
	}
	if count != 1 {
		t.Fatalf("studio endpoint rows = %d, want one merged row", count)
	}
	cfg, ok := mgr.Config("studio")
	if !ok || cfg.Socket != filepath.Join(dir, "studio.sock") {
		t.Fatalf("local route was replaced by the Cloud merge: %+v ok=%v", cfg, ok)
	}
	device, ok := host.unifiedDevice("studio")
	if !ok || device.CloudOnly() || device.NeedsAccountPair || device.LocalConfig == nil {
		t.Fatalf("merged device = %+v ok=%v, want local+Cloud without pairing", device, ok)
	}
}

// T3: selecting a Cloud-only device triggers exactly one Pair flow and
// registers the returned LocalConfig with the existing Manager. A second
// selection (or a standard terminal.create) never calls Pair again.
func TestHostUnifiedPairOnSelectionIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	identity := clientendpoint.DaemonIdentity{DeviceID: "device-cloud", DeviceFingerprint: "ed25519-sha256:cloud"}
	cloudDevice := endpoint.UnifiedDevice{
		EndpointID: "cloud-one", Label: "Cloud One", Identity: identity,
		CloudDaemon:      unifiedHostManagedDaemon("daemon-cloud-one", "Cloud One", identity),
		NeedsAccountPair: true, Quota: accesscontract.CloudRouteReady,
		Reachability: clientendpoint.EndpointReachability{EndpointID: "cloud-one", CloudRoute: accesscontract.CloudRouteReady, Cloud: true},
	}
	list := endpoint.UnifiedDeviceList{
		Devices: []endpoint.UnifiedDevice{cloudDevice}, Cloud: accesscontract.CloudRouteReady, AccountSessionAvailable: true,
	}
	var pairCalls atomic.Int32
	pairedConfig := endpoint.Config{
		Name: "cloud-one", Label: "Cloud One", Kind: endpoint.KindDaemon,
		ConnectMode: endpoint.ConnectLocalUnix, Socket: filepath.Join(dir, "cloud-one.sock"),
	}
	mgr := unifiedHostManager(t)
	host := NewHost(Options{
		Endpoints: mgr, RegistryPaths: []string{filepath.Join(dir, "missing.yaml")}, UnifiedDevices: true,
		UnifiedDevicesLocal: func(endpoint.UnifiedDeviceOptions) endpoint.UnifiedDeviceList { return list },
		UnifiedDevicesCloud: func(context.Context, endpoint.UnifiedDeviceList) endpoint.UnifiedDeviceList { return list },
		UnifiedPairDevice: func(_ context.Context, device endpoint.UnifiedDevice, options endpoint.PairingOptions) (endpoint.UnifiedDevice, error) {
			pairCalls.Add(1)
			if !device.NeedsAccountPair {
				return endpoint.UnifiedDevice{}, fmt.Errorf("Pair called for an already paired device: %+v", device)
			}
			refreshed := device
			refreshed.LocalConfig = &pairedConfig
			refreshed.NeedsAccountPair = false
			refreshed.Reachability = clientendpoint.EndpointReachability{
				EndpointID: device.EndpointID, CloudRoute: accesscontract.CloudRouteReady,
				Local: true, Cloud: true, Reachable: true,
			}
			_ = options
			return refreshed, nil
		},
	})
	t.Cleanup(func() { _ = host.endpoints.Close() })
	host.session = runtime.NewSession(runtime.Options{ViewID: "v", Cols: 80, Rows: 24}, bytes.NewReader(nil), io.Discard)

	pairRequest := runtime.Request{Epoch: 1, RequestID: 1, Method: runtime.Method{Name: "endpoint.pair"}, Params: &pb.MethodParams{Endpoint: "cloud-one"}}
	if _, pending := host.gate.Handle(pairRequest); !pending {
		t.Fatal("endpoint.pair must be asynchronous so local endpoints stay usable")
	}
	waitFor(t, "first pairing starts", func() bool { return pairCalls.Load() == 1 })
	waitFor(t, "first pairing completes", func() bool { return host.session.Pending() == 0 })
	if got := pairCalls.Load(); got != 1 {
		t.Fatalf("first selection Pair calls = %d, want 1", got)
	}
	if kind, ok := mgr.Kind("cloud-one"); !ok || kind != endpoint.KindDaemon {
		t.Fatalf("paired device not registered (kind=%q ok=%v)", kind, ok)
	}
	if device, ok := host.unifiedDevice("cloud-one"); !ok || device.NeedsAccountPair || device.LocalConfig == nil {
		t.Fatalf("catalog after pairing = %+v ok=%v", device, ok)
	}

	pairRequest.RequestID = 2
	if _, pending := host.gate.Handle(pairRequest); !pending {
		t.Fatal("second endpoint.pair must still be asynchronous")
	}
	time.Sleep(20 * time.Millisecond)
	waitFor(t, "second selection completes", func() bool { return host.session.Pending() == 0 })
	if got := pairCalls.Load(); got != 1 {
		t.Fatalf("second selection repeated Pair: %d calls", got)
	}

	create := runtime.Request{Epoch: 1, RequestID: 3, Method: runtime.Method{Name: "terminal.create"}, Params: &pb.MethodParams{Endpoint: "cloud-one"}}
	if _, pending := host.gate.Handle(create); !pending {
		t.Fatal("standard terminal.create on a daemon endpoint must be asynchronous")
	}
	time.Sleep(20 * time.Millisecond)
	waitFor(t, "standard connection completes", func() bool { return host.session.Pending() == 0 })
	if got := pairCalls.Load(); got != 1 {
		t.Fatalf("standard connection path called Pair: %d calls", got)
	}
}

// T4: a quota-limited/expired Cloud refresh never blocks first paint, never
// rewrites the local registry/socket, and leaves local/LAN/SSH reachable bits
// true while only the Cloud route carries the degraded state.
func TestHostUnifiedCloudQuotaOnlyDegradesCloudRoute(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	localIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-local", DeviceFingerprint: "ed25519-sha256:local"}
	lanIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-lan", DeviceFingerprint: "ed25519-sha256:lan"}
	sshIdentity := clientendpoint.DaemonIdentity{DeviceID: "device-ssh", DeviceFingerprint: "ed25519-sha256:ssh"}
	registry := writeHostRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedHostRegistryEndpoint("desk", "Desk", localIdentity, filepath.Join(dir, "desk.sock"), nil, nil),
		unifiedHostRegistryEndpoint("lan", "LAN", lanIdentity, "", []string{"192.0.2.10:41120"}, nil),
		unifiedHostRegistryEndpoint("ssh", "SSH", sshIdentity, "", nil, []string{"192.0.2.20:41121"}))
	sessionPath := filepath.Join(dir, "cloud_account.json")
	unifiedHostSession(t, sessionPath, now)
	mgr := unifiedHostManager(t)
	cloudLoaded := make(chan struct{}, 1)
	host := NewHost(Options{
		Endpoints: mgr, RegistryPaths: []string{registry}, UnifiedDevices: true,
		NewPTY: func(pty.Config) pty.PTY { return newFakePTY() },
		UnifiedDeviceOptions: endpoint.UnifiedDeviceOptions{
			CredentialDir: filepath.Join(dir, "credentials"), SessionPath: sessionPath,
			Now: func() time.Time { return now },
			CloudCatalog: func(context.Context, account.Session) (endpoint.CloudCatalog, error) {
				select {
				case cloudLoaded <- struct{}{}:
				default:
				}
				return endpoint.CloudCatalog{
					Route:  accesscontract.CloudRouteQuotaLimited,
					Detail: "AnyTTY Cloud Relay quota is exhausted for the current period.",
					Quota:  endpoint.UnifiedCloudQuota{Subscription: "ACTIVE", Entitlement: "ACTIVE", RelayEnabled: true, RelayQuotaBytes: 100, RelayRemainingBytes: 0},
				}, nil
			},
		},
	})
	t.Cleanup(func() { _ = host.endpoints.Close() })
	select {
	case <-cloudLoaded:
	case <-time.After(3 * time.Second):
		t.Fatal("background Cloud refresh did not run")
	}
	waitFor(t, "quota route published", func() bool {
		snapshot, _ := host.unifiedSnapshot()
		return snapshot.Cloud == accesscontract.CloudRouteQuotaLimited
	})
	before := mgr.Configs()
	for _, name := range []string{"desk", "lan", "ssh"} {
		source := unifiedSourceByID(host, "endpoint:"+name)
		if source == nil {
			t.Fatalf("missing endpoint source %q after Cloud quota failure", name)
		}
		tags := source.GetTags()
		if tags[wire.SourceTagDeviceReachable] != "true" {
			t.Fatalf("%s reachable=%q, want true: %v", name, tags[wire.SourceTagDeviceReachable], tags)
		}
		if tags[wire.SourceTagDeviceCloudRoute] != string(accesscontract.CloudRouteQuotaLimited) {
			t.Fatalf("%s cloud route=%q, want quota_limited", name, tags[wire.SourceTagDeviceCloudRoute])
		}
	}
	for _, name := range []string{"lan", "ssh"} {
		source := unifiedSourceByID(host, "endpoint:"+name)
		if name == "lan" && source.GetTags()[wire.SourceTagDeviceLAN] != "true" {
			t.Fatalf("LAN reachability lost: %v", source.GetTags())
		}
		if name == "ssh" && source.GetTags()[wire.SourceTagDeviceSSH] != "true" {
			t.Fatalf("SSH reachability lost: %v", source.GetTags())
		}
	}
	if cloud := unifiedSourceByID(host, "cloud:account"); cloud == nil ||
		cloud.GetTags()[wire.SourceTagCloudRoute] != string(accesscontract.CloudRouteQuotaLimited) {
		t.Fatalf("cloud banner source = %+v, want quota_limited", cloud)
	}
	after := mgr.Configs()
	if len(before) != len(after) {
		t.Fatalf("endpoint inventory changed after Cloud quota failure: before=%+v after=%+v", before, after)
	}
	for i := range before {
		if !reflect.DeepEqual(before[i], after[i]) {
			t.Fatalf("endpoint config changed after Cloud quota failure: %+v -> %+v", before[i], after[i])
		}
	}

	host.session = runtime.NewSession(runtime.Options{ViewID: "v", Cols: 80, Rows: 24}, bytes.NewReader(nil), io.Discard)
	outcome, pending := host.gate.Handle(runtime.Request{
		Epoch: 1, RequestID: 1, Method: runtime.Method{Name: "terminal.create"},
		Params: &pb.MethodParams{},
	})
	if !outcome.OK || pending {
		t.Fatalf("local session after Cloud quota failure = %+v pending=%v", outcome, pending)
	}
}

// T4 timeout: a Cloud refresh that never answers is bounded by the D3 timeout;
// the local catalog was already painted and stays reachable, with only the
// route-level Cloud state degraded.
func TestHostUnifiedCloudTimeoutKeepsLocalFirst(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	identity := clientendpoint.DaemonIdentity{DeviceID: "device-timeout", DeviceFingerprint: "ed25519-sha256:timeout"}
	registry := writeHostRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedHostRegistryEndpoint("desk", "Desk", identity, filepath.Join(dir, "desk.sock"), nil, nil))
	sessionPath := filepath.Join(dir, "cloud_account.json")
	unifiedHostSession(t, sessionPath, now)
	mgr := unifiedHostManager(t)
	timeoutHit := make(chan struct{}, 1)
	host := NewHost(Options{
		Endpoints: mgr, RegistryPaths: []string{registry}, UnifiedDevices: true,
		UnifiedDeviceOptions: endpoint.UnifiedDeviceOptions{
			CredentialDir: filepath.Join(dir, "credentials"), SessionPath: sessionPath,
			Now: func() time.Time { return now }, CloudTimeout: 40 * time.Millisecond,
			CloudCatalog: func(ctx context.Context, _ account.Session) (endpoint.CloudCatalog, error) {
				<-ctx.Done()
				select {
				case timeoutHit <- struct{}{}:
				default:
				}
				return endpoint.CloudCatalog{Route: accesscontract.CloudRouteDegraded, Detail: "cloud refresh timed out"}, ctx.Err()
			},
		},
	})
	t.Cleanup(func() { _ = host.endpoints.Close() })
	select {
	case <-timeoutHit:
	case <-time.After(2 * time.Second):
		t.Fatal("bounded Cloud refresh did not time out")
	}
	waitFor(t, "timeout route published", func() bool {
		cloud := unifiedSourceByID(host, "cloud:account")
		return cloud != nil && cloud.GetTags()[wire.SourceTagCloudDetail] == "cloud refresh timed out"
	})
	source := unifiedSourceByID(host, "endpoint:desk")
	if source == nil || source.GetTags()[wire.SourceTagDeviceReachable] != "true" {
		t.Fatalf("local endpoint after Cloud timeout = %+v", source)
	}
	cfg, ok := mgr.Config("desk")
	if !ok || cfg.Socket != filepath.Join(dir, "desk.sock") {
		t.Fatalf("local route changed after Cloud timeout: %+v ok=%v", cfg, ok)
	}
}

func TestHostUnifiedBackgroundShutdownCancelsAndSingleflightSkipsInFlightPair(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	registry := writeHostRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedHostRegistryEndpoint("desk", "Desk", clientendpoint.DaemonIdentity{}, filepath.Join(dir, "desk.sock"), nil, nil))
	sessionPath := filepath.Join(dir, "cloud_account.json")
	unifiedHostSession(t, sessionPath, now)
	mgr := unifiedHostManager(t)

	started := make(chan struct{})
	canceled := make(chan struct{})
	host := NewHost(Options{
		Endpoints: mgr, RegistryPaths: []string{registry}, UnifiedDevices: true,
		UnifiedDeviceOptions: endpoint.UnifiedDeviceOptions{
			CredentialDir: filepath.Join(dir, "credentials"), SessionPath: sessionPath,
			Now: func() time.Time { return now }, CloudTimeout: 10 * time.Second,
			CloudCatalog: func(ctx context.Context, _ account.Session) (endpoint.CloudCatalog, error) {
				close(started)
				<-ctx.Done()
				close(canceled)
				return endpoint.CloudCatalog{}, ctx.Err()
			},
		},
	})
	t.Cleanup(func() { _ = host.endpoints.Close() })

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("background unified refresh did not start")
	}

	// Simulate Host.Run() exit: cancel unifiedCtx and join unifiedWG.
	host.unifiedCancel()
	done := make(chan struct{})
	go func() {
		host.unifiedWG.Wait()
		close(done)
	}()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("unifiedCancel did not cancel background refresh ctx")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("unifiedWG.Wait() did not return promptly after cancel")
	}

	// Verify claimPreSyncDevices coordinates with h.unifiedPairing singleflight.
	host.unifiedMu.Lock()
	host.unifiedPairing = map[string]*unifiedPairCall{
		"ep-busy": {done: make(chan struct{})},
	}
	host.unifiedMu.Unlock()

	busyDaemon := &cloudv1.ManagedDaemon{
		Daemon:      &cloudv1.DaemonRecord{DaemonId: "daemon-busy", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE},
		Runtime:     &cloudv1.DaemonRuntimeProjection{Online: true},
		EdgeLocator: &cloudv1.EdgeLocator{EdgeId: "edge-1"},
	}
	freeDaemon := &cloudv1.ManagedDaemon{
		Daemon:      &cloudv1.DaemonRecord{DaemonId: "daemon-free", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE},
		Runtime:     &cloudv1.DaemonRuntimeProjection{Online: true},
		EdgeLocator: &cloudv1.EdgeLocator{EdgeId: "edge-1"},
	}
	claimed, skipIDs := host.claimPreSyncDevices(endpoint.UnifiedDeviceList{
		Devices: []endpoint.UnifiedDevice{
			{EndpointID: "ep-busy", CloudDaemon: busyDaemon},
			{EndpointID: "ep-free", CloudDaemon: freeDaemon},
		},
	})
	if len(claimed) != 1 || claimed["ep-free"] == nil {
		t.Fatalf("claimed = %v, want only ep-free", claimed)
	}
	if len(skipIDs) != 1 || skipIDs[0] != "daemon-busy" {
		t.Fatalf("skipIDs = %v, want [daemon-busy]", skipIDs)
	}
}
