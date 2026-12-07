package remoteauth

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

func accountRouteTestPolicy() AccessPolicy {
	return AccessPolicy{Level: AccessLevelFull, Mode: GrantModePersistent, Origin: GrantOriginAccountAttested}
}

func accountRouteTestStore(t *testing.T) (Identity, *AccessStore, string) {
	t.Helper()
	identity, err := NewIdentity("account-route-device", ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	store, err := LoadAccessStore(directory, identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return identity, store, directory
}

func TestPersistentGrantForProductPersistsRouteMaterialAndRevokes(t *testing.T) {
	identity, store, directory := accountRouteTestStore(t)
	defer store.Close()
	if err := store.ConfigureManagedAccountRouteIssuer(func(_ ed25519.PublicKey, product uint32, _, _ time.Time) ([]byte, []byte, error) {
		if product != uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI) {
			return nil, nil, os.ErrInvalid
		}
		return []byte("cloud-route-grant"), []byte("cloud-edge-locator"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfigureAccountRouteProjector(func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
		return []*remoteauthpb.EndpointRouteConfigV1{accountTestDirectRoute()}, nil
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := GenerateClientAccessIdentity("account-route-client", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Grant == "" || !store.GrantActive(result.GrantID, result.ExpiresAt, now) {
		t.Fatalf("account grant = %+v", result)
	}
	if string(result.CloudRouteGrant) != "cloud-route-grant" || string(result.CloudEdgeLocator) != "cloud-edge-locator" {
		t.Fatalf("cloud route material = %q %q", result.CloudRouteGrant, result.CloudEdgeLocator)
	}
	if result.AccountRoute == nil || result.AccountRoute.GetIdentity().GetDeviceId() != identity.DeviceID || len(result.AccountRoute.GetRoutes()) != 2 {
		t.Fatalf("account route projection = %+v", result.AccountRoute)
	}
	if err := validateAccountRouteProjection(result.AccountRoute, identity.DeviceID, identity.Fingerprint, identity.PublicKey); err != nil {
		t.Fatal(err)
	}
	record := store.grants[result.GrantID]
	if len(record.AccountRoute) == 0 || len(record.CloudRouteGrant) == 0 || len(record.CloudEdgeLocator) == 0 {
		t.Fatalf("persisted route material = %+v", record)
	}
	persistedProjection, err := decodeAccountRouteProjection(record.AccountRoute)
	if err != nil || persistedProjection.GetIdentity().GetDeviceId() != identity.DeviceID {
		t.Fatalf("persisted projection = %+v err=%v", persistedProjection, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadAccessStore(directory, identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	reloadedRecord, ok := reloaded.grants[result.GrantID]
	if !ok || len(reloadedRecord.AccountRoute) == 0 || len(reloadedRecord.CloudRouteGrant) == 0 || len(reloadedRecord.CloudEdgeLocator) == 0 {
		t.Fatalf("reloaded route material = %+v", reloadedRecord)
	}
	revoked, err := reloaded.RevokeGrant(result.GrantID)
	if err != nil || revoked.RevokedAt.IsZero() {
		t.Fatalf("revoke account grant = %+v err=%v", revoked, err)
	}
	if err := reloaded.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := LoadAccessStore(directory, identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.GrantActive(result.GrantID, result.ExpiresAt, now) {
		t.Fatal("revoked account grant became active after reload")
	}
}

func TestDisableManagedCloudRouteClearsAccountIssuerButKeepsProjector(t *testing.T) {
	_, store, _ := accountRouteTestStore(t)
	defer store.Close()
	issuer := func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error) {
		return []byte("grant"), []byte("locator"), nil
	}
	projector := func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
		return []*remoteauthpb.EndpointRouteConfigV1{accountTestDirectRoute()}, nil
	}
	if err := store.ConfigureManagedAccountRouteIssuer(issuer); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfigureAccountRouteProjector(projector); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfigureManagedAccountRouteIssuer(issuer); err == nil {
		t.Fatal("duplicate account Route issuer was accepted")
	}
	if err := store.ConfigureAccountRouteProjector(projector); err == nil {
		t.Fatal("duplicate account Route projector was accepted")
	}
	if err := store.DisableManagedCloudRoute(); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-disable", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.CloudRouteGrant) != 0 || result.AccountRoute == nil || len(result.AccountRoute.GetRoutes()) != 1 || result.AccountRoute.GetRoutes()[0].GetDirectWebrtcTcp() == nil {
		t.Fatalf("post-disable projection = %+v", result)
	}
	if err := store.ConfigureManagedAccountRouteIssuer(issuer); err != nil {
		t.Fatalf("account Route issuer was not released: %v", err)
	}
}

func TestPersistentGrantForProductOmitsUnavailableCloudMaterial(t *testing.T) {
	_, store, _ := accountRouteTestStore(t)
	defer store.Close()
	if err := store.ConfigureAccountRouteProjector(func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
		return []*remoteauthpb.EndpointRouteConfigV1{accountTestDirectRoute()}, nil
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-direct-only", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.CloudRouteGrant) != 0 || len(result.CloudEdgeLocator) != 0 {
		t.Fatalf("unexpected cloud material = %+v", result)
	}
	if result.AccountRoute == nil || len(result.AccountRoute.GetRoutes()) != 1 || result.AccountRoute.GetRoutes()[0].GetDirectWebrtcTcp() == nil {
		t.Fatalf("direct-only projection = %+v", result.AccountRoute)
	}
	if plain, err := store.IssuePersistentGrant(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, now); err != nil || len(plain.CloudRouteGrant) != 0 || plain.AccountRoute != nil {
		t.Fatalf("legacy persistent grant = %+v err=%v", plain, err)
	}
}

func TestPersistentGrantForProductFailsClosedOnIncompleteCloudMaterial(t *testing.T) {
	_, store, _ := accountRouteTestStore(t)
	defer store.Close()
	if err := store.ConfigureManagedAccountRouteIssuer(func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error) {
		return []byte("only-grant"), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-partial", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if _, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now); err == nil {
		t.Fatal("incomplete Cloud material did not fail closed")
	}
	if len(store.grants) != 0 {
		t.Fatalf("partial route material persisted grants: %+v", store.grants)
	}
}

func TestPersistentGrantForProductInvalidProductSkipsCloudIssuer(t *testing.T) {
	_, store, _ := accountRouteTestStore(t)
	defer store.Close()
	calls := 0
	if err := store.ConfigureManagedAccountRouteIssuer(func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error) {
		calls++
		return []byte("grant"), []byte("locator"), nil
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-invalid-product", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for _, product := range []uint32{0, 99} {
		result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, product, now)
		if err != nil || result.Grant == "" {
			t.Fatalf("product %d grant = %+v err=%v", product, result, err)
		}
		if len(result.CloudRouteGrant) != 0 || len(result.CloudEdgeLocator) != 0 || result.AccountRoute != nil {
			t.Fatalf("product %d unexpected route material = %+v", product, result)
		}
	}
	if calls != 0 {
		t.Fatalf("Cloud issuer was called %d times for invalid products", calls)
	}
}

func TestPersistentGrantForProductProjectorErrorsOmitDirectRoute(t *testing.T) {
	_, store, _ := accountRouteTestStore(t)
	defer store.Close()
	if err := store.ConfigureAccountRouteProjector(func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
		return nil, os.ErrDeadlineExceeded
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-projector-error", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now)
	if err != nil || result.Grant == "" || result.AccountRoute != nil {
		t.Fatalf("projector error grant = %+v err=%v", result, err)
	}
}

func TestPersistentGrantForProductRejectsCorruptProjectedRoute(t *testing.T) {
	_, store, _ := accountRouteTestStore(t)
	defer store.Close()
	if err := store.ConfigureAccountRouteProjector(func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
		return []*remoteauthpb.EndpointRouteConfigV1{{
			SchemaVersion: 1, RouteId: "direct", Enabled: true,
			Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{}},
		}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-corrupt", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if _, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now); err == nil {
		t.Fatal("corrupt projected route did not fail closed")
	}
	if len(store.grants) != 0 {
		t.Fatalf("corrupt route persisted grants: %+v", store.grants)
	}
}

func TestLegacyAccessStoreRecordWithoutRouteFieldsStillLoads(t *testing.T) {
	identity, store, directory := accountRouteTestStore(t)
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-legacy", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrant(clientIdentity.PublicKey, "CLI", accountRouteTestPolicy(), time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(filepath.Join(directory, accessStoreFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "account_route") {
		t.Fatal("legacy-shaped persistent grant unexpectedly wrote account_route")
	}
	var state storedAccessState
	if err := json.Unmarshal(payload, &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Grants[result.GrantID].AccountRoute) != 0 {
		t.Fatal("legacy grant has account route material")
	}
	reloaded, err := LoadAccessStore(directory, identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	if !reloaded.GrantActive(result.GrantID, result.ExpiresAt, now) {
		t.Fatal("legacy grant did not load")
	}
}

func TestAccessStoreRejectsPartialPersistedCloudRouteMaterial(t *testing.T) {
	identity, store, directory := accountRouteTestStore(t)
	if err := store.ConfigureManagedAccountRouteIssuer(func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error) {
		return []byte("grant"), []byte("locator"), nil
	}); err != nil {
		t.Fatal(err)
	}
	clientIdentity, _ := GenerateClientAccessIdentity("account-route-partial-state", nil)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	result, err := store.IssuePersistentGrantForProduct(clientIdentity.PublicKey, "TUI", accountRouteTestPolicy(), time.Hour, uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI), now)
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	record := store.grants[result.GrantID]
	record.CloudEdgeLocator = nil
	store.grants[result.GrantID] = record
	err = store.persistLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	if _, err := LoadAccessStore(directory, identity, AccessStoreOptions{}); err == nil {
		t.Fatal("store with partial Cloud route material loaded")
	}
}
