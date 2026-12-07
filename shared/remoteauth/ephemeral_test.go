package remoteauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"
)

func TestEphemeralGrantIsMemoryOnlyAndRevocable(t *testing.T) {
	identity, err := NewIdentity("device-ephemeral", ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := LoadAccessStore(t.TempDir(), identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	client, _ := GenerateClientAccessIdentity("ephemeral-client", rand.Reader)
	now := time.Now().UTC()
	result, err := store.IssueEphemeralGrant(client.PublicKey, "assistant", DefaultEphemeralPolicy(GrantOriginAssistCode, AccessLevelViewOnly), 5*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := Verify(result.Grant, identity.Fingerprint, now, store)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Policy.Mode != GrantModeEphemeral || claims.Policy.Level != AccessLevelViewOnly || claims.Policy.Origin != GrantOriginAssistCode {
		t.Fatalf("ephemeral claims = %#v", claims)
	}
	if !store.Revoked(result.GrantID) == false {
		t.Fatal("new ephemeral grant was unexpectedly revoked")
	}
	if !store.RevokeEphemeralGrant(result.GrantID) {
		t.Fatal("ephemeral grant was not revoked")
	}
	if _, err := Verify(result.Grant, identity.Fingerprint, now, store); err == nil {
		t.Fatal("revoked ephemeral grant was accepted")
	}
	// The grant must not be persisted across a store reload.
	store2, err := LoadAccessStore(t.TempDir(), identity, AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	if store2.Revoked(result.GrantID) != true {
		t.Fatal("ephemeral grant leaked into persistent store")
	}
}
