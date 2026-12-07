package protocol

import (
	"github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/shared/transport"
)

// SessionCapabilities projects a live transport.Session's neutral capability
// set into the runtime evidence format. A nil Session returns an unknown zero
// projection so callers fail closed when capabilities are required.
func SessionCapabilities(session transport.Session) endpoint.SessionCapabilities {
	if session == nil {
		return endpoint.SessionCapabilities{}
	}
	capabilities := session.Capabilities()
	return endpoint.SessionCapabilities{
		ReliableStreams:    capabilities.ReliableStreams,
		UnreliableMedia:    capabilities.UnreliableMedia,
		Datagrams:          capabilities.Datagrams,
		HalfClose:          capabilities.HalfClose,
		Relay:              capabilities.Relay,
		WebTransport:       capabilities.WebTransport,
		MaxFrameBytes:      capabilities.MaxFrameBytes,
		MaxMediaFrameBytes: capabilities.MaxMediaFrameBytes,
		MaxBitrateBPS:      capabilities.MaxBitrateBPS,
		TransportKind:      capabilities.TransportKind,
	}
}
