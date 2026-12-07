package cloud

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	revocationTestDaemonID  = "daemon-account-revocation"
	revocationTestAccountID = "account-account-revocation"
)

func newRevocationTestRuntime(t *testing.T, revoker func([]string)) (*Runtime, *remoteauth.AccessStore, string) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := remoteauth.NewIdentity(revocationTestDaemonID, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	locator := &cloudv1.EdgeLocator{EdgeId: "edge-account-revocation", PublicEndpoint: "edge.example:443", ServerName: "edge.example", CaCertificatePem: []byte("ca")}
	record := daemonEnrollmentRecord(t, revocationTestDaemonID, revocationTestAccountID, identity, locator)
	recordPath := filepath.Join(t.TempDir(), "cloud-enrollment.json")
	if err := SaveRecord(recordPath, record); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{
		config: Config{Record: record, RecordPath: recordPath, Identity: identity, AccessStore: store, GrantRevoker: revoker},
		record: record, cloudSessions: make(map[string]*cloudSession), recordChanges: make(chan struct{}, 1),
	}
	return runtime, store, recordPath
}

func issueRevocationTestGrant(t *testing.T, store *remoteauth.AccessStore, origin remoteauth.GrantOrigin) remoteauth.PairingExchangeResult {
	t.Helper()
	client, err := remoteauth.GenerateClientAccessIdentity("endpoint-"+string(origin), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.IssuePersistentGrant(client.PublicKey, "client-"+string(origin), remoteauth.AccessPolicy{
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: origin,
	}, time.Hour, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func revocationCommand(generation uint64, revocations ...*cloudv1.AccountSubjectRevocation) *cloudv1.DaemonSubjectRevocationCommand {
	return &cloudv1.DaemonSubjectRevocationCommand{AgentGeneration: generation, Revocations: revocations}
}

func accountRevocation(seq uint64, fingerprint string) *cloudv1.AccountSubjectRevocation {
	return &cloudv1.AccountSubjectRevocation{
		AccountId: revocationTestAccountID, RevocationSeq: seq, SubjectKeyFingerprint: fingerprint,
		RevokedAt: timestamppb.Now(), Reason: "account device removed",
	}
}

func TestApplySubjectRevocationsClosesOnlyMatchingAccountOriginGrants(t *testing.T) {
	var revokedCalls [][]string
	runtime, store, recordPath := newRevocationTestRuntime(t, func(grantIDs []string) {
		revokedCalls = append(revokedCalls, append([]string(nil), grantIDs...))
	})
	clientA := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	clientB := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	qr := issueRevocationTestGrant(t, store, remoteauth.GrantOriginQRClaim)

	result := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(5, clientA.SubjectKeyFingerprint)))
	if !result.GetApplied() || result.GetAppliedRevocationSeq() != 5 || result.GetErrorMessage() != "" {
		t.Fatalf("revocation result = %+v", result)
	}
	if len(revokedCalls) != 1 || len(revokedCalls[0]) != 1 || revokedCalls[0][0] != clientA.GrantID {
		t.Fatalf("grant revoker calls = %v, want [[%s]]", revokedCalls, clientA.GrantID)
	}
	if !store.Revoked(clientA.GrantID) {
		t.Fatal("account-attested subject A grant was not revoked")
	}
	if store.Revoked(clientB.GrantID) || store.Revoked(qr.GrantID) {
		t.Fatal("revocation touched another subject or a QR grant")
	}
	if runtime.currentRecord().AccountRevocationSeq != 5 {
		t.Fatalf("in-memory cursor = %d, want 5", runtime.currentRecord().AccountRevocationSeq)
	}
	loaded, err := LoadRecord(recordPath)
	if err != nil || loaded.AccountRevocationSeq != 5 {
		t.Fatalf("persisted cursor = %d, err=%v", loaded.AccountRevocationSeq, err)
	}
	if _, err := remoteauth.Verify(clientA.Grant, runtime.config.Identity.Fingerprint, time.Now().UTC(), store); !errors.Is(err, remoteauth.ErrGrantRevoked) {
		t.Fatalf("revoked grant verify error = %v", err)
	}
	if _, err := remoteauth.Verify(qr.Grant, runtime.config.Identity.Fingerprint, time.Now().UTC(), store); err != nil {
		t.Fatalf("QR grant verify error = %v", err)
	}

	revision := store.AccessProjectionRevision()
	duplicate := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(5, clientA.SubjectKeyFingerprint)))
	if !duplicate.GetApplied() || duplicate.GetAppliedRevocationSeq() != 5 || len(revokedCalls) != 1 {
		t.Fatalf("duplicate result = %+v calls=%v", duplicate, revokedCalls)
	}
	lower := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(4, clientB.SubjectKeyFingerprint)))
	if !lower.GetApplied() || lower.GetAppliedRevocationSeq() != 5 || store.Revoked(clientB.GrantID) || len(revokedCalls) != 1 {
		t.Fatalf("lower replay result = %+v calls=%v", lower, revokedCalls)
	}
	if store.AccessProjectionRevision() != revision {
		t.Fatalf("idempotent replay changed store revision to %d", store.AccessProjectionRevision())
	}
	higher := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(8, clientB.SubjectKeyFingerprint)))
	if !higher.GetApplied() || higher.GetAppliedRevocationSeq() != 8 || !store.Revoked(clientB.GrantID) || len(revokedCalls) != 2 {
		t.Fatalf("higher result = %+v calls=%v", higher, revokedCalls)
	}
	if store.Revoked(qr.GrantID) {
		t.Fatal("QR grant was revoked by a higher account sequence")
	}

	reloaded, err := LoadRecord(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	recreated := &Runtime{config: Config{Identity: runtime.config.Identity, AccessStore: store, RecordPath: recordPath}, record: reloaded, recordChanges: make(chan struct{}, 1)}
	if recreated.currentRecord().AccountRevocationSeq != 8 {
		t.Fatalf("recreated runtime cursor = %d, want 8", recreated.currentRecord().AccountRevocationSeq)
	}
	replay := recreated.applySubjectRevocations(7, revocationCommand(7, accountRevocation(8, clientB.SubjectKeyFingerprint)))
	if !replay.GetApplied() || replay.GetAppliedRevocationSeq() != 8 || len(revokedCalls) != 2 {
		t.Fatalf("recreated duplicate result = %+v calls=%v", replay, revokedCalls)
	}
}

