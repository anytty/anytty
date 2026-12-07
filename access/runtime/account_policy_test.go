package accessruntime

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	cloud "github.com/anytty/anytty/access/cloud"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestDynamicAccountAttestationPolicyObservesRuntimeEnrollment(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "cloud-enrollment.json")
	policy := NewDynamicAccountAttestationPolicy(path)
	policy.Now = func() time.Time { return now }
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	attestation := signedAccountAttestation(t, controllerPrivate, "controller-key-1", "daemon-cloud", "account-policy", clientPublic, now)
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("missing enrollment error = %v", err)
	}
	writeEnrollmentRecord(t, path, "daemon-cloud", "account-policy", controllerPublic, "controller-key-1")
	claims, err := policy.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic)
	if err != nil || claims.AccountID != "account-policy" || claims.DaemonID != "daemon-cloud" {
		t.Fatalf("runtime enrollment claims=%+v err=%v", claims, err)
	}

	// Rotating the Controller key makes the old attestation fail immediately
	// and the new key's attestation pass, without recreating the verifier.
	newPublic, newPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	writeEnrollmentRecord(t, path, "daemon-cloud", "account-policy", newPublic, "controller-key-2")
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("rotated key accepted old attestation: %v", err)
	}
	oldKeyID := signedAccountAttestation(t, newPrivate, "controller-key-1", "daemon-cloud", "account-policy", clientPublic, now)
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), oldKeyID, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("rotated record accepted stale KeyID: %v", err)
	}
	rotated := signedAccountAttestation(t, newPrivate, "controller-key-2", "daemon-cloud", "account-policy", clientPublic, now)
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), rotated, clientPublic); err != nil {
		t.Fatalf("rotated record rejected new attestation: %v", err)
	}

	// A different Cloud account in the record must stop matching the old
	// account's attestation and accept the new account's attestation.
	writeEnrollmentRecord(t, path, "daemon-cloud", "account-other", newPublic, "controller-key-2")
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), rotated, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("replaced account record accepted old attestation: %v", err)
	}
	reaccounted := signedAccountAttestation(t, newPrivate, "controller-key-2", "daemon-cloud", "account-other", clientPublic, now)
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), reaccounted, clientPublic); err != nil {
		t.Fatalf("replaced account record rejected new attestation: %v", err)
	}

	// A different Cloud daemon ID in the record must stop matching the old
	// daemon's attestation.
	writeEnrollmentRecord(t, path, "daemon-other", "account-other", newPublic, "controller-key-2")
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), reaccounted, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("replaced daemon record accepted old attestation: %v", err)
	}

	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), rotated, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("corrupt record error = %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), rotated, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("removed record error = %v", err)
	}
}

func signedAccountAttestation(t *testing.T, key ed25519.PrivateKey, keyID, daemonID, accountID string, clientPublic ed25519.PublicKey, now time.Time) *cloudv1.AccountDeviceAttestation {
	t.Helper()
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: accountID, DaemonId: daemonID, ClientPublicKey: append([]byte(nil), clientPublic...),
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(5 * time.Minute)),
	}
	if err := remoteauth.SignAccountDeviceAttestation(key, keyID, attestation); err != nil {
		t.Fatal(err)
	}
	return attestation
}

func writeEnrollmentRecord(t *testing.T, path, daemonID, accountID string, publicKey ed25519.PublicKey, keyID string) {
	t.Helper()
	locatorPayload, err := proto.Marshal(&cloudv1.EdgeLocator{EdgeId: "edge-1", PublicEndpoint: "edge.example:443", ServerName: "edge.example", CaCertificatePem: []byte("ca")})
	if err != nil {
		t.Fatal(err)
	}
	locatorDigest := sha256.Sum256(locatorPayload)
	claimsPayload, err := proto.Marshal(&cloudv1.DaemonBindingClaims{DaemonId: daemonID, AccountId: accountID, EdgeId: "edge-1", EdgeLocatorSha256: locatorDigest[:]})
	if err != nil {
		t.Fatal(err)
	}
	bindingPayload, err := proto.Marshal(&cloudv1.SignedEnvelope{KeyId: "binding-key", Payload: claimsPayload, Signature: []byte("signature")})
	if err != nil {
		t.Fatal(err)
	}
	record := cloud.EnrollmentRecord{
		DaemonID: daemonID, AccountID: accountID, DisplayName: "Dynamic Account Daemon",
		DaemonBinding: bindingPayload, EdgeLocator: locatorPayload, EnrolledAt: time.Now().UTC(),
		AccountAttestationPublicKey: append([]byte(nil), publicKey...), AccountAttestationKeyID: keyID,
	}
	if err := cloud.SaveRecord(path, record); err != nil {
		t.Fatal(err)
	}
}

func TestAccountAttestationPolicyBindsCloudDaemonIDNotDeviceID(t *testing.T) {
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	attestation := signedAccountAttestation(t, controllerPrivate, "controller-account-key", "daemon-cloud-id", "account-policy", clientPublic, now)
	policy := AccountAttestationPolicy{AccountID: "account-policy", DaemonID: "daemon-cloud-id", KeyID: "controller-account-key", PublicKey: controllerPublic, Now: func() time.Time { return now }}
	claims, err := policy.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic)
	if err != nil || claims.DaemonID != "daemon-cloud-id" || claims.AccountID != "account-policy" {
		t.Fatalf("account claims = %+v err=%v", claims, err)
	}
	devicePolicy := AccountAttestationPolicy{AccountID: "account-policy", DaemonID: "device-identity", KeyID: "controller-account-key", PublicKey: controllerPublic, Now: func() time.Time { return now }}
	if _, err := devicePolicy.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("policy accepted the daemon ID as the transport device ID: %v", err)
	}
	otherAccount := signedAccountAttestation(t, controllerPrivate, "controller-account-key", "daemon-cloud-id", "account-other", clientPublic, now)
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), otherAccount, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("policy accepted another account: %v", err)
	}
	otherClient, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), attestation, otherClient); !errors.Is(err, remoteauth.ErrAccountMismatch) {
		t.Fatalf("client key mismatch error = %v", err)
	}
}

func TestAccountAttestationPolicyRequiresEnrollmentKeyID(t *testing.T) {
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	attestation := signedAccountAttestation(t, controllerPrivate, "controller-key-1", "daemon-cloud-id", "account-policy", clientPublic, now)
	policy := AccountAttestationPolicy{
		AccountID: "account-policy", DaemonID: "daemon-cloud-id", KeyID: "controller-key-1",
		PublicKey: controllerPublic, Now: func() time.Time { return now },
	}
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic); err != nil {
		t.Fatalf("correct KeyID rejected: %v", err)
	}
	for name, keyID := range map[string]string{"empty": "", "other": "controller-key-2"} {
		t.Run(name, func(t *testing.T) {
			candidate := policy
			candidate.KeyID = keyID
			if _, err := candidate.VerifyAccountDeviceAttestation(context.Background(), attestation, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
				t.Fatalf("policy KeyID %q error = %v", keyID, err)
			}
		})
	}
	mismatched := signedAccountAttestation(t, controllerPrivate, "controller-key-2", "daemon-cloud-id", "account-policy", clientPublic, now)
	if _, err := policy.VerifyAccountDeviceAttestation(context.Background(), mismatched, clientPublic); !errors.Is(err, remoteauth.ErrAccountAttestationInvalid) {
		t.Fatalf("attestation KeyID mismatch error = %v", err)
	}
}
