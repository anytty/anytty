package endpoint

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/account"
	accesscontract "github.com/anytty/anytty/access/contract"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

const unifiedTestDaemonsJSON = `{"daemons":[{"daemon":{"daemon_id":"daemon-net","account_id":"account-unified","display_name":"Network Studio","device_id":"device-net","device_fingerprint":"ed25519-sha256:net","state":"DAEMON_STATE_ACTIVE"},"runtime":{"online":true,"edge_id":"edge-1"},"edge_locator":{"edge_id":"edge-1","name":"Edge","region":"test"}}]}`

const unifiedTestCommerceJSON = `{"subscription":{"state":"SUBSCRIPTION_STATE_ACTIVE","plan_name":"Pro"},"entitlement":{"state":"ENTITLEMENT_STATE_ACTIVE","capability":{"managed_p2p_enabled":true,"relay_enabled":true,"relay_max_bytes_per_period":1073741824},"relay_remaining_bytes":536870912},"usage":{"quota_bytes":1073741824,"remaining_bytes":536870912}}`

// The production catalog path must use the shared access/account client, keep
// the session token on Controller HTTP only, and project the commerce quota
// into the D3-2 summary.
func TestUnifiedDevicesUsesSharedAccountClientAndQuota(t *testing.T) {
	dir := t.TempDir()
	var listCalls, commerceCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer access-token" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/daemons":
			listCalls.Add(1)
			_, _ = writer.Write([]byte(unifiedTestDaemonsJSON))
		case "/api/commerce/me":
			commerceCalls.Add(1)
			_, _ = writer.Write([]byte(unifiedTestCommerceJSON))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	now := time.Now().UTC()
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession(server.URL, "access-token", now))
	list := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
	})
	if listCalls.Load() != 1 || commerceCalls.Load() != 1 {
		t.Fatalf("account calls list=%d commerce=%d, want 1/1", listCalls.Load(), commerceCalls.Load())
	}
	if !list.AccountSessionAvailable || list.Cloud != accesscontract.CloudRouteReady {
		t.Fatalf("cloud = %q available=%v, want ready", list.Cloud, list.AccountSessionAvailable)
	}
	if list.CloudQuota.RelayQuotaBytes != 1<<30 || list.CloudQuota.RelayRemainingBytes != 1<<29 || list.CloudQuota.Plan != "Pro" {
		t.Fatalf("cloud quota = %+v", list.CloudQuota)
	}
	if !strings.Contains(list.CloudDetail, "ready") || !strings.Contains(list.CloudDetail, "relay quota remaining") {
		t.Fatalf("cloud detail = %q, want the ready summary", list.CloudDetail)
	}
	byID := unifiedDevicesByID(list)
	cloudOnly, ok := byID["daemon-net"]
	if !ok || !cloudOnly.CloudOnly() || !cloudOnly.NeedsAccountPair {
		t.Fatalf("cloud-only device = %+v", cloudOnly)
	}
	if !cloudOnly.Reachability.CloudUsable() || !cloudOnly.Reachability.AnyRouteAvailable() {
		t.Fatalf("ready cloud device reachability = %+v", cloudOnly.Reachability)
	}
	local := byID["local"]
	if !local.Reachability.Reachable {
		t.Fatalf("local device was degraded by a ready Cloud list: %+v", local)
	}
}

// A commerce failure is a display-only degradation: the daemon list and every
// local route stay usable, and the warning is returned in-band.
func TestUnifiedCloudCommerceFailureKeepsDevicesAndWarns(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/daemons":
			_, _ = writer.Write([]byte(unifiedTestDaemonsJSON))
		default:
			writer.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(server.Close)

	now := time.Now().UTC()
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession(server.URL, "access-token", now))
	list := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
	})
	if list.Cloud != accesscontract.CloudRouteDegraded {
		t.Fatalf("cloud = %q, want degraded", list.Cloud)
	}
	joined := strings.Join(list.Warnings, "\n")
	if !strings.Contains(joined, "quota status is unavailable") {
		t.Fatalf("warnings = %q, want a readable commerce warning", list.Warnings)
	}
	byID := unifiedDevicesByID(list)
	if !byID["local"].Reachability.Reachable {
		t.Fatalf("local device was blocked by a commerce failure: %+v", byID["local"])
	}
	if device, ok := byID["daemon-net"]; !ok || device.LocalConfig != nil {
		t.Fatalf("daemon list was dropped by a commerce failure: %+v", list.Devices)
	}
}