func TestApplySubjectRevocationsValidationFailsClosed(t *testing.T) {
	runtime, store, _ := newRevocationTestRuntime(t, nil)
	grant := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	revision := store.AccessProjectionRevision()
	tests := []struct {
		name    string
		command *cloudv1.DaemonSubjectRevocationCommand
	}{
		{name: "stale generation", command: revocationCommand(6, accountRevocation(1, grant.SubjectKeyFingerprint))},
		{name: "wrong account", command: revocationCommand(7, &cloudv1.AccountSubjectRevocation{AccountId: "other-account", RevocationSeq: 1, SubjectKeyFingerprint: grant.SubjectKeyFingerprint})},
		{name: "empty fingerprint", command: revocationCommand(7, accountRevocation(1, "  "))},
		{name: "zero sequence", command: revocationCommand(7, accountRevocation(0, grant.SubjectKeyFingerprint))},
		{name: "invalid timestamp", command: revocationCommand(7, &cloudv1.AccountSubjectRevocation{AccountId: revocationTestAccountID, RevocationSeq: 1, SubjectKeyFingerprint: grant.SubjectKeyFingerprint, RevokedAt: &timestamppb.Timestamp{Seconds: math.MaxInt64}})},
		{name: "ambiguous duplicate", command: revocationCommand(7, accountRevocation(1, grant.SubjectKeyFingerprint), accountRevocation(1, "another-fingerprint"))},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := runtime.applySubjectRevocations(7, test.command)
			if result.GetApplied() || result.GetErrorMessage() == "" || result.GetAppliedRevocationSeq() != 0 {
				t.Fatalf("result = %+v", result)
			}
			if !store.GrantActive(grant.GrantID, grant.ExpiresAt, time.Now().UTC()) || store.AccessProjectionRevision() != revision {
				t.Fatal("validation failure mutated authorization state")
			}
		})
	}

	sameFingerprint := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(3, grant.SubjectKeyFingerprint), accountRevocation(3, grant.SubjectKeyFingerprint)))
	if !sameFingerprint.GetApplied() || sameFingerprint.GetAppliedRevocationSeq() != 3 || !store.Revoked(grant.GrantID) {
		t.Fatalf("same-fingerprint duplicate result = %+v", sameFingerprint)
	}
}

