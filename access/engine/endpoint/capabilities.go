package endpoint

import (
	"fmt"
	"strings"
)

// SessionCapabilities is the transport-neutral projection of one Session's
// capability set. It contains only booleans, integers and diagnostic strings so
// the endpoint/runtime packages never import a concrete transport.
type SessionCapabilities struct {
	ReliableStreams    bool   `json:"reliable_streams,omitempty"`
	UnreliableMedia    bool   `json:"unreliable_media,omitempty"`
	Datagrams          bool   `json:"datagrams,omitempty"`
	HalfClose          bool   `json:"half_close,omitempty"`
	Relay              bool   `json:"relay,omitempty"`
	WebTransport       bool   `json:"web_transport,omitempty"`
	MaxFrameBytes      int    `json:"max_frame_bytes,omitempty"`
	MaxMediaFrameBytes int    `json:"max_media_frame_bytes,omitempty"`
	MaxBitrateBPS      int64  `json:"max_bitrate_bps,omitempty"`
	TransportKind      string `json:"transport_kind,omitempty"`
}

// RouteCapabilities binds capability evidence to one configured RouteID. The
// composition root supplies it from the adapter that will serve that route
// (observed Session, adapter declaration or test evidence).
type RouteCapabilities struct {
	RouteID      RouteID             `json:"route_id"`
	Capabilities SessionCapabilities `json:"capabilities"`
}

// SessionRequirements is a neutral set of pre-dial requirements. The zero value
// requires nothing, preserving every existing planner path.
type SessionRequirements struct {
	ReliableStreams    bool  `json:"reliable_streams,omitempty"`
	UnreliableMedia    bool  `json:"unreliable_media,omitempty"`
	Datagrams          bool  `json:"datagrams,omitempty"`
	HalfClose          bool  `json:"half_close,omitempty"`
	MinFrameBytes      int   `json:"min_frame_bytes,omitempty"`
	MinMediaFrameBytes int   `json:"min_media_frame_bytes,omitempty"`
	MinBitrateBPS      int64 `json:"min_bitrate_bps,omitempty"`
}

// Empty reports whether the zero requirement set is in use.
func (requirements SessionRequirements) Empty() bool {
	return !requirements.ReliableStreams && !requirements.UnreliableMedia && !requirements.Datagrams && !requirements.HalfClose &&
		requirements.MinFrameBytes == 0 && requirements.MinMediaFrameBytes == 0 && requirements.MinBitrateBPS == 0
}

// Validate rejects negative numeric requirements.
func (requirements SessionRequirements) Validate() error {
	if requirements.MinFrameBytes < 0 {
		return connectionError(ErrorConfig, "session requirement min_frame_bytes must not be negative")
	}
	if requirements.MinMediaFrameBytes < 0 {
		return connectionError(ErrorConfig, "session requirement min_media_frame_bytes must not be negative")
	}
	if requirements.MinBitrateBPS < 0 {
		return connectionError(ErrorConfig, "session requirement min_bitrate_bps must not be negative")
	}
	return nil
}

// Known reports whether any capability field was projected. A zero value means
// "not observed", not "no capabilities".
func (capabilities SessionCapabilities) Known() bool {
	return capabilities.ReliableStreams || capabilities.UnreliableMedia || capabilities.Datagrams || capabilities.HalfClose ||
		capabilities.Relay || capabilities.WebTransport || capabilities.MaxFrameBytes != 0 ||
		capabilities.MaxMediaFrameBytes != 0 || capabilities.MaxBitrateBPS != 0 || capabilities.TransportKind != ""
}

// Validate rejects negative capability limits.
func (capabilities SessionCapabilities) Validate() error {
	if capabilities.MaxFrameBytes < 0 || capabilities.MaxMediaFrameBytes < 0 || capabilities.MaxBitrateBPS < 0 {
		return connectionError(ErrorConfig, "session capability limits must not be negative")
	}
	return nil
}

