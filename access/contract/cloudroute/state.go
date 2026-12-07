// Package cloudroute owns the leaf Cloud-route state projection. It has no
// dependency on access/runtime, access/contract, or the endpoint registry, so
// both the typed access contract and the shared endpoint planner can consume it
// without an import cycle.
package cloudroute

import "strings"

// State is the stable route-level projection of AnyTTY Cloud availability. It
// is deliberately orthogonal to endpoint reachability: a quota, subscription,
// or service failure only degrades the Cloud route and never marks the endpoint
// offline or disables local/LAN/SSH/pair/assist.
type State string

const (
	// Ready means the Cloud route is usable.
	Ready State = "ready"
	// QuotaLimited means a Cloud quota (pool/relay/concurrency) is exhausted.
	QuotaLimited State = "quota_limited"
	// SubscriptionInactive means the Cloud subscription is suspended, expired,
	// past due, or otherwise not active.
	SubscriptionInactive State = "subscription_inactive"
	// Unauthenticated means the optional account session is unavailable. It only
	// affects account-scoped Cloud features; local-first routes stay usable.
	Unauthenticated State = "unauthenticated"
	// Degraded means Cloud is configured but not ready for a non-quota reason
	// such as service unavailability, startup, or an unknown state.
	Degraded State = "degraded"
	// Disabled means the local operator paused Cloud.
	Disabled State = "disabled"
	// NotEnrolled means this pool has no Cloud enrollment record.
	NotEnrolled State = "not_enrolled"
	// EntitlementDenied is the existing plan-denied state. It is kept distinct
	// from quota exhaustion because the remediation differs.
	EntitlementDenied State = "entitlement_denied"
)

// Status is the primitive subset of a pool Cloud status needed to derive a
// route state.
type Status struct {
	Enabled, Enrolled, Running, Ready bool
	State, Detail                     string
}

// EntitlementProjection is the core-native subset of a commerce snapshot
// needed to derive a Cloud route state without importing protocol DTOs.
// Empty states mean the caller could not determine them and are treated as
// degraded rather than as a local/endpoint failure.
type EntitlementProjection struct {
	SubscriptionState   string
	EntitlementState    string
	ManagedP2PEnabled   bool
	RelayEnabled        bool
	RelayQuotaBytes     uint64
	RelayRemainingBytes uint64
}

// StateForStatus maps a pool Cloud status to the stable route-level state. It
// cannot know whether an optional account session is available; callers that
// know should use StateForStatusWithAccount.
func StateForStatus(status Status) State {
	return StateForStatusWithAccount(status, true)
}

// StateForStatusWithAccount is StateForStatus with the caller-provided
// account-session availability flag. A missing account session yields
// unauthenticated only when no more specific Cloud failure (disabled, not
// enrolled, quota, subscription, or plan denial) already explains the route.
func StateForStatusWithAccount(status Status, accountSessionAvailable bool) State {
	if !status.Enabled {
		return Disabled
	}
	if !status.Enrolled {
		return NotEnrolled
	}

	state := strings.ToLower(strings.TrimSpace(status.State))
	switch state {
	case "quota_limited":
		return QuotaLimited
	case "subscription_inactive":
		return SubscriptionInactive
	case "entitlement_denied":
		return EntitlementDenied
	case "degraded":
		return Degraded
	case "disabled":
		return Disabled
	case "not_enrolled":
		return NotEnrolled
	case "online", "ready":
		if !status.Running {
			return Degraded
		}
		if !accountSessionAvailable {
			return Unauthenticated
		}
		return Ready
	}

	// Some older/partial status projections only carry an actionable Detail.
	// Map a few stable substrings before falling back to degraded.
	detail := strings.ToLower(strings.TrimSpace(status.Detail))
	switch {
	case strings.Contains(detail, "quota") || strings.Contains(detail, "connection limit") || strings.Contains(detail, "limit is reached"):
		return QuotaLimited
	case strings.Contains(detail, "subscription") && (strings.Contains(detail, "inactive") || strings.Contains(detail, "expired") || strings.Contains(detail, "suspend") || strings.Contains(detail, "past due")):
		return SubscriptionInactive
	case strings.Contains(detail, "not signed in") || strings.Contains(detail, "unauthenticated") || strings.Contains(detail, "sign-in"):
		return Unauthenticated
	case strings.Contains(detail, "service unavailable") || strings.Contains(detail, "temporarily unavailable") || strings.Contains(detail, "degraded"):
		return Degraded
	}

	if !accountSessionAvailable {
		return Unauthenticated
	}
	if status.Ready && status.Running {
		return Ready
	}
	return Degraded
}

// StateForEntitlement maps a commerce entitlement snapshot to the same
// route-level states. Relay quota exhaustion is quota_limited; a suspended or
// expired plan is subscription_inactive; unknown data is degraded so the UI can
// explain the state instead of blocking local-first use.
func StateForEntitlement(entitlement EntitlementProjection) State {
	switch normalizeCommerceState(entitlement.SubscriptionState) {
	case "active", "cancel_at_period_end":
		// Still active; continue to the entitlement and relay checks.
	case "suspended", "expired", "past_due", "canceled":
		return SubscriptionInactive
	case "":
		return Degraded
	default:
		return Degraded
	}
	switch normalizeCommerceState(entitlement.EntitlementState) {
	case "active":
		// Still active; continue to the relay quota check.
	case "suspended", "expired":
		return SubscriptionInactive
	case "":
		return Degraded
	default:
		return Degraded
	}
	if entitlement.RelayEnabled && entitlement.RelayQuotaBytes > 0 && entitlement.RelayRemainingBytes == 0 {
		return QuotaLimited
	}
	if !entitlement.ManagedP2PEnabled && !entitlement.RelayEnabled {
		return EntitlementDenied
	}
	return Ready
}

// StateForErrorCode maps the stable access/engine/runtime error-code strings
// (for example relay_quota_exhausted or subscription_inactive) to the route
// projection without making this package depend on the runtime engine.
func StateForErrorCode(code string) State {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "quota_limited", "relay_quota_exhausted", "relay_concurrency_exhausted":
		return QuotaLimited
	case "subscription_inactive":
		return SubscriptionInactive
	case "entitlement_denied", "relay_not_in_plan":
		return EntitlementDenied
	case "unauthenticated":
		return Unauthenticated
	case "degraded", "unavailable", "relay_region_unavailable":
		return Degraded
	case "disabled":
		return Disabled
	case "not_enrolled":
		return NotEnrolled
	default:
		return Degraded
	}
}

func normalizeCommerceState(value string) string {
	state := strings.ToLower(strings.TrimSpace(value))
	state = strings.TrimPrefix(state, "subscription_state_")
	state = strings.TrimPrefix(state, "entitlement_state_")
	return state
}
