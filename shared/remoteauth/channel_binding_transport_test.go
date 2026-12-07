package remoteauth

import (
	"crypto/sha256"
	"testing"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/transport"
)

func TestChannelBindingFromTransportMapsAllKinds(t *testing.T) {
	hash := sha256.Sum256([]byte("remoteauth-transport-binding-test"))
	cases := []struct {
		name    string
		neutral transport.ChannelBindingKind
		want    remoteauthpb.ChannelBindingKind
	}{
		{"dtls", transport.ChannelBindingDTLSCertSHA256, remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DTLS},
		{"tls-exporter is direct TLS in Phase 1", transport.ChannelBindingTLSExporter, remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DIRECT_TLS},
		{"ssh", transport.ChannelBindingSSHHostKey, remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_SSH_HOST_KEY},
		{"local-unix", transport.ChannelBindingLocalUnix, remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ChannelBindingFromTransport(transport.ChannelBinding{Kind: testCase.neutral, Hash: hash})
			if err != nil {
				t.Fatalf("ChannelBindingFromTransport: %v", err)
			}
			if got.Kind != testCase.want {
				t.Fatalf("kind = %s, want %s", got.Kind, testCase.want)
			}
			if got.Hash != hash {
				t.Fatal("hash was not preserved")
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("converted binding is invalid: %v", err)
			}
		})
	}
}

func TestChannelBindingFromTransportRejectsInvalid(t *testing.T) {
	hash := sha256.Sum256([]byte("remoteauth-transport-binding-invalid"))
	cases := []struct {
		name    string
		binding transport.ChannelBinding
	}{
		{"empty kind", transport.ChannelBinding{Hash: hash}},
		{"unknown kind", transport.ChannelBinding{Kind: "made-up", Hash: hash}},
		{"zero hash", transport.ChannelBinding{Kind: transport.ChannelBindingDTLSCertSHA256}},
		{"zero value", transport.ChannelBinding{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := ChannelBindingFromTransport(testCase.binding); err == nil {
				t.Fatal("invalid transport binding was accepted")
			} else if code := HandshakeCodeOf(err); code != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL {
				t.Fatalf("error code = %s, want PROTOCOL", code)
			}
		})
	}
}

func TestChannelBindingTransportRoundTrip(t *testing.T) {
	hash := sha256.Sum256([]byte("remoteauth-transport-binding-round-trip"))
	kinds := []transport.ChannelBindingKind{
		transport.ChannelBindingDTLSCertSHA256,
		transport.ChannelBindingTLSExporter,
		transport.ChannelBindingSSHHostKey,
		transport.ChannelBindingLocalUnix,
	}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			neutral := transport.ChannelBinding{Kind: kind, Hash: hash}
			converted, err := ChannelBindingFromTransport(neutral)
			if err != nil {
				t.Fatalf("ChannelBindingFromTransport: %v", err)
			}
			roundTripped := converted.TransportBinding()
			if roundTripped != neutral {
				t.Fatalf("round trip = %#v, want %#v", roundTripped, neutral)
			}
		})
	}
}

func TestChannelBindingTransportRoundTripFromProto(t *testing.T) {
	hash := sha256.Sum256([]byte("remoteauth-proto-binding-round-trip"))
	cases := []struct {
		proto remoteauthpb.ChannelBindingKind
		want  transport.ChannelBindingKind
	}{
		{remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DTLS, transport.ChannelBindingDTLSCertSHA256},
		{remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DIRECT_TLS, transport.ChannelBindingTLSExporter},
		{remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_SSH_HOST_KEY, transport.ChannelBindingSSHHostKey},
		{remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX, transport.ChannelBindingLocalUnix},
		{remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_QUIC_TLS_EXPORTER, transport.ChannelBindingTLSExporter},
	}
	for _, testCase := range cases {
		binding := ChannelBinding{Kind: testCase.proto, Hash: hash}
		neutral := binding.TransportBinding()
		if neutral.Kind != testCase.want {
			t.Errorf("%s neutral kind = %q, want %q", testCase.proto, neutral.Kind, testCase.want)
		}
		if neutral.Hash != hash {
			t.Errorf("%s hash was not preserved", testCase.proto)
		}
		if err := neutral.Validate(); err != nil {
			t.Errorf("%s neutral binding is invalid: %v", testCase.proto, err)
		}
	}
}

func TestChannelBindingTransportUnknownProtoKindIsNotGuessed(t *testing.T) {
	hash := sha256.Sum256([]byte("remoteauth-unknown-proto-binding"))
	neutral := (ChannelBinding{Kind: remoteauthpb.ChannelBindingKind(999), Hash: hash}).TransportBinding()
	if neutral.Kind != "" {
		t.Fatalf("unknown proto kind mapped to %q, want empty kind", neutral.Kind)
	}
	if neutral.Hash != hash {
		t.Fatal("hash was not preserved")
	}
	if err := neutral.Validate(); err == nil {
		t.Fatal("unknown proto kind produced a valid neutral binding")
	}
}
