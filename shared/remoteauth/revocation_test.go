package remoteauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"sort"
	"testing"
	"time"
)

type revocationTestFixture struct {
	dir      string
	identity Identity
	store    *AccessStore
	now      time.Time
}

func newRevocationTestFixture(t *testing.T) *revocationTestFixture {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := NewIdentity("device-origin-revocation", privateKey)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &revocationTestFixture{dir: dir, identity: identity, store: store, now: now}
}

func (fixture *revocationTestFixture) issuePersistent(t *testing.T, origin GrantOrigin) PairingExchangeResult {
	t.Helper()
	client, err := GenerateClientAccessIdentity("endpoint-"+string(origin), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	result, err := fixture.store.IssuePersistentGrant(client.PublicKey, "client-"+string(origin), AccessPolicy{
		Level: AccessLevelFull, Mode: GrantModePersistent, Origin: origin,
	}, time.Hour, fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (fixture *revocationTestFixture) issueQRPairing(t *testing.T) PairingExchangeResult {
	t.Helper()
	bundle, _, err := fixture.store.IssuePairingBundle(PairingIssueOptions{
		Label: "qr pairing", Policy: DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	client, err := GenerateClientAccessIdentity("endpoint-qr", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	result, err := fixture.store.RedeemPairingBundle(payload, client.PublicKey, "qr client", fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (fixture *revocationTestFixture) issueAssist(t *testing.T) PairingExchangeResult {
	t.Helper()
	client, err := GenerateClientAccessIdentity("endpoint-assist", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	result, err := fixture.store.IssueEphemeralGrant(client.PublicKey, "assist client", DefaultEphemeralPolicy(GrantOriginAssistCode, AccessLevelViewOnly), 5*time.Minute, fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAccessStoreRevokeSubjectKeyByOriginPreservesOtherSubjectsAndOrigins(t *testing.T) {
	fixture := newRevocationTestFixture(t)
	accountA := fixture.issuePersistent(t, GrantOriginAccountAttested)
	accountB := fixture.issuePersistent(t, GrantOriginAccountAttested)
	qr := fixture.issueQRPairing(t)
	assist := fixture.issueAssist(t)
	revision := fixture.store.AccessProjectionRevision()

	revoked, err := fixture.store.RevokeSubjectKeyByOrigin(accountA.SubjectKeyFingerprint, GrantOriginAccountAttested)
	if err != nil {
		t.Fatal(err)
	}
	if len(revoked) != 1 || revoked[0] != accountA.GrantID {
		t.Fatalf("revoked grant ids = %v, want [%s]", revoked, accountA.GrantID)
	}
	if fixture.store.AccessProjectionRevision() != revision+1 {
		t.Fatalf("revision = %d, want %d", fixture.store.AccessProjectionRevision(), revision+1)
	}
	if !fixture.store.Revoked(accountA.GrantID) {
		t.Fatal("account-attested subject A grant is still active")
	}
	if fixture.store.Revoked(accountB.GrantID) || !fixture.store.GrantActive(accountB.GrantID, accountB.ExpiresAt, fixture.now) {
		t.Fatal("account-attested subject B was revoked")
	}
	if fixture.store.Revoked(qr.GrantID) || !fixture.store.GrantActive(qr.GrantID, qr.ExpiresAt, fixture.now) {
		t.Fatal("QR pairing grant was revoked")
	}
	if fixture.store.Revoked(assist.GrantID) || !fixture.store.GrantActive(assist.GrantID, assist.ExpiresAt, fixture.now) {
		t.Fatal("assist grant was revoked")
	}
	if _, err := Verify(accountA.Grant, fixture.identity.Fingerprint, fixture.now, fixture.store); !errors.Is(err, ErrGrantRevoked) {
		t.Fatalf("revoked account grant verify error = %v", err)
	}
	if _, err := Verify(accountB.Grant, fixture.identity.Fingerprint, fixture.now, fixture.store); err != nil {
		t.Fatalf("other account grant verify error = %v", err)
	}

	revision = fixture.store.AccessProjectionRevision()
	revoked, err = fixture.store.RevokeSubjectKeyByOrigin(accountA.SubjectKeyFingerprint, GrantOriginAccountAttested)
	if err != nil {
		t.Fatal(err)
	}
	if len(revoked) != 0 || fixture.store.AccessProjectionRevision() != revision {
		t.Fatalf("idempotent revoke returned %v revision %d, want empty and %d", revoked, fixture.store.AccessProjectionRevision(), revision)
	}

	revision = fixture.store.AccessProjectionRevision()
	revoked, err = fixture.store.RevokeSubjectKeyByOrigin(accountB.SubjectKeyFingerprint, GrantOriginAssistCode)
	if err != nil {
		t.Fatal(err)
	}
	if len(revoked) != 0 || fixture.store.AccessProjectionRevision() != revision || fixture.store.Revoked(accountB.GrantID) {
		t.Fatalf("partial origin match mutated state: revoked=%v revision=%d", revoked, fixture.store.AccessProjectionRevision())
	}

	if _, err := fixture.store.RevokeSubjectKeyByOrigin("   ", GrantOriginAccountAttested); err == nil {
		t.Fatal("empty subject fingerprint was accepted")
	}
}

func TestAccessStoreRevokeAllByOriginOnlyAccountAttested(t *testing.T) {
	fixture := newRevocationTestFixture(t)
	accountA := fixture.issuePersistent(t, GrantOriginAccountAttested)
	accountB := fixture.issuePersistent(t, GrantOriginAccountAttested)
	qr := fixture.issueQRPairing(t)
	assist := fixture.issueAssist(t)
	revision := fixture.store.AccessProjectionRevision()

	revoked, err := fixture.store.RevokeAllByOrigin(GrantOriginAccountAttested)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{accountA.GrantID, accountB.GrantID}
	sort.Strings(want)
	if len(revoked) != len(want) || revoked[0] != want[0] || revoked[1] != want[1] {
		t.Fatalf("revoked grant ids = %v, want %v", revoked, want)
	}
	if fixture.store.AccessProjectionRevision() != revision+1 {
		t.Fatalf("revision = %d, want one increment from %d", fixture.store.AccessProjectionRevision(), revision)
	}
	if fixture.store.Revoked(qr.GrantID) || !fixture.store.GrantActive(qr.GrantID, qr.ExpiresAt, fixture.now) {
		t.Fatal("RevokeAllByOrigin removed a QR pairing grant")
	}
	if fixture.store.Revoked(assist.GrantID) || !fixture.store.GrantActive(assist.GrantID, assist.ExpiresAt, fixture.now) {
		t.Fatal("RevokeAllByOrigin removed an assist grant")
	}
	revision = fixture.store.AccessProjectionRevision()
	if revoked, err := fixture.store.RevokeAllByOrigin(GrantOriginAccountAttested); err != nil || len(revoked) != 0 {
		t.Fatalf("idempotent RevokeAllByOrigin = %v, %v", revoked, err)
	}
	if fixture.store.AccessProjectionRevision() != revision {
		t.Fatalf("idempotent RevokeAllByOrigin changed revision to %d", fixture.store.AccessProjectionRevision())
	}

	if err := fixture.store.Close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadAccessStore(fixture.dir, fixture.identity, AccessStoreOptions{Now: func() time.Time { return fixture.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reloaded.Close() })
	if !reloaded.Revoked(accountA.GrantID) || !reloaded.Revoked(accountB.GrantID) {
		t.Fatal("reloaded store lost account-attested revocations")
	}
	if reloaded.Revoked(qr.GrantID) || !reloaded.GrantActive(qr.GrantID, qr.ExpiresAt, fixture.now) {
		t.Fatal("reloaded store revoked a QR pairing grant")
	}
	for _, result := range []PairingExchangeResult{accountA, accountB} {
		if _, err := Verify(result.Grant, fixture.identity.Fingerprint, fixture.now, reloaded); !errors.Is(err, ErrGrantRevoked) {
			t.Fatalf("reloaded revoked grant verify error = %v", err)
		}
	}
	if _, err := Verify(qr.Grant, fixture.identity.Fingerprint, fixture.now, reloaded); err != nil {
		t.Fatalf("reloaded QR grant verify error = %v", err)
	}
}

func TestAccessStoreRevokeByOriginPrePublishFailureKeepsGrantsActive(t *testing.T) {
	fixture := newRevocationTestFixture(t)
	account := fixture.issuePersistent(t, GrantOriginAccountAttested)
	qr := fixture.issueQRPairing(t)
	revision := fixture.store.AccessProjectionRevision()
	originalWriter := fixture.store.writeFile
	injected := errors.New("injected origin revoke failure")
	fixture.store.writeFile = func(string, []byte) error { return injected }
	if _, err := fixture.store.RevokeAllByOrigin(GrantOriginAccountAttested); !errors.Is(err, injected) {
		t.Fatalf("RevokeAllByOrigin error = %v", err)
	}
	fixture.store.writeFile = originalWriter
	if fixture.store.Revoked(account.GrantID) || !fixture.store.GrantActive(account.GrantID, account.ExpiresAt, fixture.now) {
		t.Fatal("pre-publish failure changed account grant truth")
	}
	if fixture.store.AccessProjectionRevision() != revision {
		t.Fatalf("pre-publish failure revision = %d, want %d", fixture.store.AccessProjectionRevision(), revision)
	}
	if fixture.store.Revoked(qr.GrantID) {
		t.Fatal("pre-publish failure touched a QR grant")
	}
}
