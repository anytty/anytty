package remoteauth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadAccessStoreMigratesLegacyV4State(t *testing.T) {
	identity, err := NewIdentity("legacy-device", ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	clientPublic, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	legacy := legacyStoredAccessState{
		Version: 4, IssuerDeviceID: identity.DeviceID, IssuerFingerprint: identity.Fingerprint,
		Grants: map[string]legacyStoredAccessGrant{
			"grant-legacy": {
				Claims: legacyClaims{
					Version: 2, GrantID: "grant-legacy", IssuerDeviceID: identity.DeviceID, IssuerDeviceFingerprint: identity.Fingerprint,
					SubjectKeyFingerprint: Fingerprint(clientPublic), Scope: legacyScope{AllowDaemon: true, FileReadContent: true},
					IssuedAt: now, NotBefore: now, ExpiresAt: now.Add(time.Hour), RevocationID: "grant-legacy", Nonce: "legacy-nonce",
				},
				ClientLabel: "legacy client", AccessLabel: "legacy access",
			},
		},
		Tickets:                  map[string]legacyStoredPairingTicket{},
		AccessProjectionRevision: 1,
	}
	signingBytes, err := legacyStateSigningBytes(legacy)
	if err != nil {
		t.Fatal(err)
	}
	legacy.StateSignature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(identity.PrivateKey, signingBytes))
	payload, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, accessStoreFile), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	records := store.ListClientAccess()
	if len(records) != 1 || records[0].GrantID != "grant-legacy" || records[0].Policy.Level != AccessLevelFull || !records[0].Policy.Contains(DefaultPersistentPolicy()) {
		t.Fatalf("migrated records = %#v", records)
	}
	if !store.AllowsClientPublicKey(clientPublic, now) {
		t.Fatal("migrated grant did not admit its client key")
	}
}

func TestLoadAccessStoreMigratesLegacyV4StateWithRedeemedTicket(t *testing.T) {
	identity, err := NewIdentity("legacy-device", ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	clientPublic, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	subjectFP := Fingerprint(clientPublic)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ticketID := "ticket-legacy-redeemed"
	grantID := "grant-legacy-redeemed"
	receipt := pairingDeliveryReceipt(identity.PrivateKey, ticketID, subjectFP, grantID)
	legacy := legacyStoredAccessState{
		Version: 4, IssuerDeviceID: identity.DeviceID, IssuerFingerprint: identity.Fingerprint,
		Grants: map[string]legacyStoredAccessGrant{
			grantID: {
				Claims: legacyClaims{
					Version: 2, GrantID: grantID, IssuerDeviceID: identity.DeviceID, IssuerDeviceFingerprint: identity.Fingerprint,
					SubjectKeyFingerprint: subjectFP, Scope: legacyScope{AllowDaemon: true, FileReadContent: true},
					IssuedAt: now, NotBefore: now, ExpiresAt: now.Add(time.Hour), RevocationID: grantID, Nonce: "legacy-nonce",
				},
				ClientLabel: "legacy client", AccessLabel: "legacy access",
			},
		},
		Tickets: map[string]legacyStoredPairingTicket{
			ticketID: {
				Claims: legacyPairingTicketClaims{
					Version: 1, TicketID: ticketID, IssuerDeviceID: identity.DeviceID, IssuerDeviceFingerprint: identity.Fingerprint,
					ScopeCeiling: legacyScope{AllowDaemon: true, FileReadContent: true},
					IssuedAt: now.Add(-time.Minute), NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(9 * time.Minute),
					Nonce: "legacy-ticket-nonce", MaxRedemptions: 1,
				},
				TicketDigest:          payloadDigest([]byte("legacy-v4-ticket")),
				SubjectKeyFingerprint: subjectFP,
				ClientLabel:           "legacy client",
				AccessLabel:           "legacy access",
				GrantID:               grantID,
				ResultGrantDigest:     payloadDigest([]byte("legacy-v2-signed-grant-bytes")),
				DeliveryReceiptDigest: payloadDigest([]byte(receipt)),
				RedeemedAt:            now,
				DeliveryGraceUntil:    now.Add(24 * time.Hour),
			},
		},
		AccessProjectionRevision: 1,
	}
	signingBytes, err := legacyStateSigningBytes(legacy)
	if err != nil {
		t.Fatal(err)
	}
	legacy.StateSignature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(identity.PrivateKey, signingBytes))
	payload, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, accessStoreFile), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := LoadAccessStore(dir, identity, AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("LoadAccessStore failed on redeemed v4 ticket: %v", err)
	}
	defer store.Close()
	if !store.AllowsClientPublicKey(clientPublic, now) {
		t.Fatal("migrated grant did not admit its client key")
	}
}
