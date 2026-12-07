package remoteauth

import (
	"fmt"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/transport"
)

// ChannelBindingFromTransport converts the transport-neutral ChannelBinding
// proof into the proto-backed remoteauth truth signed by DeviceHello and the
// client proof. The neutral kind must be one Phase 1 can actually produce; an
// empty/unknown kind or an all-zero hash is a protocol error so an adapter can
// never authenticate without a real secure-channel proof.
func ChannelBindingFromTransport(binding transport.ChannelBinding) (ChannelBinding, error) {
	kind, ok := channelBindingKindFromTransport(binding.Kind)
	if !ok {
		return ChannelBinding{}, newHandshakeError(
			remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL,
			fmt.Sprintf("unsupported transport channel binding kind %q", binding.Kind),
			nil,
		)
	}
	converted := ChannelBinding{Kind: kind, Hash: binding.Hash}
	if err := converted.Validate(); err != nil {
		return ChannelBinding{}, err
	}
	return converted, nil
}

func channelBindingKindFromTransport(kind transport.ChannelBindingKind) (remoteauthpb.ChannelBindingKind, bool) {
	switch kind {
	case transport.ChannelBindingDTLSCertSHA256:
		return remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DTLS, true
	case transport.ChannelBindingTLSExporter:
		// Phase 1 only carries direct TLS. A distinct QUIC TLS exporter binding
		// kind is intentionally deferred to Phase 5; until then the neutral
		// tls-exporter kind maps to the existing direct TLS wire truth.
		return remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DIRECT_TLS, true
	case transport.ChannelBindingSSHHostKey:
		return remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_SSH_HOST_KEY, true
	case transport.ChannelBindingLocalUnix:
		return remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX, true
	default:
		return remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_UNSPECIFIED, false
	}
}

// TransportBinding converts the auth/wire binding back into the neutral
// transport proof used by Session.PeerBinding. Unknown wire kinds have no
// neutral representation and keep an empty Kind; callers must Validate the
// result before using it. The proto-backed ChannelBinding remains the auth
// truth; this conversion never creates or substitutes authorization.
func (binding ChannelBinding) TransportBinding() transport.ChannelBinding {
	var kind transport.ChannelBindingKind
	switch binding.Kind {
	case remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DTLS:
		kind = transport.ChannelBindingDTLSCertSHA256
	case remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DIRECT_TLS,
		remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_QUIC_TLS_EXPORTER:
		// The neutral tls-exporter kind represents the TLS exporter family.
		// Phase 1 only has direct TLS producers; Phase 5 will add an explicit
		// QUIC exporter representation instead of overloading this wire kind.
		kind = transport.ChannelBindingTLSExporter
	case remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_SSH_HOST_KEY:
		kind = transport.ChannelBindingSSHHostKey
	case remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX:
		kind = transport.ChannelBindingLocalUnix
	}
	return transport.ChannelBinding{Kind: kind, Hash: binding.Hash}
}
