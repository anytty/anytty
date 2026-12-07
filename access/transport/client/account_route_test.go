package client

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestNewAccountRouteValidatesLocatorAndAttestation(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	locator := &cloudv1.EdgeLocator{EdgeId: "edge-account", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca")}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: "account-1", DaemonId: "daemon-1", ClientPublicKey: bytes.Repeat([]byte{0x31}, ed25519.PublicKeySize),
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(5 * time.Minute)), KeyId: "key-1", Signature: bytes.Repeat([]byte{0x32}, ed25519.SignatureSize),
	}
	resolution, err := NewAccountRoute(locator, attestation)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Locator().GetEdgeId() != locator.GetEdgeId() || resolution.routeGrant != nil || resolution.pairingBootstrap != nil ||
		resolution.pairingAdmission != nil || resolution.accountAttestation.GetDaemonId() != "daemon-1" {
		t.Fatalf("account resolution = %#v", resolution)
	}
	locator.PublicEndpoint = "mutated"
	if resolution.Locator().GetPublicEndpoint() != "edge.example:41102" {
		t.Fatal("account resolution exposed a mutable locator")
	}
	for _, test := range []struct {
		name        string
		locator     *cloudv1.EdgeLocator
		attestation *cloudv1.AccountDeviceAttestation
	}{
		{name: "missing CA", locator: &cloudv1.EdgeLocator{EdgeId: "edge", PublicEndpoint: "edge.example:1", ServerName: "edge"}, attestation: attestation},
		{name: "missing daemon", locator: locator, attestation: &cloudv1.AccountDeviceAttestation{AccountId: "account-1", ClientPublicKey: attestation.ClientPublicKey, IssuedAt: attestation.IssuedAt, ExpiresAt: attestation.ExpiresAt, KeyId: "key", Signature: attestation.Signature}},
		{name: "missing key id", locator: locator, attestation: &cloudv1.AccountDeviceAttestation{AccountId: "account-1", DaemonId: "daemon-1", ClientPublicKey: attestation.ClientPublicKey, IssuedAt: attestation.IssuedAt, ExpiresAt: attestation.ExpiresAt, Signature: attestation.Signature}},
		{name: "too long", locator: locator, attestation: &cloudv1.AccountDeviceAttestation{AccountId: "account-1", DaemonId: "daemon-1", ClientPublicKey: attestation.ClientPublicKey, IssuedAt: attestation.IssuedAt, ExpiresAt: timestamppb.New(now.Add(10 * time.Minute)), KeyId: "key", Signature: attestation.Signature}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewAccountRoute(test.locator, test.attestation); err == nil {
				t.Fatal("invalid account route was accepted")
			}
		})
	}
}

func TestNewEdgeClientAllowsEdgeOnlyUseWithoutController(t *testing.T) {
	client, err := NewEdgeClient(Config{BootID: "00000000-0000-4000-8000-000000000001"})
	if err != nil {
		t.Fatal(err)
	}
	if client.config.ControllerAddress != "" || client.config.SoftwareVersion != "development" {
		t.Fatalf("edge-only client config = %+v", client.config)
	}
	for _, bootID := range []string{"", "not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		if _, err := NewEdgeClient(Config{BootID: bootID}); err == nil {
			t.Fatalf("NewEdgeClient accepted boot ID %q", bootID)
		}
	}
	if _, err := NewClient(Config{BootID: "00000000-0000-4000-8000-000000000001"}); err == nil {
		t.Fatal("NewClient accepted an Edge-only config without Controller TLS")
	}
}

func TestClientHelloForAccountExchangeUsesAccountAdmissionAndNoToken(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	client, err := NewEdgeClient(Config{BootID: "00000000-0000-4000-8000-000000000002"})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := remoteauth.GenerateClientAccessIdentity("account-endpoint", nil)
	if err != nil {
		t.Fatal(err)
	}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId: "account-1", DaemonId: "daemon-1", ClientPublicKey: identity.PublicKey,
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(5 * time.Minute)), KeyId: "key-1", Signature: bytes.Repeat([]byte{0x33}, ed25519.SignatureSize),
	}
	locator := &cloudv1.EdgeLocator{EdgeId: "edge-account", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca")}
	resolution, err := NewAccountRoute(locator, attestation)
	if err != nil {
		t.Fatal(err)
	}
	hello, err := client.clientHelloForExchange(resolution, identity, cloudv1.ClientProduct_CLIENT_PRODUCT_CLI, 1, cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY, cloudv1.RelayTransport_RELAY_TRANSPORT_UNSPECIFIED)
	if err != nil {
		t.Fatal(err)
	}
	if hello.GetAccountAdmission() == nil || hello.GetCloudRouteGrant() != nil || hello.GetPairingAdmission() != nil {
		t.Fatalf("account ClientHello authorization = %#v", hello.GetAuthorization())
	}
	fields := (&cloudv1.ClientHello{}).ProtoReflect().Descriptor().Fields()
	for index := 0; index < fields.Len(); index++ {
		name := strings.ToLower(string(fields.Get(index).Name()))
		if strings.Contains(name, "token") || strings.Contains(name, "jwt") || strings.Contains(name, "refresh") {
			t.Fatalf("ClientHello exposes forbidden field %q", name)
		}
	}
	for _, message := range []protoreflect.Message{hello.ProtoReflect(), hello.GetAccountAdmission().ProtoReflect()} {
		if len(message.GetUnknown()) != 0 {
			t.Fatalf("account ClientHello contains unknown wire fields")
		}
	}
	other, err := remoteauth.GenerateClientAccessIdentity("other-endpoint", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.clientHelloForExchange(resolution, other, cloudv1.ClientProduct_CLIENT_PRODUCT_CLI, 1, cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY, cloudv1.RelayTransport_RELAY_TRANSPORT_UNSPECIFIED); err == nil {
		t.Fatal("account ClientHello accepted another client identity")
	}
}
