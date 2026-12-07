package endpoint

import (
	"testing"

	accesscontract "github.com/anytty/anytty/access/contract"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
)

func TestReachabilityForCloudStatusMergesSharedProjection(t *testing.T) {
	availability := []clientendpoint.RouteAvailability{
		{RouteID: "local", Kind: clientendpoint.RouteLocalUnix, Available: true, Reason: clientendpoint.RouteAvailabilityAvailable},
		{RouteID: "ssh", Kind: clientendpoint.RouteSSHWebRTCTCP, Available: true, Reason: clientendpoint.RouteAvailabilityAvailable},
		{RouteID: "cloud", Kind: clientendpoint.RouteManagedWebRTC, Available: true, Reason: clientendpoint.RouteAvailabilityAvailable},
	}
	status := accesscontract.RemoteCloudStatus{
		Enabled: true, Enrolled: true, Running: true, Ready: false,
		State: "quota_limited", Detail: "relay quota exhausted",
	}
	projection := ReachabilityForCloudStatus("studio", status, availability, true)
	if projection.CloudRoute != accesscontract.CloudRouteQuotaLimited || projection.CloudDetail != status.Detail {
		t.Fatalf("Cloud projection = %+v", projection)
	}
	if !projection.Local || !projection.SSH || !projection.Cloud || !projection.Reachable {
		t.Fatalf("local-first routes were lost: %+v", projection)
	}

	unauthenticated := ReachabilityForCloudStatus("studio", accesscontract.RemoteCloudStatus{
		Enabled: true, Enrolled: true, Running: true, Ready: true, State: "online",
	}, availability, false)
	if unauthenticated.CloudRoute != accesscontract.CloudRouteUnauthenticated {
		t.Fatalf("unauthenticated Cloud route = %q", unauthenticated.CloudRoute)
	}
	if !unauthenticated.Reachable {
		t.Fatalf("missing account session blocked local-first reachability: %+v", unauthenticated)
	}
}
