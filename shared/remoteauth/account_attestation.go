package remoteauth

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/proto"
)

const (
	// AccountDeviceAttestationMaxLifetime bounds Controller-issued account bindings.
	AccountDeviceAttestationMaxLifetime = 5 * time.Minute
	// AccountDeviceAttestationDomain separates account attestations from other signatures.
	AccountDeviceAttestationDomain = "anytty-account-device-attestation-v1"

	accountAttestationClockSkew = time.Minute
)

var (
	// ErrAccountAttestationInvalid is the opaque account-attestation failure.
	ErrAccountAttestationInvalid = errors.New("account device attestation is invalid")
	// ErrAccountMismatch means a valid attestation names another account, daemon, or key.
	ErrAccountMismatch = errors.New("account device attestation does not match local account")
)

// AccountDeviceAttestationSigningBytes returns the canonical byte string signed
// by the Controller account signing key. The signature field is always empty.
func AccountDeviceAttestationSigningBytes(attestation *cloudv1.AccountDeviceAttestation) ([]byte, error) {
	if attestation == nil {
		return nil, ErrAccountAttestationInvalid
	}
	cloned := proto.Clone(attestation).(*cloudv1.AccountDeviceAttestation)
	cloned.Signature = nil
	payload, err := deterministicMarshal(cloned)
	if err != nil {
		return nil, err
	}
	canonical := make([]byte, 0, len(AccountDeviceAttestationDomain)+1+len(payload))
	canonical = append(canonical, AccountDeviceAttestationDomain...)
	canonical = append(canonical, 0)
	canonical = append(canonical, payload...)
	return canonical, nil
}

// SignAccountDeviceAttestation fills the Controller key id and signature.
func SignAccountDeviceAttestation(key ed25519.PrivateKey, keyID string, attestation *cloudv1.AccountDeviceAttestation) error {
	if len(key) != ed25519.PrivateKeySize || strings.TrimSpace(keyID) == "" || attestation == nil {
		return ErrAccountAttestationInvalid
	}
	attestation.KeyId = strings.TrimSpace(keyID)
	attestation.Signature = nil
	canonical, err := AccountDeviceAttestationSigningBytes(attestation)
	if err != nil {
		return err
	}
	attestation.Signature = ed25519.Sign(key, canonical)
	return nil
}

// VerifyAccountDeviceAttestation validates the Controller signature, target
// daemon/account, client key, and five-minute freshness window.
func VerifyAccountDeviceAttestation(attestation *cloudv1.AccountDeviceAttestation, publicKey ed25519.PublicKey, expectedAccountID, expectedDaemonID string, now time.Time) error {
	if attestation == nil || len(publicKey) != ed25519.PublicKeySize || len(attestation.GetSignature()) != ed25519.SignatureSize {
		return ErrAccountAttestationInvalid
	}
	accountID := strings.TrimSpace(attestation.GetAccountId())
	daemonID := strings.TrimSpace(attestation.GetDaemonId())
	if accountID == "" || daemonID == "" || strings.TrimSpace(expectedAccountID) != accountID || strings.TrimSpace(expectedDaemonID) != daemonID {
		return ErrAccountAttestationInvalid
	}
	if len(attestation.GetClientPublicKey()) != ed25519.PublicKeySize {
		return ErrAccountAttestationInvalid
	}
	issuedMessage, expiresMessage := attestation.GetIssuedAt(), attestation.GetExpiresAt()
	if issuedMessage == nil || expiresMessage == nil {
		return ErrAccountAttestationInvalid
	}
	issuedAt := issuedMessage.AsTime().UTC()
	expiresAt := expiresMessage.AsTime().UTC()
	if issuedAt.IsZero() || expiresAt.IsZero() ||
		!expiresAt.After(issuedAt) || expiresAt.Sub(issuedAt) > AccountDeviceAttestationMaxLifetime {
		return ErrAccountAttestationInvalid
	}
	now = now.UTC()
	if issuedAt.After(now.Add(accountAttestationClockSkew)) || !now.Before(expiresAt.Add(accountAttestationClockSkew)) {
		return ErrAccountAttestationInvalid
	}
	canonical, err := AccountDeviceAttestationSigningBytes(attestation)
	if err != nil || !ed25519.Verify(publicKey, canonical, attestation.GetSignature()) {
		return ErrAccountAttestationInvalid
	}
	return nil
}

// AccountDeviceAttestationClientFingerprint is only for logs/UI; it is not a
// substitute for signature verification.
func AccountDeviceAttestationClientFingerprint(attestation *cloudv1.AccountDeviceAttestation) string {
	if attestation == nil || len(attestation.GetClientPublicKey()) != ed25519.PublicKeySize {
		return ""
	}
	return Fingerprint(ed25519.PublicKey(attestation.GetClientPublicKey()))
}
