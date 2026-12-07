package cloud

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/proto"
)

func TestEnrollmentRecordV3RoundTripsAndRejectsV2(t *testing.T) {
	locatorPayload, err := proto.Marshal(&cloudv1.EdgeLocator{EdgeId: "edge-1", PublicEndpoint: "edge.example:443", ServerName: "edge.example", CaCertificatePem: []byte("ca")})
	if err != nil {
		t.Fatal(err)
	}
	locatorDigest := sha256.Sum256(locatorPayload)
	claimsPayload, err := proto.Marshal(&cloudv1.DaemonBindingClaims{DaemonId: "daemon-1", AccountId: "account-1", EdgeId: "edge-1", EdgeLocatorSha256: locatorDigest[:]})
	if err != nil {
		t.Fatal(err)
	}
	bindingPayload, err := proto.Marshal(&cloudv1.SignedEnvelope{KeyId: "binding-key", Payload: claimsPayload, Signature: []byte("signature")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cloud-enrollment.json")
	record := EnrollmentRecord{DaemonID: "daemon-1", AccountID: "account-1", DisplayName: "Office Mac", DaemonBinding: bindingPayload, EdgeLocator: locatorPayload, EnrolledAt: time.Now().UTC()}
	if err := SaveRecord(path, record); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRecord(path)
	if err != nil || loaded.Version != recordVersion || loaded.DaemonID != record.DaemonID {
		t.Fatalf("loaded record=%+v err=%v", loaded, err)
	}
	tampered := loaded
	tampered.EdgeLocator = append([]byte(nil), loaded.EdgeLocator...)
	tampered.EdgeLocator[len(tampered.EdgeLocator)-1] ^= 0xff
	if err := tampered.Validate(); err == nil {
		t.Fatal("record accepted an Edge locator not covered by the daemon binding")
	}
	if err := os.WriteFile(path, []byte(`{"version":2,"daemon_id":"daemon-1","account_id":"account-1","daemon_binding":"","edge_locator":"","enrolled_at":"2026-07-29T00:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRecord(path); err == nil {
		t.Fatal("v2 enrollment record was accepted")
	}
}

func TestEnrollmentRecordRoundTripsAccountAttestationTrust(t *testing.T) {
	locatorPayload, err := proto.Marshal(&cloudv1.EdgeLocator{EdgeId: "edge-1", PublicEndpoint: "edge.example:443", ServerName: "edge.example", CaCertificatePem: []byte("ca")})
	if err != nil {
		t.Fatal(err)
	}
	locatorDigest := sha256.Sum256(locatorPayload)
	claimsPayload, err := proto.Marshal(&cloudv1.DaemonBindingClaims{DaemonId: "daemon-1", AccountId: "account-1", EdgeId: "edge-1", EdgeLocatorSha256: locatorDigest[:]})
	if err != nil {
		t.Fatal(err)
	}
	bindingPayload, err := proto.Marshal(&cloudv1.SignedEnvelope{KeyId: "binding-key", Payload: claimsPayload, Signature: []byte("signature")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cloud-enrollment.json")
	record := EnrollmentRecord{
		DaemonID: "daemon-1", AccountID: "account-1", DisplayName: "Office Mac", DaemonBinding: bindingPayload,
		EdgeLocator: locatorPayload, EnrolledAt: time.Now().UTC(),
		AccountAttestationPublicKey: make([]byte, 32), AccountAttestationKeyID: "account-key-1",
	}
	if err := SaveRecord(path, record); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded.AccountAttestationPublicKey) != string(record.AccountAttestationPublicKey) || loaded.AccountAttestationKeyID != record.AccountAttestationKeyID {
		t.Fatalf("account trust material = %q %q", loaded.AccountAttestationPublicKey, loaded.AccountAttestationKeyID)
	}
	broken := loaded
	broken.AccountAttestationKeyID = ""
	if err := broken.Validate(); err == nil {
		t.Fatal("record accepted partial account-attestation trust material")
	}
}

func TestEnrollmentRecordAccountRevocationCursorRoundTripsAndAcceptsOldRecords(t *testing.T) {
	locatorPayload, err := proto.Marshal(&cloudv1.EdgeLocator{EdgeId: "edge-1", PublicEndpoint: "edge.example:443", ServerName: "edge.example", CaCertificatePem: []byte("ca")})
	if err != nil {
		t.Fatal(err)
	}
	locatorDigest := sha256.Sum256(locatorPayload)
	claimsPayload, err := proto.Marshal(&cloudv1.DaemonBindingClaims{DaemonId: "daemon-1", AccountId: "account-1", EdgeId: "edge-1", EdgeLocatorSha256: locatorDigest[:]})
	if err != nil {
		t.Fatal(err)
	}
	bindingPayload, err := proto.Marshal(&cloudv1.SignedEnvelope{KeyId: "binding-key", Payload: claimsPayload, Signature: []byte("signature")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cloud-enrollment.json")
	record := EnrollmentRecord{
		DaemonID: "daemon-1", AccountID: "account-1", DisplayName: "Office Mac", DaemonBinding: bindingPayload,
		EdgeLocator: locatorPayload, EnrolledAt: time.Now().UTC(), AccountRevocationSeq: 42,
	}
	if err := SaveRecord(path, record); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AccountRevocationSeq != 42 {
		t.Fatalf("account revocation seq = %d, want 42", loaded.AccountRevocationSeq)
	}

	// Old v3 records have no cursor field at all. Removing it must remain valid
	// and decode as zero rather than being rejected as an unknown/missing field.
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "account_revocation_seq")
	payload, err = json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	legacy, err := LoadRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.AccountRevocationSeq != 0 {
		t.Fatalf("legacy account revocation seq = %d, want 0", legacy.AccountRevocationSeq)
	}
	if err := SaveRecord(path, legacy); err != nil {
		t.Fatal(err)
	}
	roundTripped, err := LoadRecord(path)
	if err != nil || roundTripped.AccountRevocationSeq != 0 {
		t.Fatalf("zero cursor roundtrip = %d, %v", roundTripped.AccountRevocationSeq, err)
	}
}
