package remoteauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"
)

func TestGrantV3RoundTripBindsDaemonSubjectPolicyAndManageCapability(t *testing.T) {
	daemonPublic, daemonPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	client, err := GenerateClientAccessIdentity("endpoint-1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	policy := DefaultPersistentPolicy()
	policy.ManageAccess = true
	grant, err := Issue(daemonPrivate, Claims{
		GrantID: "grant-1", IssuerDeviceID: "device-1", SubjectKeyFingerprint: client.Fingerprint,
		Policy: policy, IssuedAt: now, ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	claims, err := Verify(grant, Fingerprint(daemonPublic), now.Add(time.Minute), nil)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Version != 3 || claims.SubjectKeyFingerprint != client.Fingerprint || claims.Policy.Level != AccessLevelFull || !claims.Policy.ManageAccess || claims.RevocationID != "grant-1" || claims.Nonce == "" {
		t.Fatalf("grant lost v3 bindings: %#v", claims)
	}
}

func TestGrantV3RejectsMissingSubjectAndHonorsExpiryAndRevocation(t *testing.T) {
	daemonPublic, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	client, _ := GenerateClientAccessIdentity("endpoint-1", rand.Reader)
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	if _, err := Issue(daemonPrivate, Claims{
		GrantID: "missing-subject", IssuerDeviceID: "device-1", Policy: DefaultPersistentPolicy(),
		IssuedAt: now, ExpiresAt: now.Add(time.Hour),
	}); !errors.Is(err, ErrGrantMalformed) {
		t.Fatalf("missing subject error = %v", err)
	}
	grant, err := Issue(daemonPrivate, Claims{
		GrantID: "grant-1", IssuerDeviceID: "device-1", SubjectKeyFingerprint: client.Fingerprint,
		Policy: DefaultPersistentPolicy(), IssuedAt: now, ExpiresAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(grant, Fingerprint(daemonPublic), now.Add(time.Minute+ClockSkewTolerance), nil); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("expiry error = %v", err)
	}
	revocations := revocationCheckerFunc(func(revocationID string) bool { return revocationID == "grant-1" })
	if _, err := Verify(grant, Fingerprint(daemonPublic), now, revocations); !errors.Is(err, ErrGrantRevoked) {
		t.Fatalf("revocation error = %v", err)
	}
}

func TestGrantV3PermanentGrantStillHonorsRevocation(t *testing.T) {
	daemonPublic, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	client, _ := GenerateClientAccessIdentity("endpoint-permanent", rand.Reader)
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	grant, err := Issue(daemonPrivate, Claims{
		GrantID: "grant-permanent", IssuerDeviceID: "device-1", SubjectKeyFingerprint: client.Fingerprint,
		Policy: DefaultPersistentPolicy(), IssuedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := Verify(grant, Fingerprint(daemonPublic), now.Add(20*365*24*time.Hour), nil)
	if err != nil || !claims.ExpiresAt.IsZero() {
		t.Fatalf("permanent grant claims = %#v, error = %v", claims, err)
	}
	revocations := revocationCheckerFunc(func(revocationID string) bool { return revocationID == "grant-permanent" })
	if _, err := Verify(grant, Fingerprint(daemonPublic), now, revocations); !errors.Is(err, ErrGrantRevoked) {
		t.Fatalf("permanent grant revocation error = %v", err)
	}
}

func TestGrantV3AllowsTenMinuteClockDifference(t *testing.T) {
	daemonPublic, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	client, _ := GenerateClientAccessIdentity("endpoint-clock-skew", rand.Reader)
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	grant, err := Issue(daemonPrivate, Claims{
		GrantID: "grant-clock-skew", IssuerDeviceID: "device-1", SubjectKeyFingerprint: client.Fingerprint,
		Policy: DefaultPersistentPolicy(), IssuedAt: now.Add(-time.Hour), ExpiresAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(grant, Fingerprint(daemonPublic), now.Add(ClockSkewTolerance-time.Nanosecond), nil); err != nil {
		t.Fatalf("grant within clock tolerance failed: %v", err)
	}
	if _, err := Verify(grant, Fingerprint(daemonPublic), now.Add(ClockSkewTolerance), nil); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("grant beyond clock tolerance error = %v", err)
	}
}

func managePolicy() AccessPolicy {
	policy := DefaultPersistentPolicy()
	policy.ManageAccess = true
	return policy
}

func viewOnlyManagePolicy() AccessPolicy {
	policy := DefaultViewOnlyPolicy()
	policy.ManageAccess = true
	return policy
}

type revocationCheckerFunc func(string) bool

func (check revocationCheckerFunc) Revoked(revocationID string) bool { return check(revocationID) }

func TestGrantPolicyValidates2x2Matrix(t *testing.T) {
	_, daemonPrivate, _ := ed25519.GenerateKey(rand.Reader)
	client, _ := GenerateClientAccessIdentity("endpoint-1", rand.Reader)
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	invalid := []AccessPolicy{
		{},
		{Level: AccessLevelFull, Mode: GrantModePersistent},
		{Level: "admin", Mode: GrantModePersistent, Origin: GrantOriginQRClaim},
		{Level: AccessLevelFull, Mode: GrantModeEphemeral, Origin: GrantOriginAssistCode, ManageAccess: true},
	}
	for _, policy := range invalid {
		if _, err := Issue(daemonPrivate, Claims{
			GrantID: "grant-invalid", IssuerDeviceID: "device-1", SubjectKeyFingerprint: client.Fingerprint,
			Policy: policy, IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		}); !errors.Is(err, ErrGrantPolicyInvalid) {
			t.Fatalf("policy %#v error = %v", policy, err)
		}
	}
	valid := []AccessPolicy{
		DefaultPersistentPolicy(),
		DefaultViewOnlyPolicy(),
		DefaultEphemeralPolicy(GrantOriginAssistCode, AccessLevelFull),
	}
	for _, policy := range valid {
		if _, err := Issue(daemonPrivate, Claims{
			GrantID: "grant-valid", IssuerDeviceID: "device-1", SubjectKeyFingerprint: client.Fingerprint,
			Policy: policy, IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		}); err != nil {
			t.Fatalf("policy %#v should be valid: %v", policy, err)
		}
	}
}
