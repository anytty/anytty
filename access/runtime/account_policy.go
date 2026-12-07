package accessruntime

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"fmt"
	"strings"
	"time"

	cloud "github.com/anytty/anytty/access/cloud"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
)

// AccountAttestationPolicy verifies Controller account attestations against
// the local enrollment account and daemon identity. The Controller public key
// and key ID are delivered by enrollment and never taken from the client
// request.
type AccountAttestationPolicy struct {
	AccountID string
	DaemonID  string
	KeyID     string
	PublicKey ed25519.PublicKey
	Now       func() time.Time
}

// NewAccountAttestationPolicyFromEnrollment returns nil when the enrollment
// record predates account-attestation trust material.
func NewAccountAttestationPolicyFromEnrollment(record cloud.EnrollmentRecord, daemonID string) (remoteauth.AccountAttestationVerifier, bool) {
	keyID := strings.TrimSpace(record.AccountAttestationKeyID)
	if len(record.AccountAttestationPublicKey) != ed25519.PublicKeySize || keyID == "" || record.AccountID == "" || daemonID == "" {
		return nil, false
	}
	return AccountAttestationPolicy{
		AccountID: record.AccountID, DaemonID: daemonID, KeyID: keyID,
		PublicKey: append(ed25519.PublicKey(nil), record.AccountAttestationPublicKey...),
	}, true
}

// VerifyAccountDeviceAttestation implements remoteauth.AccountAttestationVerifier.
func (policy AccountAttestationPolicy) VerifyAccountDeviceAttestation(_ context.Context, attestation *cloudv1.AccountDeviceAttestation, clientPublicKey ed25519.PublicKey) (remoteauth.AccountAttestationClaims, error) {
	now := time.Now().UTC()
	if policy.Now != nil {
		now = policy.Now().UTC()
	}
	if attestation == nil || len(clientPublicKey) != ed25519.PublicKeySize {
		return remoteauth.AccountAttestationClaims{}, remoteauth.ErrAccountAttestationInvalid
	}
	// The Controller key ID comes from the enrollment record, never from the
	// client request. A missing local KeyID or a mismatched attestation KeyID
	// fails closed as invalid, not as an account mismatch.
	policyKeyID := strings.TrimSpace(policy.KeyID)
	if policyKeyID == "" || strings.TrimSpace(attestation.GetKeyId()) != policyKeyID {
		return remoteauth.AccountAttestationClaims{}, remoteauth.ErrAccountAttestationInvalid
	}
	if err := remoteauth.VerifyAccountDeviceAttestation(attestation, policy.PublicKey, policy.AccountID, policy.DaemonID, now); err != nil {
		return remoteauth.AccountAttestationClaims{}, err
	}
	if len(attestation.GetClientPublicKey()) != ed25519.PublicKeySize || subtle.ConstantTimeCompare(attestation.GetClientPublicKey(), clientPublicKey) != 1 {
		return remoteauth.AccountAttestationClaims{}, remoteauth.ErrAccountMismatch
	}
	return remoteauth.AccountAttestationClaims{
		AccountID: policy.AccountID, DaemonID: policy.DaemonID,
		ClientPublicKey: append(ed25519.PublicKey(nil), clientPublicKey...),
	}, nil
}

var _ remoteauth.AccountAttestationVerifier = AccountAttestationPolicy{}

// DynamicAccountAttestationPolicy reloads the Cloud enrollment record on every
// verification. A runtime `cloud enroll`, record rotation, or account/key
// change therefore takes effect for the next AccountOpen without restarting
// access. It never holds an access-store lock and fails closed when the record
// is missing, corrupt, old, or lacks account-attestation trust material.
type DynamicAccountAttestationPolicy struct {
	RecordPath string
	Now        func() time.Time
}

// NewDynamicAccountAttestationPolicy creates a verifier bound to one
// enrollment-record path.
func NewDynamicAccountAttestationPolicy(recordPath string) DynamicAccountAttestationPolicy {
	return DynamicAccountAttestationPolicy{RecordPath: recordPath}
}

// VerifyAccountDeviceAttestation implements remoteauth.AccountAttestationVerifier.
func (policy DynamicAccountAttestationPolicy) VerifyAccountDeviceAttestation(ctx context.Context, attestation *cloudv1.AccountDeviceAttestation, clientPublicKey ed25519.PublicKey) (remoteauth.AccountAttestationClaims, error) {
	record, err := cloud.LoadRecord(policy.RecordPath)
	if err != nil {
		return remoteauth.AccountAttestationClaims{}, fmt.Errorf("%w: Cloud enrollment record is unavailable", remoteauth.ErrAccountAttestationInvalid)
	}
	// The Controller attestation binds the account to the Cloud daemon ID,
	// which is distinct from the local transport DeviceIdentity ID.
	verifier, ok := NewAccountAttestationPolicyFromEnrollment(record, record.DaemonID)
	if !ok {
		return remoteauth.AccountAttestationClaims{}, fmt.Errorf("%w: Cloud enrollment has no account-attestation trust material", remoteauth.ErrAccountAttestationInvalid)
	}
	if concrete, ok := verifier.(AccountAttestationPolicy); ok && policy.Now != nil {
		concrete.Now = policy.Now
		verifier = concrete
	}
	return verifier.VerifyAccountDeviceAttestation(ctx, attestation, clientPublicKey)
}

var _ remoteauth.AccountAttestationVerifier = DynamicAccountAttestationPolicy{}
