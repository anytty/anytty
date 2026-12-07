package endpoint

import "github.com/anytty/anytty/access/contract/cloudroute"

// EndpointReachability is the orthogonal projection of one endpoint's
// reachability across local/LAN/SSH routes and the independent Cloud route.
// Reachable is deliberately computed from non-Cloud routes only: a Cloud
// quota/entitlement failure may set CloudRoute to a degraded state, but it can
// never turn an endpoint that still has local/LAN/SSH access into an offline
// endpoint.
type EndpointReachability struct {
	EndpointID  string
	CloudRoute  cloudroute.State
	CloudDetail string
	Local       bool
	LAN         bool
	SSH         bool
	Cloud       bool
	Reachable   bool
}

// Allows reports whether the given route kind is available in the projection.
func (reachability EndpointReachability) Allows(kind RouteKind) bool {
	switch kind {
	case RouteLocalUnix:
		return reachability.Local
	case RouteDirectWebRTCTCP:
		return reachability.LAN
	case RouteSSHWebRTCTCP:
		return reachability.SSH
	case RouteManagedWebRTC:
		return reachability.Cloud
	default:
		return false
	}
}

// CloudUsable reports whether the Cloud route is both present and ready. It is
// independent from Reachable so callers can show a Cloud-only endpoint without
// collapsing the Cloud state into endpoint offline.
func (reachability EndpointReachability) CloudUsable() bool {
	return reachability.Cloud && reachability.CloudRoute == cloudroute.Ready
}

// AnyRouteAvailable reports whether any configured local-first or ready Cloud
// route can currently carry a session.
func (reachability EndpointReachability) AnyRouteAvailable() bool {
	return reachability.Reachable || reachability.CloudUsable()
}

// ReachabilityFor projects Cloud route state plus available route kinds. The
// routes argument contains only routes that are actually available to the
// caller for this generation.
func ReachabilityFor(cloud cloudroute.State, routes []RouteKind) EndpointReachability {
	return ReachabilityForEndpoint("", cloud, routes)
}

// ReachabilityForEndpoint is ReachabilityFor with an explicit stable endpoint ID.
func ReachabilityForEndpoint(endpointID EndpointID, cloud cloudroute.State, routes []RouteKind) EndpointReachability {
	projection := EndpointReachability{EndpointID: string(endpointID), CloudRoute: normalizeCloudRouteState(cloud)}
	for _, kind := range routes {
		switch kind {
		case RouteLocalUnix:
			projection.Local = true
		case RouteDirectWebRTCTCP:
			projection.LAN = true
		case RouteSSHWebRTCTCP:
			projection.SSH = true
		case RouteManagedWebRTC:
			projection.Cloud = true
		}
	}
	projection.Reachable = projection.Local || projection.LAN || projection.SSH
	return projection
}

// ReachabilityForAvailability is the TUI/CLI-facing data source: it consumes
// the same RouteAvailability projection the planner exposes and never opens a
// Cloud account session or dials a route.
func ReachabilityForAvailability(endpointID EndpointID, cloud cloudroute.State, availability []RouteAvailability) EndpointReachability {
	kinds := make([]RouteKind, 0, len(availability))
	for _, item := range availability {
		if item.Available {
			kinds = append(kinds, item.Kind)
		}
	}
	return ReachabilityForEndpoint(endpointID, cloud, kinds)
}

func normalizeCloudRouteState(state cloudroute.State) cloudroute.State {
	if state == "" {
		return cloudroute.Degraded
	}
	return state
}