func TestApplySubjectRevocationsRecordSaveFailureReplaysFromPreviousCursor(t *testing.T) {
	var revokedCalls int
	runtime, store, recordPath := newRevocationTestRuntime(t, func([]string) { revokedCalls++ })
	grant := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	runtime.config.RecordPath = t.TempDir()
	result := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(4, grant.SubjectKeyFingerprint)))
	if result.GetApplied() || result.GetErrorMessage() == "" || result.GetAppliedRevocationSeq() != 0 {
		t.Fatalf("save failure result = %+v", result)
	}
	if runtime.currentRecord().AccountRevocationSeq != 0 {
		t.Fatalf("save failure advanced in-memory cursor to %d", runtime.currentRecord().AccountRevocationSeq)
	}
	if !store.Revoked(grant.GrantID) || revokedCalls != 1 {
		t.Fatal("store revocation/callback did not happen before cursor persistence")
	}

	runtime.config.RecordPath = recordPath
	replay := runtime.applySubjectRevocations(7, revocationCommand(7, accountRevocation(4, grant.SubjectKeyFingerprint)))
	if !replay.GetApplied() || replay.GetAppliedRevocationSeq() != 4 {
		t.Fatalf("replay result = %+v", replay)
	}
	if revokedCalls != 1 {
		t.Fatalf("idempotent store replay called revoker %d times", revokedCalls)
	}
	loaded, err := LoadRecord(recordPath)
	if err != nil || loaded.AccountRevocationSeq != 4 {
		t.Fatalf("replayed cursor = %d, err=%v", loaded.AccountRevocationSeq, err)
	}
}

func TestApplyDeletedRevokesOnlyAccountOriginGrants(t *testing.T) {
	var revokedCalls [][]string
	runtime, store, recordPath := newRevocationTestRuntime(t, func(grantIDs []string) {
		revokedCalls = append(revokedCalls, append([]string(nil), grantIDs...))
	})
	account := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	secondAccount := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	qr := issueRevocationTestGrant(t, store, remoteauth.GrantOriginQRClaim)
	assist := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAssistCode)

	if err := runtime.applyDaemonState(context.Background(), daemonLifecycleState(revocationTestDaemonID, cloudv1.DaemonState_DAEMON_STATE_DELETED, 2)); err != nil {
		t.Fatal(err)
	}
	if !store.Revoked(account.GrantID) || !store.Revoked(secondAccount.GrantID) {
		t.Fatal("DELETED did not revoke all account-attested grants")
	}
	if store.Revoked(qr.GrantID) || !store.GrantActive(qr.GrantID, qr.ExpiresAt, time.Now().UTC()) {
		t.Fatal("DELETED revoked a QR pairing grant")
	}
	if store.Revoked(assist.GrantID) || !store.GrantActive(assist.GrantID, assist.ExpiresAt, time.Now().UTC()) {
		t.Fatal("DELETED revoked an assist grant")
	}
	if len(revokedCalls) != 1 || len(revokedCalls[0]) != 2 {
		t.Fatalf("DELETED revoker calls = %v", revokedCalls)
	}
	if !runtime.daemonDeleted() {
		t.Fatal("DELETED did not stop Cloud reconnect")
	}
	if _, err := LoadRecord(recordPath); err == nil {
		t.Fatal("DELETED retained the Cloud enrollment record")
	}
}

func TestApplyDeletedRevocationFailureRetainsEnrollmentRecord(t *testing.T) {
	var revokedCalls int
	runtime, store, recordPath := newRevocationTestRuntime(t, func([]string) { revokedCalls++ })
	_ = issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	_ = issueRevocationTestGrant(t, store, remoteauth.GrantOriginQRClaim)
	// A closed store makes RevokeAllByOrigin fail before any delete can run.
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	err := runtime.applyDaemonState(context.Background(), daemonLifecycleState(revocationTestDaemonID, cloudv1.DaemonState_DAEMON_STATE_DELETED, 2))
	if err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("DELETED with a closed access store error = %v", err)
	}
	if _, statErr := os.Stat(recordPath); statErr != nil {
		t.Fatalf("failed DELETED removed the enrollment record before revocation succeeded: %v", statErr)
	}
	if revokedCalls != 0 {
		t.Fatalf("failed DELETED called the grant revoker %d times", revokedCalls)
	}
	if runtime.daemonDeleted() {
		t.Fatal("failed DELETED marked the enrollment as deleted")
	}
}

