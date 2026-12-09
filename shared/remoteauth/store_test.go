package remoteauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/filelock"
	"github.com/anytty/anytty/shared/securefs"
	"google.golang.org/protobuf/proto"
)

func TestCredentialStoreKeepsEndpointIdentityStableAcrossLostResponseRecovery(t *testing.T) {
	dir := t.TempDir()
	store := NewCredentialStore(dir)
	first, err := store.LoadOrCreateIdentity("lab-access", "endpoint-lab", bytes.NewReader(bytes.Repeat([]byte{0x31}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.LoadOrCreateIdentity("lab-access", "endpoint-lab", bytes.NewReader(bytes.Repeat([]byte{0x42}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	if first.Identity.Fingerprint != second.Identity.Fingerprint || first.Ready() || second.Ready() {
		t.Fatalf("pending credential identity changed: first=%#v second=%#v", first, second)
	}
	if _, err := store.LoadOrCreateIdentity("lab-access", "endpoint-other", rand.Reader); err == nil {
		t.Fatal("credential ref was rebound to another endpoint")
	}
	path := filepath.Join(dir, credentialFileName("lab-access"))
	info, err := os.Stat(path)
	if err != nil || !securefs.IsPrivateFile(path, info) {
		t.Fatalf("credential permissions: info=%v err=%v", info, err)
	}
}

func TestCredentialStoreBindsOnlyGrantForStoredSubject(t *testing.T) {
	store := NewCredentialStore(t.TempDir())
	credential, err := store.LoadOrCreateIdentity("lab-access", "endpoint-lab", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	daemonPublic, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	issue := func(subject string) string {
		grant, issueErr := Issue(daemonPrivate, Claims{
			GrantID: "grant-1", IssuerDeviceID: "device-1", SubjectKeyFingerprint: subject,
			Policy: DefaultPersistentPolicy(), IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		})
		if issueErr != nil {
			t.Fatal(issueErr)
		}
		return grant
	}
	other, _ := GenerateClientAccessIdentity("endpoint-lab", rand.Reader)
	if _, err := store.BindGrant("lab-access", issue(other.Fingerprint), Fingerprint(daemonPublic), now, BindGrantOptions{}); !errors.Is(err, ErrGrantSubjectMismatch) {
		t.Fatalf("wrong subject bind error = %v", err)
	}
	bound, err := store.BindGrant("lab-access", issue(credential.Identity.Fingerprint), Fingerprint(daemonPublic), now, BindGrantOptions{})
	if err != nil || !bound.Ready() {
		t.Fatalf("BindGrant: credential=%#v err=%v", bound, err)
	}
	resolved, err := store.Resolve("lab-access")
	if err != nil || resolved.Identity.Fingerprint != credential.Identity.Fingerprint || !resolved.Ready() {
		t.Fatalf("Resolve: credential=%#v err=%v", resolved, err)
	}
}

func TestCredentialStoreBindsAccountRouteMaterial(t *testing.T) {
	store := NewCredentialStore(t.TempDir())
	credential, err := store.LoadOrCreateIdentity("account-access", "endpoint-account", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	daemonPublic, daemonPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	grant, err := Issue(daemonPrivate, Claims{
		GrantID: "grant-account", IssuerDeviceID: "daemon-account", IssuerDeviceFingerprint: Fingerprint(daemonPublic),
		SubjectKeyFingerprint: credential.Identity.Fingerprint,
		Policy:                AccessPolicy{Level: AccessLevelFull, Mode: GrantModePersistent, Origin: GrantOriginAccountAttested},
		IssuedAt:              now, NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour), RevocationID: "grant-account", Nonce: "nonce",
	})
	if err != nil {
		t.Fatal(err)
	}
	locator, err := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.EdgeLocator{EdgeId: "edge-account", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca")})
	if err != nil {
		t.Fatal(err)
	}
	projection, err := proto.MarshalOptions{Deterministic: true}.Marshal(&remoteauthpb.AccountRouteProjection{
		Identity: &remoteauthpb.EndpointDaemonIdentity{DeviceId: "device-account", DevicePublicKey: daemonPublic, DeviceFingerprint: Fingerprint(daemonPublic)},
		Routes: []*remoteauthpb.EndpointRouteConfigV1{{
			SchemaVersion: 1, RouteId: "direct", Enabled: true,
			Route: &remoteauthpb.EndpointRouteConfigV1_DirectQuic{DirectQuic: &remoteauthpb.DirectQUICRouteConfig{SignalingAddresses: []string{"192.0.2.10:41120"}, IceTcpAddresses: []string{"192.0.2.10:41121"}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	bound, err := store.BindAccountGrant("account-access", grant, Fingerprint(daemonPublic), []byte("cloud-grant"), locator, projection, now, BindGrantOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bound.Ready() || string(bound.CloudRouteGrant) != "cloud-grant" || !bytes.Equal(bound.CloudEdgeLocator, locator) || !bytes.Equal(bound.AccountRoute, projection) {
		t.Fatalf("bound account credential = %+v", bound)
	}
	resolved, err := store.Resolve("account-access")
	if err != nil || !bytes.Equal(resolved.AccountRoute, projection) {
		t.Fatalf("resolved account credential = %+v err=%v", resolved, err)
	}
}

func TestCredentialStoreSerializesCrossInstanceIdentityCreation(t *testing.T) {
	dir := t.TempDir()
	stores := []*CredentialStore{NewCredentialStore(dir), NewCredentialStore(dir)}
	results := make(chan ClientAccessCredential, len(stores))
	errorsCh := make(chan error, len(stores))
	var wait sync.WaitGroup
	for index, store := range stores {
		wait.Add(1)
		go func(index int, store *CredentialStore) {
			defer wait.Done()
			credential, err := store.LoadOrCreateIdentity("shared-ref", "endpoint-shared", bytes.NewReader(bytes.Repeat([]byte{byte(index + 1)}, 64)))
			results <- credential
			errorsCh <- err
		}(index, store)
	}
	wait.Wait()
	close(results)
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	var fingerprint string
	for credential := range results {
		if fingerprint == "" {
			fingerprint = credential.Identity.Fingerprint
		} else if credential.Identity.Fingerprint != fingerprint {
			t.Fatalf("cross-instance credential creation split keys: %q != %q", credential.Identity.Fingerprint, fingerprint)
		}
	}
}

func TestCredentialStoreRequiresExplicitScopeExpansion(t *testing.T) {
	store := NewCredentialStore(t.TempDir())
	credential, err := store.LoadOrCreateIdentity("scope-ref", "endpoint-scope", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	issue := func(grantID string, policy AccessPolicy) string {
		grant, issueErr := Issue(privateKey, Claims{
			GrantID: grantID, IssuerDeviceID: "device-scope", SubjectKeyFingerprint: credential.Identity.Fingerprint,
			Policy: policy, IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		})
		if issueErr != nil {
			t.Fatal(issueErr)
		}
		return grant
	}
	fingerprint := Fingerprint(publicKey)
	if _, err := store.BindGrant("scope-ref", issue("grant-narrow", DefaultViewOnlyPolicy()), fingerprint, now, BindGrantOptions{}); err != nil {
		t.Fatal(err)
	}
	expanded := issue("grant-expanded", DefaultPersistentPolicy())
	if _, err := store.BindGrant("scope-ref", expanded, fingerprint, now, BindGrantOptions{}); !errors.Is(err, ErrGrantPolicyExpansion) {
		t.Fatalf("silent scope expansion error = %v", err)
	}
	if _, err := store.BindGrant("scope-ref", expanded, fingerprint, now, BindGrantOptions{AllowScopeExpansion: true}); err != nil {
		t.Fatalf("confirmed scope expansion failed: %v", err)
	}
}

func TestCredentialStoreChecksScopeBeforeCommitAndRecoversByClaimDigest(t *testing.T) {
	_, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-pair-client", daemonPrivate)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	accessStore, err := LoadAccessStore(t.TempDir(), identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = accessStore.Close() })
	credentialStore := NewCredentialStore(t.TempDir())
	issue := func(policy AccessPolicy, grantLifetime time.Duration) PairingClaimIssueResult {
		issued, issueErr := accessStore.IssuePairingClaim(PairingIssueOptions{
			Policy: policy, TicketTTL: time.Hour, GrantLifetime: grantLifetime, Now: now,
			Routes: []*remoteauthpb.EndpointRouteConfigV1{{SchemaVersion: 1, RouteId: "direct", Enabled: true, Route: &remoteauthpb.EndpointRouteConfigV1_DirectQuic{DirectQuic: &remoteauthpb.DirectQUICRouteConfig{SignalingAddresses: []string{"127.0.0.1:4040"}, IceTcpAddresses: []string{"127.0.0.1:4041"}}}}},
		})
		if issueErr != nil {
			t.Fatal(issueErr)
		}
		return issued
	}
	redeem := func(issued PairingClaimIssueResult, label string) func(ClientAccessIdentity) (PairingExchangeResult, error) {
		return func(client ClientAccessIdentity) (PairingExchangeResult, error) {
			result, bundle, redeemErr := accessStore.RedeemPairingClaim(issued.OfferPayload, client.PublicKey, label, now)
			result.Bundle = bundle
			return result, redeemErr
		}
	}
	narrow := issue(DefaultViewOnlyPolicy(), 48*time.Hour)
	if _, err := credentialStore.PairAndBind(
		context.Background(), "pair-ref", "endpoint-1", narrow.OfferPayload, fixedNow(now), rand.Reader, BindGrantOptions{}, redeem(narrow, "narrow"),
	); err != nil {
		t.Fatal(err)
	}
	expanded := issue(DefaultPersistentPolicy(), 48*time.Hour)
	exchangeCalls := 0
	_, err = credentialStore.PairAndBind(
		context.Background(), "pair-ref", "endpoint-1", expanded.OfferPayload, fixedNow(now), rand.Reader, BindGrantOptions{},
		func(client ClientAccessIdentity) (PairingExchangeResult, error) {
			exchangeCalls++
			return redeem(expanded, "expanded")(client)
		},
	)
	if !errors.Is(err, ErrGrantPolicyExpansion) || exchangeCalls != 1 {
		t.Fatalf("scope expansion reached daemon: calls=%d err=%v", exchangeCalls, err)
	}
	if accessStore.tickets[expanded.Claims.TicketID].GrantID == "" {
		t.Fatal("claim was not atomically bound to the prepared client key")
	}
	bound, err := credentialStore.PairAndBind(
		context.Background(), "pair-ref", "endpoint-1", expanded.OfferPayload, fixedNow(now), rand.Reader, BindGrantOptions{AllowScopeExpansion: true},
		func(client ClientAccessIdentity) (PairingExchangeResult, error) {
			exchangeCalls++
			return redeem(expanded, "expanded")(client)
		},
	)
	if err != nil || exchangeCalls != 2 || bound.LastPairingClaimDigest == "" {
		t.Fatalf("confirmed scope expansion = credential %#v calls=%d err=%v", bound, exchangeCalls, err)
	}
	recovered, err := credentialStore.PairAndBind(
		context.Background(), "pair-ref", "endpoint-1", expanded.OfferPayload, fixedNow(now.Add(time.Hour)), rand.Reader, BindGrantOptions{},
		func(client ClientAccessIdentity) (PairingExchangeResult, error) {
			exchangeCalls++
			result, bundle, redeemErr := accessStore.RedeemPairingClaim(expanded.OfferPayload, client.PublicKey, "expanded", now.Add(time.Hour))
			result.Bundle = bundle
			return result, redeemErr
		},
	)
	if err != nil || recovered.CapabilityGrant != bound.CapabilityGrant || exchangeCalls != 3 {
		t.Fatalf("claim delivery recovery = credential %#v calls=%d err=%v", recovered, exchangeCalls, err)
	}
	short := issue(DefaultPersistentPolicy(), time.Second)
	_, err = credentialStore.PairAndBind(
		context.Background(), "pair-ref", "endpoint-1", short.OfferPayload, fixedNow(now.Add(time.Second+ClockSkewTolerance)), rand.Reader, BindGrantOptions{},
		func(client ClientAccessIdentity) (PairingExchangeResult, error) {
			return redeem(short, "short")(client)
		},
	)
	if !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("expired exchange result error = %v", err)
	}
	unchanged, err := credentialStore.Resolve("pair-ref")
	if err != nil || unchanged.CapabilityGrant != bound.CapabilityGrant || unchanged.LastPairingClaimDigest != bound.LastPairingClaimDigest {
		t.Fatalf("expired exchange replaced existing credential: credential=%#v err=%v", unchanged, err)
	}
}

func TestAccessStoreEnforcesSingleProcessOwner(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-owner", privateKey)
	dir := t.TempDir()
	first, err := LoadAccessStore(dir, identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAccessStore(dir, identity, AccessStoreOptions{}); !errors.Is(err, filelock.ErrHeld) {
		t.Fatalf("second AccessStore owner error = %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := LoadAccessStore(dir, identity, AccessStoreOptions{})
	if err != nil {
		t.Fatalf("owner lock was not released: %v", err)
	}
	_ = second.Close()
}

func TestAccessStoreCompactsDeliveredTicketsOnlyOnLaterMutation(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-compaction", privateKey)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	store, err := LoadAccessStore(t.TempDir(), identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, claims, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultPersistentPolicy(), TicketTTL: time.Minute, GrantLifetime: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := EncodePairingBundle(bundle)
	client, _ := GenerateClientAccessIdentity("endpoint-compaction", rand.Reader)
	if _, err := store.RedeemPairingBundle(payload, client.PublicKey, "compaction", now); err != nil {
		t.Fatal(err)
	}
	if _, exists := store.tickets[claims.TicketID]; !exists {
		t.Fatal("consumed ticket disappeared before delivery grace")
	}
	now = now.Add(defaultDeliveryGrace)
	if _, _, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultViewOnlyPolicy(), TicketTTL: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if _, exists := store.tickets[claims.TicketID]; exists {
		t.Fatal("expired delivery record was not compacted by later low-frequency mutation")
	}
}

func TestAccessStoreKeepsOwnerAccessLabelSeparateFromClientDeviceLabel(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-access-label", privateKey)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	bundle, _, err := store.IssuePairingBundle(PairingIssueOptions{
		AccessLabel: "App Store review phone", Policy: DefaultPersistentPolicy(), TicketTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	client, _ := GenerateClientAccessIdentity("endpoint-access-label", rand.Reader)
	result, err := store.RedeemPairingBundle(payload, client.PublicKey, "anytty-ios", now)
	if err != nil {
		t.Fatal(err)
	}
	records := store.ListClientAccess()
	if len(records) != 1 || records[0].GrantID != result.GrantID || records[0].AccessLabel != "App Store review phone" || records[0].ClientLabel != "anytty-ios" || !records[0].ExpiresAt.IsZero() {
		t.Fatalf("access projection = %#v", records)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now.Add(time.Minute) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reloaded.Close() })
	records = reloaded.ListClientAccess()
	if len(records) != 1 || records[0].AccessLabel != "App Store review phone" || records[0].ClientLabel != "anytty-ios" || !reloaded.GrantActive(result.GrantID, time.Time{}, now.Add(time.Minute)) {
		t.Fatalf("reloaded access projection = %#v", records)
	}
}

func TestAccessStoreKeepsPublishedStateInMemoryAfterDurabilityError(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-published-state", privateKey)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	store, err := LoadAccessStore(t.TempDir(), identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, claims, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := EncodePairingBundle(bundle)
	client, _ := GenerateClientAccessIdentity("endpoint-published", rand.Reader)
	originalWriter := store.writeFile
	injected := errors.New("injected post-rename durability failure")
	failNextPublishedWrite := func() {
		failed := false
		store.writeFile = func(path string, payload []byte) error {
			if !failed {
				failed = true
				return writePrivateFileWithPostPublish(path, payload, func(string) error { return injected })
			}
			return originalWriter(path, payload)
		}
	}
	failNextPublishedWrite()
	if _, err := store.RedeemPairingBundle(payload, client.PublicKey, "published", now); !errors.Is(err, injected) {
		t.Fatalf("published redemption error = %v", err)
	}
	grantID := store.tickets[claims.TicketID].GrantID
	if grantID == "" || store.Revoked(grantID) {
		t.Fatalf("published redemption rolled back memory: ticket=%#v", store.tickets[claims.TicketID])
	}
	result, err := store.RedeemPairingBundle(payload, client.PublicKey, "published", now)
	if err != nil || result.GrantID != grantID {
		t.Fatalf("published redemption was not recoverable: result=%#v err=%v", result, err)
	}
	failNextPublishedWrite()
	if _, err := store.RevokeGrant(grantID); !errors.Is(err, injected) {
		t.Fatalf("published revoke error = %v", err)
	}
	if !store.Revoked(grantID) {
		t.Fatal("published revoke rolled back in-memory revocation truth")
	}
	snapshot, err := LoadAccessSnapshot(filepath.Dir(store.path), identity)
	if err != nil || !snapshot.Revoked(grantID) {
		t.Fatalf("published revoke was not visible on disk: snapshot=%#v err=%v", snapshot, err)
	}
	if record, err := store.RevokeGrant(grantID); err != nil || record.RevokedAt.IsZero() {
		t.Fatalf("published revoke idempotent retry = record %#v err=%v", record, err)
	}
}

func TestAccessStoreRevokePrePublishFailureKeepsGrantActive(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-revoke-failure", privateKey)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, _, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	client, _ := GenerateClientAccessIdentity("endpoint-revoke-failure", rand.Reader)
	result, err := store.RedeemPairingBundle(payload, client.PublicKey, "revoke-failure", now)
	if err != nil {
		t.Fatal(err)
	}
	if !store.GrantActive(result.GrantID, result.ExpiresAt, now) {
		t.Fatal("redeemed grant is not active before revoke")
	}
	revision := store.AccessProjectionRevision()
	originalWriter := store.writeFile
	injected := errors.New("injected pre-publish revoke failure")
	store.writeFile = func(string, []byte) error { return injected }
	if _, err := store.RevokeGrant(result.GrantID); !errors.Is(err, injected) {
		t.Fatalf("revoke error = %v", err)
	}
	store.writeFile = originalWriter
	if store.Revoked(result.GrantID) || !store.GrantActive(result.GrantID, result.ExpiresAt, now) {
		t.Fatal("pre-publish failure changed in-memory grant truth")
	}
	if store.AccessProjectionRevision() != revision {
		t.Fatalf("pre-publish failure revision = %d, want %d", store.AccessProjectionRevision(), revision)
	}
	snapshot, err := LoadAccessSnapshot(dir, identity)
	if err != nil || snapshot.Revoked(result.GrantID) {
		t.Fatalf("pre-publish failure changed durable grant truth: snapshot=%#v err=%v", snapshot, err)
	}
}

func TestAccessStoreConcurrentRedeemIdempotencyRevokeAndRestart(t *testing.T) {
	_, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-1", daemonPrivate)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, _, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	bundlePayload, err := EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	clientA, _ := GenerateClientAccessIdentity("endpoint-1", rand.Reader)
	clientB, _ := GenerateClientAccessIdentity("endpoint-1", rand.Reader)
	type redemption struct {
		result PairingExchangeResult
		err    error
	}
	start := make(chan struct{})
	results := make(chan redemption, 2)
	var wg sync.WaitGroup
	for _, client := range []ClientAccessIdentity{clientA, clientB} {
		wg.Add(1)
		go func(client ClientAccessIdentity) {
			defer wg.Done()
			<-start
			result, redeemErr := store.RedeemPairingBundle(bundlePayload, client.PublicKey, client.Fingerprint, now)
			results <- redemption{result: result, err: redeemErr}
		}(client)
	}
	close(start)
	wg.Wait()
	close(results)
	var winner redemption
	consumed := 0
	for result := range results {
		if result.err == nil {
			winner = result
		} else if errors.Is(result.err, ErrPairingTicketConsumed) {
			consumed++
		} else {
			t.Fatalf("unexpected redemption error: %v", result.err)
		}
	}
	if winner.result.Grant == "" || consumed != 1 {
		t.Fatalf("concurrent redemption winner=%#v consumed=%d", winner, consumed)
	}
	winnerPublic := clientA.PublicKey
	if winner.result.SubjectKeyFingerprint == clientB.Fingerprint {
		winnerPublic = clientB.PublicKey
	}
	retry, err := store.RedeemPairingBundle(bundlePayload, winnerPublic, "renamed client", now)
	if err != nil || retry.Grant != winner.result.Grant || retry.DeliveryReceipt != winner.result.DeliveryReceipt {
		t.Fatalf("idempotent retry changed result: retry=%#v err=%v winner=%#v", retry, err, winner.result)
	}
	expiredRetry, err := store.RedeemPairingBundle(bundlePayload, winnerPublic, "renamed again", now.Add(2*time.Hour))
	if err != nil || expiredRetry.Grant != winner.result.Grant || expiredRetry.DeliveryReceipt != winner.result.DeliveryReceipt {
		t.Fatalf("lost-response recovery after ticket expiry changed result: retry=%#v err=%v winner=%#v", expiredRetry, err, winner.result)
	}
	loserPublic := clientB.PublicKey
	if winner.result.SubjectKeyFingerprint == clientB.Fingerprint {
		loserPublic = clientA.PublicKey
	}
	if _, err := store.RedeemPairingBundle(bundlePayload, loserPublic, "loser", now.Add(2*time.Hour)); !errors.Is(err, ErrPairingTicketConsumed) {
		t.Fatalf("expired ticket bound to another key error = %v", err)
	}
	if _, err := store.RedeemPairingBundle(bundlePayload, winnerPublic, "winner", now.Add(defaultDeliveryGrace)); !errors.Is(err, ErrPairingTicketConsumed) {
		t.Fatalf("delivery grace exact expiry error = %v", err)
	}
	beforeReadOnly, err := os.Stat(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(winner.result.Grant, identity.Fingerprint, now.Add(time.Minute), store); err != nil {
		t.Fatalf("verify active grant: %v", err)
	}
	if len(store.ListClientAccess()) != 1 {
		t.Fatal("read-only access projection lost grant")
	}
	afterReadOnly, err := os.Stat(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(beforeReadOnly, afterReadOnly) {
		t.Fatal("ordinary capability verification or access listing rewrote AccessStore")
	}
	storedPayload, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(storedPayload, []byte(winner.result.Grant)) || bytes.Contains(storedPayload, []byte(winner.result.DeliveryReceipt)) ||
		bytes.Contains(storedPayload, []byte("anytty-grant-v3")) || bytes.Contains(storedPayload, bundlePayload) {
		t.Fatal("AccessStore persisted raw pairing bundle, grant, or delivery receipt")
	}
	unknownGrant, err := Issue(identity.PrivateKey, Claims{
		GrantID: "grant-outside-store", IssuerDeviceID: identity.DeviceID, SubjectKeyFingerprint: winner.result.SubjectKeyFingerprint,
		Policy: DefaultPersistentPolicy(), IssuedAt: now, ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(unknownGrant, identity.Fingerprint, now.Add(time.Minute), store); !errors.Is(err, ErrGrantRevoked) {
		t.Fatalf("grant absent from AccessStore must fail closed, got %v", err)
	}
	expiredBundle, _, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultViewOnlyPolicy(), TicketTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	expiredPayload, err := EncodePairingBundle(expiredBundle)
	if err != nil {
		t.Fatal(err)
	}
	unusedClient, _ := GenerateClientAccessIdentity("endpoint-expired", rand.Reader)
	if _, err := store.RedeemPairingBundle(expiredPayload, unusedClient.PublicKey, "expired", now.Add(time.Minute+ClockSkewTolerance)); !errors.Is(err, ErrPairingTicketExpired) {
		t.Fatalf("unconsumed expired ticket error = %v", err)
	}
	beforeRevokeRevision := store.AccessProjectionRevision()
	if beforeRevokeRevision == 0 {
		t.Fatal("grant creation did not advance access projection revision")
	}
	if !store.GrantActive(winner.result.GrantID, winner.result.ExpiresAt, now) {
		t.Fatal("grant is not active before durable revoke")
	}
	if _, err := store.RevokeGrant(winner.result.GrantID); err != nil {
		t.Fatal(err)
	}
	if store.AccessProjectionRevision() != beforeRevokeRevision+1 {
		t.Fatalf("revoke revision = %d, want %d", store.AccessProjectionRevision(), beforeRevokeRevision+1)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now.Add(time.Minute) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reloaded.Close() })
	if !reloaded.Revoked(winner.result.GrantID) || len(reloaded.ListClientAccess()) != 1 {
		t.Fatalf("access truth did not survive restart: %#v", reloaded.ListClientAccess())
	}
	if reloaded.GrantActive(winner.result.GrantID, winner.result.ExpiresAt, now.Add(time.Minute)) {
		t.Fatal("revoked grant became active after restart")
	}
	if reloaded.AccessProjectionRevision() != beforeRevokeRevision+1 {
		t.Fatalf("reloaded access projection revision = %d", reloaded.AccessProjectionRevision())
	}
	if _, err := Verify(winner.result.Grant, identity.Fingerprint, now.Add(time.Minute), reloaded); !errors.Is(err, ErrGrantRevoked) {
		t.Fatalf("reloaded revocation error = %v", err)
	}
}

func TestCredentialStoreRejectsUnsafeOrMissingRef(t *testing.T) {
	store := NewCredentialStore(t.TempDir())
	for _, ref := range []string{"", "../escape", "with space", "/absolute"} {
		if _, err := store.LoadOrCreateIdentity(ref, "endpoint-1", rand.Reader); err == nil {
			t.Fatalf("unsafe ref %q was accepted", ref)
		}
	}
	if _, err := store.Resolve("missing"); err == nil {
		t.Fatal("missing credential ref must fail")
	}
}

func TestAccessStoreRejectsBrokenTicketGrantLinkOnRestart(t *testing.T) {
	_, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	identity, _ := NewIdentity("device-corrupt", daemonPrivate)
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, claims, err := store.IssuePairingBundle(PairingIssueOptions{Policy: DefaultPersistentPolicy(), TicketTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	client, _ := GenerateClientAccessIdentity("endpoint-corrupt", rand.Reader)
	bundlePayload, err := EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RedeemPairingBundle(bundlePayload, client.PublicKey, "original", now); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	var state storedAccessState
	if err := json.Unmarshal(payload, &state); err != nil {
		t.Fatal(err)
	}
	record := state.Tickets[claims.TicketID]
	record.ClientLabel = "tampered"
	state.Tickets[claims.TicketID] = record
	payload, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAccessStore(dir, identity, AccessStoreOptions{}); err == nil {
		t.Fatal("corrupt ticket/grant linkage was accepted after restart")
	}
}

func TestCredentialStoreBackupCloudEdgeLocatorsDedupCapAndPreserve(t *testing.T) {
	store := NewCredentialStore(t.TempDir())
	credential, err := store.LoadOrCreateIdentity("account-backup", "endpoint-backup", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	daemonPublic, daemonPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	grant, err := Issue(daemonPrivate, Claims{
		GrantID: "grant-backup", IssuerDeviceID: "daemon-backup", IssuerDeviceFingerprint: Fingerprint(daemonPublic),
		SubjectKeyFingerprint: credential.Identity.Fingerprint,
		Policy:                AccessPolicy{Level: AccessLevelFull, Mode: GrantModePersistent, Origin: GrantOriginAccountAttested},
		IssuedAt:              now, NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour), RevocationID: "grant-backup", Nonce: "nonce-backup",
	})
	if err != nil {
		t.Fatal(err)
	}
	mustLocator := func(edgeID, endpoint string) []byte {
		payload, marshalErr := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.EdgeLocator{
			EdgeId: edgeID, PublicEndpoint: endpoint, ServerName: edgeID + ".example", CaCertificatePem: []byte("ca-" + edgeID),
		})
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		return payload
	}
	primary := mustLocator("edge-primary", "primary.example:443")
	if _, err := store.BindAccountGrant("account-backup", grant, Fingerprint(daemonPublic), []byte("cloud-grant"), primary, nil, now, BindGrantOptions{}); err != nil {
		t.Fatal(err)
	}

	// Build >8 locators including empty, duplicate EdgeID (with different endpoint), and duplicate raw bytes.
	rawFallback := []byte("opaque-raw-bytes")
	input := [][]byte{
		nil,
		mustLocator("edge-1", "e1.example:443"),
		mustLocator("edge-1", "e1-dup.example:443"), // duplicate EdgeId -> dropped
		mustLocator("edge-2", "e2.example:443"),
		rawFallback,
		append([]byte(nil), rawFallback...), // duplicate raw bytes -> dropped
		mustLocator("edge-3", "e3.example:443"),
		mustLocator("edge-4", "e4.example:443"),
		mustLocator("edge-5", "e5.example:443"),
		mustLocator("edge-6", "e6.example:443"),
		mustLocator("edge-7", "e7.example:443"),
		mustLocator("edge-8", "e8.example:443"), // exceeds cap of 8 -> dropped
	}
	if err := store.UpdateBackupCloudEdgeLocators(context.Background(), "account-backup", "endpoint-backup", input); err != nil {
		t.Fatalf("UpdateBackupCloudEdgeLocators: %v", err)
	}
	// Mutating input slices must not affect persisted locators.
	input[1][0] ^= 0xff

	resolved, err := store.Resolve("account-backup")
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.BackupCloudEdgeLocators) != maxBackupCloudEdgeLocators {
		t.Fatalf("backup locators count = %d, want %d", len(resolved.BackupCloudEdgeLocators), maxBackupCloudEdgeLocators)
	}
	if !bytes.Equal(resolved.BackupCloudEdgeLocators[0], mustLocator("edge-1", "e1.example:443")) {
		t.Fatal("first backup locator was mutated or incorrect")
	}
	if !bytes.Equal(resolved.BackupCloudEdgeLocators[2], rawFallback) {
		t.Fatal("raw backup locator mismatch")
	}
	if resolved.CapabilityGrant != grant || !bytes.Equal(resolved.CloudEdgeLocator, primary) || string(resolved.CloudRouteGrant) != "cloud-grant" {
		t.Fatal("UpdateBackupCloudEdgeLocators modified grant or primary locator")
	}

	// UpdateCloudEdgeLocator must preserve BackupCloudEdgeLocators.
	promoted := mustLocator("edge-2", "e2.example:443")
	if err := store.UpdateCloudEdgeLocator(context.Background(), "account-backup", "endpoint-backup", promoted); err != nil {
		t.Fatalf("UpdateCloudEdgeLocator: %v", err)
	}
	afterPromote, err := store.Resolve("account-backup")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(afterPromote.CloudEdgeLocator, promoted) || len(afterPromote.BackupCloudEdgeLocators) != maxBackupCloudEdgeLocators {
		t.Fatalf("UpdateCloudEdgeLocator lost backup locators: count=%d", len(afterPromote.BackupCloudEdgeLocators))
	}

	// BindAccountGrant must preserve BackupCloudEdgeLocators.
	if _, err := store.BindAccountGrant("account-backup", grant, Fingerprint(daemonPublic), []byte("cloud-grant-2"), promoted, nil, now.Add(time.Minute), BindGrantOptions{}); err != nil {
		t.Fatalf("BindAccountGrant: %v", err)
	}
	afterRebind, err := store.Resolve("account-backup")
	if err != nil {
		t.Fatal(err)
	}
	if len(afterRebind.BackupCloudEdgeLocators) != maxBackupCloudEdgeLocators {
		t.Fatalf("BindAccountGrant lost backup locators: count=%d", len(afterRebind.BackupCloudEdgeLocators))
	}

	// Endpoint mismatch must fail closed.
	if err := store.UpdateBackupCloudEdgeLocators(context.Background(), "account-backup", "wrong-endpoint", input); err == nil {
		t.Fatal("UpdateBackupCloudEdgeLocators accepted wrong endpoint")
	}
}