// Satisfies reports whether the projected capabilities meet the requirements.
// Unknown numeric limits (zero) never satisfy a positive minimum.
func (capabilities SessionCapabilities) Satisfies(requirements SessionRequirements) bool {
	if requirements.Empty() {
		return true
	}
	if requirements.ReliableStreams && !capabilities.ReliableStreams {
		return false
	}
	if requirements.UnreliableMedia && !capabilities.UnreliableMedia {
		return false
	}
	if requirements.Datagrams && !capabilities.Datagrams {
		return false
	}
	if requirements.HalfClose && !capabilities.HalfClose {
		return false
	}
	if requirements.MinFrameBytes > 0 && capabilities.MaxFrameBytes < requirements.MinFrameBytes {
		return false
	}
	if requirements.MinMediaFrameBytes > 0 && capabilities.MaxMediaFrameBytes < requirements.MinMediaFrameBytes {
		return false
	}
	if requirements.MinBitrateBPS > 0 && capabilities.MaxBitrateBPS < requirements.MinBitrateBPS {
		return false
	}
	return true
}

// DefaultSessionCapabilities is the conservative per-kind projection used when
// the composition root has no route-specific evidence. Existing WebRTC routes
// may carry unreliable media; local Unix may not. Raw TCP/SSH/WebSocket
// adapters must supply explicit evidence because they have no registry kind of
// their own in Phase 4A.
func DefaultSessionCapabilities(kind RouteKind) SessionCapabilities {
	capabilities := SessionCapabilities{
		ReliableStreams: true,
		HalfClose:       true,
		TransportKind:   string(kind),
	}
	switch kind {
	case RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC:
		capabilities.UnreliableMedia = true
	}
	return capabilities
}

func routeCapabilityMap(entries []RouteCapabilities) (map[RouteID]SessionCapabilities, error) {
	capabilities := make(map[RouteID]SessionCapabilities, len(entries))
	for _, entry := range entries {
		routeID := normalizeRouteID(entry.RouteID)
		if routeID == "" || routeID != entry.RouteID {
			return nil, connectionError(ErrorConfig, "route capability evidence has an invalid route_id")
		}
		if err := entry.Capabilities.Validate(); err != nil {
			return nil, fmt.Errorf("route capability evidence %q: %w", routeID, err)
		}
		if _, duplicate := capabilities[routeID]; duplicate {
			return nil, connectionError(ErrorConfig, "route capability evidence repeats route %q", routeID)
		}
		capabilities[routeID] = entry.Capabilities
	}
	return capabilities, nil
}

func capabilitiesForRoute(route AccessRoute, evidence map[RouteID]SessionCapabilities) SessionCapabilities {
	if capabilities, ok := evidence[route.ID]; ok {
		return capabilities
	}
	return DefaultSessionCapabilities(route.Kind)
}

func routeSatisfiesCapabilities(route AccessRoute, evidence map[RouteID]SessionCapabilities, requirements SessionRequirements) bool {
	if requirements.Empty() {
		return true
	}
	return capabilitiesForRoute(route, evidence).Satisfies(requirements)
}

func unsupportedCapabilityMessage(routeID RouteID, requirements SessionRequirements) string {
	parts := make([]string, 0, 4)
	if requirements.ReliableStreams {
		parts = append(parts, "reliable-streams")
	}
	if requirements.UnreliableMedia {
		parts = append(parts, "unreliable-media")
	}
	if requirements.Datagrams {
		parts = append(parts, "datagrams")
	}
	if requirements.HalfClose {
		parts = append(parts, "half-close")
	}
	if requirements.MinFrameBytes > 0 {
		parts = append(parts, fmt.Sprintf("max-frame-bytes>=%d", requirements.MinFrameBytes))
	}
	if requirements.MinMediaFrameBytes > 0 {
		parts = append(parts, fmt.Sprintf("max-media-frame-bytes>=%d", requirements.MinMediaFrameBytes))
	}
	if requirements.MinBitrateBPS > 0 {
		parts = append(parts, fmt.Sprintf("max-bitrate-bps>=%d", requirements.MinBitrateBPS))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("route %q cannot satisfy the required session capabilities", routeID)
	}
	return fmt.Sprintf("route %q cannot satisfy required session capabilities: %s", routeID, strings.Join(parts, ", "))
}
