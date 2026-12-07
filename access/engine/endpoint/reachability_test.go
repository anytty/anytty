package endpoint

import (
	"testing"

	"github.com/anytty/anytty/access/contract/cloudroute"
)

// V1: Cloud quota/entitlement failures only degrade the Cloud route. Local,
// LAN/Direct and SSH routes stay available and the endpoint stays reachable.
func TestCloudDegradationNeverMakesLocalEndpointUnreachable(t *testing.T) {
	routes := []RouteKind{RouteLocalUnix, RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC}
	states := []cloudroute.State{
		cloudroute.QuotaLimited,
		cloudroute.SubscriptionInactive,
		cloudroute.Degraded,
	}
	for _, state := range states {
		t.Run(string(state), func(t *testing.T) {
			projection := ReachabilityForEndpoint("studio", state, routes)
			if projection.CloudRoute != state {
				t.Fatalf("CloudRoute = %q, want %q", projection.CloudRoute, state)
			}
			if !projection.Local || !projection.LAN || !projection.SSH || !projection.Cloud {
				t.Fatalf("route projection = %+v, want all route kinds", projection)
			}
			if !projection.Reachable {
				t.Fatalf("endpoint became unreachable when only Cloud was degraded: %+v", projection)
			}
			if !projection.Allows(RouteManagedWebRTC) {
				t.Fatal("Cloud route disappeared from the projection")
			}
		})
	}
}

// V2: The pure projection never mutates route availability, and Cloud state is
// the only field that changes between Cloud failure modes.
func TestReachabilityProjectionIsPureAndCloudOrthogonal(t *testing.T) {
	routes := []RouteKind{RouteLocalUnix, RouteSSHWebRTCTCP}
	base := ReachabilityForEndpoint("studio", cloudroute.Ready, routes)
	for _, state := range []cloudroute.State{
		cloudroute.QuotaLimited,
		cloudroute.SubscriptionInactive,
		cloudroute.Unauthenticated,
		cloudroute.Disabled,
	} {
		next := ReachabilityForEndpoint("studio", state, routes)
		if next.Local != base.Local || next.SSH != base.SSH || next.LAN != base.LAN || next.Cloud != base.Cloud || next.Reachable != base.Reachable {
			t.Fatalf("Cloud state %q changed non-Cloud route availability: base=%+v next=%+v", state, base, next)
		}
	}
	if len(routes) != 2 || routes[0] != RouteLocalUnix || routes[1] != RouteSSHWebRTCTCP {
		t.Fatalf("input route list was mutated: %#v", routes)
	}
}

func TestReachabilityCloudOnlyKeepsCloudStateExplicit(t *testing.T) {
	projection := ReachabilityForEndpoint("cloud-only", cloudroute.QuotaLimited, []RouteKind{RouteManagedWebRTC})
	if projection.Reachable {
		t.Fatalf("Cloud-only endpoint without a usable Cloud route reported Reachable: %+v", projection)
	}
	if projection.CloudUsable() {
		t.Fatalf("quota-limited Cloud route reported usable: %+v", projection)
	}
	if projection.AnyRouteAvailable() {
		t.Fatalf("quota-limited Cloud-only endpoint reported an available route: %+v", projection)
	}
	ready := ReachabilityForEndpoint("cloud-only", cloudroute.Ready, []RouteKind{RouteManagedWebRTC})
	if ready.Reachable {
		t.Fatalf("Cloud readiness leaked into the local-first Reachable bit: %+v", ready)
	}
	if !ready.CloudUsable() || !ready.AnyRouteAvailable() {
		t.Fatalf("ready Cloud-only route was not usable: %+v", ready)
	}
}

func TestReachabilityForProjectsOnlyRouteBits(t *testing.T) {
	projection := ReachabilityFor(cloudroute.QuotaLimited, []RouteKind{RouteLocalUnix, RouteDirectWebRTCTCP})
	if !projection.Local || !projection.LAN || projection.SSH || projection.Cloud {
		t.Fatalf("route bits = %+v", projection)
	}
	if !projection.Reachable {
		t.Fatalf("local/Direct endpoint was not reachable: %+v", projection)
	}
	if projection.EndpointID != "" {
		t.Fatalf("EndpointID = %q, want empty", projection.EndpointID)
	}
}

func TestReachabilityForAvailabilityIgnoresUnavailableCloudRoute(t *testing.T) {
	availability := []RouteAvailability{
		{RouteID: "local", Kind: RouteLocalUnix, Available: true, Reason: RouteAvailabilityAvailable},
		{RouteID: "ssh", Kind: RouteSSHWebRTCTCP, Available: true, Reason: RouteAvailabilityAvailable},
		{RouteID: "direct", Kind: RouteDirectWebRTCTCP, Available: false, Reason: RouteAvailabilityCredentialUnavailable},
		{RouteID: "cloud", Kind: RouteManagedWebRTC, Available: false, Reason: RouteAvailabilityCloudUnavailable},
	}
	projection := ReachabilityForAvailability("studio", cloudroute.QuotaLimited, availability)
	if !projection.Reachable || !projection.Local || !projection.SSH || projection.LAN || projection.Cloud {
		t.Fatalf("availability projection = %+v", projection)
	}
}
