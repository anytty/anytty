package transport

import (
	"crypto/tls"
	"errors"
)

// TLSExporterLabel is the stable RFC 5705 / TLS 1.3 exporter label used by
// AnyTTY TLS-backed Session adapters (raw TCP/TLS and WebSocket/TLS). Both
// endpoints of one connection must derive the binding with the same label.
const TLSExporterLabel = "EXPORTER-anytty-channel-binding-v1"

const tlsExporterBytes = 32

// TLSExporterBinding derives a transport-neutral channel binding from a
// completed TLS handshake. It intentionally does not inspect certificates:
// the caller is responsible for configuring tls.Config verification.
//
// Client adapters should call VerifiedTLSExporterBinding so an accidentally
// insecure client config cannot produce a binding from an unverified peer.
func TLSExporterBinding(state tls.ConnectionState) (ChannelBinding, error) {
	if !state.HandshakeComplete {
		return ChannelBinding{}, errors.New("transport: TLS handshake is not complete")
	}
	material, err := state.ExportKeyingMaterial(TLSExporterLabel, nil, tlsExporterBytes)
	if err != nil {
		return ChannelBinding{}, err
	}
	var hash [32]byte
	copy(hash[:], material)
	binding := ChannelBinding{Kind: ChannelBindingTLSExporter, Hash: hash}
	if err := binding.Validate(); err != nil {
		return ChannelBinding{}, err
	}
	return binding, nil
}

// VerifiedTLSExporterBinding is TLSExporterBinding with an explicit client-side
// verification requirement. The TLS client must have verified the server
// certificate chain; server sessions normally have no client certificate, so
// servers use TLSExporterBinding instead.
func VerifiedTLSExporterBinding(state tls.ConnectionState) (ChannelBinding, error) {
	if len(state.VerifiedChains) == 0 {
		return ChannelBinding{}, errors.New("transport: TLS peer certificate chain is not verified")
	}
	return TLSExporterBinding(state)
}
