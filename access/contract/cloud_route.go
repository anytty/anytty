package contract

import (
	"strings"

	"github.com/anytty/anytty/access/contract/cloudroute"
)

// CloudRouteState is the stable route-level projection of AnyTTY Cloud
// availability. It is deliberately orthogonal to endpoint reachability: a
// quota, subscription, or service failure only degrades the Cloud route and
// never marks the endpoint offline or disables local/LAN/SSH/pair/assist.
type CloudRouteState = cloudroute.State

const (
	// CloudRouteReady means the Cloud route is usable.
	CloudRouteReady CloudRouteState = cloudroute.Ready
	// CloudRouteQuotaLimited means a Cloud quota is exhausted.
	CloudRouteQuotaLimited CloudRouteState = cloudroute.QuotaLimited
	// CloudRouteSubscriptionInactive means the Cloud subscription is inactive.
	CloudRouteSubscriptionInactive CloudRouteState = cloudroute.SubscriptionInactive
	// CloudRouteUnauthenticated means the optional account session is unavailable.
	CloudRouteUnauthenticated CloudRouteState = cloudroute.Unauthenticated
	// CloudRouteDegraded means Cloud is configured but not ready.
	CloudRouteDegraded CloudRouteState = cloudroute.Degraded
	// CloudRouteDisabled means the local operator paused Cloud.
	CloudRouteDisabled CloudRouteState = cloudroute.Disabled
	// CloudRouteNotEnrolled means this pool has no Cloud enrollment record.
	CloudRouteNotEnrolled CloudRouteState = cloudroute.NotEnrolled
	// CloudRouteEntitlementDenied is the existing plan-denied state.
	CloudRouteEntitlementDenied CloudRouteState = cloudroute.EntitlementDenied
)

// CloudEntitlementProjection is the core-native subset of a commerce snapshot
// needed to derive a Cloud route state without importing protocol DTOs.
type CloudEntitlementProjection = cloudroute.EntitlementProjection

// CloudRouteStateForStatus maps the daemon/pool Cloud status to the stable
// route-level state. It cannot know whether an optional account session is
// available; callers that know should use CloudRouteStateForStatusWithAccount.
func CloudRouteStateForStatus(status RemoteCloudStatus) CloudRouteState {
	return CloudRouteStateForStatusWithAccount(status, true)
}

// CloudRouteStateForStatusWithAccount is CloudRouteStateForStatus with the
// caller-provided account-session availability flag.
func CloudRouteStateForStatusWithAccount(status RemoteCloudStatus, accountSessionAvailable bool) CloudRouteState {
	return cloudroute.StateForStatusWithAccount(cloudroute.Status{
		Enabled: status.Enabled, Enrolled: status.Enrolled, Running: status.Running, Ready: status.Ready,
		State: status.State, Detail: status.Detail,
	}, accountSessionAvailable)
}

// CloudRouteStateForEntitlement maps a commerce entitlement snapshot to the
// same route-level states.
func CloudRouteStateForEntitlement(entitlement CloudEntitlementProjection) CloudRouteState {
	return cloudroute.StateForEntitlement(entitlement)
}

// CloudRouteStateForErrorCode maps stable runtime error-code strings to the
// route projection without importing the runtime engine.
func CloudRouteStateForErrorCode(code string) CloudRouteState {
	return cloudroute.StateForErrorCode(strings.TrimSpace(code))
}
