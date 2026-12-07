package endpoint

import (
	"bytes"
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/timepolicy"
	"google.golang.org/protobuf/proto"
)

func TestPortableContractsUseDeterministicStrictProtobuf(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	identity := &remoteauthpb.EndpointDaemonIdentity{
		DeviceId: "device-studio", DevicePublicKey: publicKey, DeviceFingerprint: daemonPublicKeyFingerprint(publicKey),
	}
	ticket := &remoteauthpb.PairingTicketDescriptor{
		TicketId: "ticket-1", Policy: &remoteauthpb.AccessPolicy{Level: remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL, Mode: remoteauthpb.GrantMode_GRANT_MODE_PERSISTENT, Origin: remoteauthpb.GrantOrigin_GRANT_ORIGIN_QR_CLAIM}, ExpiresAtUnixNano: now.Add(time.Minute).UnixNano(),
		Nonce: bytes.Repeat([]byte{1}, 16), MaxRedemptions: 1, IssuedAtUnixNano: now.UnixNano(), GrantLifetimeSeconds: 3600,
	}
	ticketSigningBytes, err := PairingTicketSigningBytes(identity, ticket)
	if err != nil {
		t.Fatal(err)
	}
	ticket.Signature = ed25519.Sign(privateKey, ticketSigningBytes)
	bundle := &remoteauthpb.EndpointBootstrapBundleV2{
		SchemaVersion:     EndpointBootstrapBundleVersion,
		BundleId:          "bundle-1",
		Identity:          identity,
		Routes:            []*remoteauthpb.EndpointRouteConfigV1{testDirectRoute("lan", "studio.local:41120")},
		Authorization:     &remoteauthpb.EndpointAuthorizationBootstrap{Payload: &remoteauthpb.EndpointAuthorizationBootstrap_PairingTicket{PairingTicket: ticket}},
		IssuedAtUnixNano:  now.UnixNano(),
		ExpiresAtUnixNano: now.Add(time.Minute).UnixNano(),
	}
	bundleSigningBytes, err := EndpointBootstrapSigningBytes(bundle)
	if err != nil {
		t.Fatal(err)
	}
	bundle.BundleSignature = ed25519.Sign(privateKey, bundleSigningBytes)
	first, err := MarshalEndpointBootstrapBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	second, err := MarshalEndpointBootstrapBundle(bundle)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("deterministic bootstrap encoding mismatch: err=%v", err)
	}
	parsed, err := ParseEndpointBootstrapBundle(first)
	if err != nil || parsed.GetBundleId() != bundle.GetBundleId() {
		t.Fatalf("parse bootstrap: bundle=%v err=%v", parsed, err)
	}

	withNestedUnknown := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	withNestedUnknown.Routes[0].ProtoReflect().SetUnknown([]byte{0xa0, 0x06, 0x01})
	unknownPayload, err := proto.Marshal(withNestedUnknown)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEndpointBootstrapBundle(unknownPayload); !IsCode(err, ErrorConfig) {
		t.Fatalf("nested unknown field error = %v", err)
	}
	if _, err := ParseEndpointBootstrapBundle(bytes.Repeat([]byte{1}, MaxPortableContractBytes+1)); !IsCode(err, ErrorSizeLimit) {
		t.Fatalf("oversize portable contract error = %v", err)
	}

	forbiddenPolicy := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	forbiddenPolicy.Routes[0].Priority = proto.Int32(10)
	if _, err := MarshalEndpointBootstrapBundle(forbiddenPolicy); !IsCode(err, ErrorConfig) {
		t.Fatalf("bootstrap priority error = %v", err)
	}
	tampered := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	tampered.Routes[0].GetDirectWebrtcTcp().SignalingAddresses[0] = "attacker.example:41120"
	if _, err := MarshalEndpointBootstrapBundle(tampered); !IsCode(err, ErrorIdentityConflict) {
		t.Fatalf("tampered bootstrap signature error = %v", err)
	}
	tamperedTicket := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	tamperedTicket.GetAuthorization().GetPairingTicket().Nonce[0] ^= 0xff
	tamperedTicket.BundleSignature = nil
	if _, err := EndpointBootstrapSigningBytes(tamperedTicket); !IsCode(err, ErrorIdentityConflict) {
		t.Fatalf("tampered ticket signature error = %v", err)
	}
	expired := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	expired.IssuedAtUnixNano = now.Add(-timepolicy.ClockSkewTolerance - 2*time.Minute).UnixNano()
	expired.ExpiresAtUnixNano = now.Add(-timepolicy.ClockSkewTolerance).UnixNano()
	expired.Authorization.GetPairingTicket().IssuedAtUnixNano = expired.IssuedAtUnixNano
	expired.Authorization.GetPairingTicket().ExpiresAtUnixNano = expired.ExpiresAtUnixNano
	expired.Authorization.GetPairingTicket().Signature = nil
	ticketBytes, err := PairingTicketSigningBytes(expired.Identity, expired.Authorization.GetPairingTicket())
	if err != nil {
		t.Fatal(err)
	}
	expired.Authorization.GetPairingTicket().Signature = ed25519.Sign(privateKey, ticketBytes)
	expired.BundleSignature = nil
	expiredBytes, err := EndpointBootstrapSigningBytes(expired)
	if err != nil {
		t.Fatal(err)
	}
	expired.BundleSignature = ed25519.Sign(privateKey, expiredBytes)
	payload, err := MarshalEndpointBootstrapBundle(expired)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEndpointBootstrapBundleAt(payload, now); !IsCode(err, ErrorConfig) {
		t.Fatalf("expired bootstrap error = %v", err)
	}
	opaqueBoundGrant := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	opaqueBoundGrant.Authorization = &remoteauthpb.EndpointAuthorizationBootstrap{Payload: &remoteauthpb.EndpointAuthorizationBootstrap_BoundGrant{BoundGrant: []byte("legacy-bearer")}}
	if _, err := MarshalEndpointBootstrapBundle(opaqueBoundGrant); !IsCode(err, ErrorAuthorizationRequired) {
		t.Fatalf("unverified bootstrap bound grant error = %v", err)
	}
}

func testDirectRoute(routeID string, addresses ...string) *remoteauthpb.EndpointRouteConfigV1 {
	return &remoteauthpb.EndpointRouteConfigV1{
		SchemaVersion: RouteConfigVersion,
		RouteId:       routeID,
		Enabled:       true,
		Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{
			SignalingAddresses: append([]string(nil), addresses...),
			IceTcpAddresses:    append([]string(nil), addresses...),
		}},
	}
}