// The Cloud refresh is bounded: a stalled Controller returns local devices and
// a non-fatal warning instead of blocking the caller indefinitely.
func TestUnifiedDevicesCloudRefreshIsBounded(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", now))
	started := make(chan struct{})
	list := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		CloudTimeout:  30 * time.Millisecond,
		Now:           func() time.Time { return now },
		CloudCatalog: func(ctx context.Context, _ account.Session) (CloudCatalog, error) {
			close(started)
			<-ctx.Done()
			return CloudCatalog{}, ctx.Err()
		},
	})
	select {
	case <-started:
	default:
		t.Fatal("Cloud refresh was never attempted")
	}
	byID := unifiedDevicesByID(list)
	if !byID["local"].Reachability.Reachable {
		t.Fatalf("local device = %+v, want reachable after the bound", byID["local"])
	}
	if list.Cloud != accesscontract.CloudRouteDegraded {
		t.Fatalf("cloud = %q, want degraded after the bound", list.Cloud)
	}
	if joined := strings.Join(list.Warnings, "\n"); !strings.Contains(joined, "devices are unavailable") {
		t.Fatalf("warnings = %q, want the bounded-refresh warning", list.Warnings)
	}
	if len(list.Devices) != 1 {
		t.Fatalf("devices = %+v, want only the local device", list.Devices)
	}
	if device := list.Devices[0]; device.CloudDaemon != nil || device.Quota != accesscontract.CloudRouteDegraded {
		t.Fatalf("local device inherited a Cloud failure: %+v", device)
	}
}

// The unified Cloud path must not accept a daemon record with no pinned
// identity; it becomes a warning, not a device or an error.
func TestUnifiedCloudCatalogSkipsUnpinnedDaemons(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	registry := writeUnifiedTestRegistry(t, filepath.Join(dir, "endpoints.yaml"),
		unifiedTestEndpoint{ID: "local", Label: "Local", Socket: "/tmp/tui-local.sock"})
	sessionPath := writeUnifiedTestSession(t, filepath.Join(dir, "cloud_account.json"),
		unifiedTestSession("https://cloud.example", "access-token", now))
	pinned := unifiedTestManagedDaemon("pinned", "Pinned", clientendpoint.DaemonIdentity{DeviceID: "device-pinned", DeviceFingerprint: "ed25519-sha256:pinned"}, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true)
	unpinned := unifiedTestManagedDaemon("unpinned", "Unpinned", clientendpoint.DaemonIdentity{}, cloudv1.DaemonState_DAEMON_STATE_ACTIVE, true)
	list := LoadUnifiedDevices(t.Context(), UnifiedDeviceOptions{
		RegistryPaths: []string{registry},
		CredentialDir: filepath.Join(dir, "credentials"),
		SessionPath:   sessionPath,
		Now:           func() time.Time { return now },
		CloudCatalog: func(context.Context, account.Session) (CloudCatalog, error) {
			return CloudCatalog{Route: accesscontract.CloudRouteReady, Daemons: []*cloudv1.ManagedDaemon{unpinned, pinned}}, nil
		},
	})
	if len(list.Devices) != 2 {
		t.Fatalf("devices = %+v, want local + one pinned Cloud device", list.Devices)
	}
	if joined := strings.Join(list.Warnings, "\n"); !strings.Contains(joined, "no pinned device identity") {
		t.Fatalf("warnings = %q", list.Warnings)
	}
}
