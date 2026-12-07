package endpoint

import (
	accesscontract "github.com/anytty/anytty/access/contract"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
)

// ReachabilityForCloudStatus is the D3-facing data source. It merges one
// already-loaded shared Cloud status with the route availability evaluated by
// the shared planner. It is pure: it never opens a Cloud/account session, dials
// a route, or mutates the endpoint registry.
func ReachabilityForCloudStatus(endpointID string, status accesscontract.RemoteCloudStatus, availability []clientendpoint.RouteAvailability, accountSessionAvailable bool) clientendpoint.EndpointReachability {
	projection := clientendpoint.ReachabilityForAvailability(
		clientendpoint.EndpointID(endpointID),
		accesscontract.CloudRouteStateForStatusWithAccount(status, accountSessionAvailable),
		availability,
	)
	projection.CloudDetail = status.Detail
	return projection
}
