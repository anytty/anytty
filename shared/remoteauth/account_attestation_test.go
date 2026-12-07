package remoteauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAccountDeviceAttestationSignAndVerify(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientPublicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: "account-1", DaemonId: "daemon-1", ClientPublicKey: clientPublicKey,
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(5 * time.Minute)),
	}
	if err := SignAccountDeviceAttestation(privateKey, "account-key-1", attestation); err != nil {
		t.Fatal(err)
	}
	if err := VerifyAccountDeviceAttestation(attestation, publicKey, "account-1", "daemon-1", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if AccountDeviceAttestationClientFingerprint(attestation) != Fingerprint(clientPublicKey) {
		t.Fatal("client fingerprint mismatch")
	}
	for name, mutate := range map[string]func(*cloudv1.AccountDeviceAttestation){
		"account": func(value *cloudv1.AccountDeviceAttestation) { value.AccountId = "account-2" },
		"daemon":  func(value *cloudv1.AccountDeviceAttestation) { value.DaemonId = "daemon-2" },
		"client": func(value *cloudv1.AccountDeviceAttestation) {
			value.ClientPublicKey = append([]byte(nil), clientPublicKey...)
			value.ClientPublicKey[0] ^= 0xff
		},
		"expiry": func(value *cloudv1.AccountDeviceAttestation) {
			value.ExpiresAt = timestamppb.New(now.Add(10 * time.Minute))
		},
	} {
		t.Run(name, func(t *testing.T) {
			tampered := proto.Clone(attestation).(*cloudv1.AccountDeviceAttestation)
			mutate(tampered)
			if err := VerifyAccountDeviceAttestation(tampered, publicKey, "account-1", "daemon-1", now.Add(time.Minute)); !errors.Is(err, ErrAccountAttestationInvalid) {
				t.Fatalf("tampered attestation error = %v", err)
			}
		})
	}
	if err := VerifyAccountDeviceAttestation(attestation, publicKey, "account-1", "daemon-1", now.Add(10*time.Minute)); !errors.Is(err, ErrAccountAttestationInvalid) {
		t.Fatalf("expired attestation error = %v", err)
	}
}