func TestApplyDeletedRecordDeleteFailureKeepsEnrollmentRetryable(t *testing.T) {
	var revokedCalls [][]string
	runtime, store, _ := newRevocationTestRuntime(t, func(grantIDs []string) {
		revokedCalls = append(revokedCalls, append([]string(nil), grantIDs...))
	})
	account := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	if err := store.ConfigureManagedRouteGrantIssuer(func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error) {
		return []byte("grant"), []byte("locator"), nil
	}); err != nil {
		t.Fatal(err)
	}
	// A non-empty directory cannot be removed by DeleteRecord, injecting a
	// failure at the final step after revocation and route cleanup succeeded.
	undeletable := filepath.Join(t.TempDir(), "cloud-enrollment.json")
	if err := os.Mkdir(undeletable, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(undeletable, "keep"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime.config.RecordPath = undeletable

	err := runtime.applyDaemonState(context.Background(), daemonLifecycleState(revocationTestDaemonID, cloudv1.DaemonState_DAEMON_STATE_DELETED, 2))
	if err == nil {
		t.Fatal("DELETED succeeded although the enrollment record could not be removed")
	}
	if !store.Revoked(account.GrantID) {
		t.Fatal("DELETED did not revoke the account-attested grant before record deletion failed")
	}
	if len(revokedCalls) != 1 || len(revokedCalls[0]) != 1 || revokedCalls[0][0] != account.GrantID {
		t.Fatalf("DELETED revoker calls = %v, want [[%s]]", revokedCalls, account.GrantID)
	}
	if _, statErr := os.Stat(undeletable); statErr != nil {
		t.Fatalf("failed DELETED removed the enrollment record: %v", statErr)
	}
	if err := store.ConfigureManagedRouteGrantIssuer(func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error) {
		return nil, nil, nil
	}); err != nil {
		t.Fatalf("DELETED did not release the Cloud route issuer before record deletion: %v", err)
	}
	if runtime.daemonDeleted() {
		t.Fatal("failed DELETED marked the enrollment as deleted")
	}
}

func TestApplyBlockedDoesNotRevokeLocalGrants(t *testing.T) {
	var revokedCalls int
	runtime, store, _ := newRevocationTestRuntime(t, func([]string) { revokedCalls++ })
	account := issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	qr := issueRevocationTestGrant(t, store, remoteauth.GrantOriginQRClaim)
	revision := store.AccessProjectionRevision()

	if err := runtime.applyDaemonState(context.Background(), daemonLifecycleState(revocationTestDaemonID, cloudv1.DaemonState_DAEMON_STATE_BLOCKED, 2)); err != nil {
		t.Fatal(err)
	}
	if revokedCalls != 0 || store.AccessProjectionRevision() != revision {
		t.Fatal("BLOCKED mutated local grants")
	}
	if !store.GrantActive(account.GrantID, account.ExpiresAt, time.Now().UTC()) || !store.GrantActive(qr.GrantID, qr.ExpiresAt, time.Now().UTC()) {
		t.Fatal("BLOCKED revoked a local grant")
	}
	if runtime.daemonDeleted() {
		t.Fatal("BLOCKED stopped Cloud reconnect")
	}
}

func TestAgentHelloCarriesAppliedAccountRevocationSeq(t *testing.T) {
	runtime, store, _ := newRevocationTestRuntime(t, nil)
	_ = issueRevocationTestGrant(t, store, remoteauth.GrantOriginAccountAttested)
	record := runtime.currentRecord()
	record.AccountRevocationSeq = 11
	runtime.replaceRecord(record)
	hello := runtime.newAgentHello(&cloudv1.SignedEnvelope{KeyId: "binding"}, 3)
	if hello.GetAppliedAccountRevocationSeq() != 11 || hello.GetAttemptGeneration() != 3 {
		t.Fatalf("AgentHello = %+v", hello)
	}
}
