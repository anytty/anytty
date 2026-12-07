package contract

import "testing"

func TestCloudRouteStateForStatusMapsStableStates(t *testing.T) {
	tests := []struct {
		name    string
		status  RemoteCloudStatus
		want    CloudRouteState
		session bool
	}{
		{name: "ready online", status: RemoteCloudStatus{Enabled: true, Enrolled: true, Running: true, Ready: true, State: "online"}, want: CloudRouteReady, session: true},
		{name: "ready explicit", status: RemoteCloudStatus{Enabled: true, Enrolled: true, Running: true, Ready: true, State: "ready"}, want: CloudRouteReady, session: true},
		{name: "ready without state", status: RemoteCloudStatus{Enabled: true, Enrolled: true, Running: true, Ready: true}, want: CloudRouteReady, session: true},
		{name: "ready without session", status: RemoteCloudStatus{Enabled: true, Enrolled: true, Running: true, Ready: true}, want: CloudRouteUnauthenticated, session: false},
		{name: "quota", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "quota_limited", Detail: "pool limit reached"}, want: CloudRouteQuotaLimited, session: true},
		{name: "subscription", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "subscription_inactive"}, want: CloudRouteSubscriptionInactive, session: true},
		{name: "entitlement denied", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "entitlement_denied"}, want: CloudRouteEntitlementDenied, session: true},
		{name: "degraded state", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "degraded"}, want: CloudRouteDegraded, session: true},
		{name: "service unavailable detail", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "unknown", Detail: "Cloud service unavailable"}, want: CloudRouteDegraded, session: true},
		{name: "disabled", status: RemoteCloudStatus{Enabled: false, Enrolled: true, State: "disabled"}, want: CloudRouteDisabled, session: true},
		{name: "not enrolled", status: RemoteCloudStatus{Enabled: true, Enrolled: false, State: "not_enrolled"}, want: CloudRouteNotEnrolled, session: true},
		{name: "unknown without session", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "starting"}, want: CloudRouteDegraded, session: true},
		{name: "unauthenticated flag", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "starting"}, want: CloudRouteUnauthenticated, session: false},
		{name: "online without session", status: RemoteCloudStatus{Enabled: true, Enrolled: true, Running: true, Ready: true, State: "online"}, want: CloudRouteUnauthenticated, session: false},
		{name: "specific failure wins over session", status: RemoteCloudStatus{Enabled: true, Enrolled: true, State: "quota_limited"}, want: CloudRouteQuotaLimited, session: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := CloudRouteStateForStatusWithAccount(test.status, test.session); got != test.want {
				t.Fatalf("CloudRouteStateForStatusWithAccount() = %q, want %q", got, test.want)
			}
			if test.session {
				if got := CloudRouteStateForStatus(test.status); got != test.want {
					t.Fatalf("CloudRouteStateForStatus() = %q, want %q", got, test.want)
				}
			}
		})
	}
}

func TestCloudRouteStateForStatusUsesDetailFallback(t *testing.T) {
	tests := []struct {
		detail string
		want   CloudRouteState
	}{
		{detail: "AnyTTY Cloud pool connection limit is reached (limit 2)", want: CloudRouteQuotaLimited},
		{detail: "AnyTTY Cloud subscription is inactive; renew it", want: CloudRouteSubscriptionInactive},
		{detail: "not signed in to AnyTTY Cloud", want: CloudRouteUnauthenticated},
	}
	for _, test := range tests {
		status := RemoteCloudStatus{Enabled: true, Enrolled: true, State: "unknown", Detail: test.detail}
		if got := CloudRouteStateForStatus(status); got != test.want {
			t.Fatalf("detail %q = %q, want %q", test.detail, got, test.want)
		}
	}
}

func TestCloudRouteStateForEntitlement(t *testing.T) {
	tests := []struct {
		name  string
		input CloudEntitlementProjection
		want  CloudRouteState
	}{
		{name: "active", input: CloudEntitlementProjection{SubscriptionState: "active", EntitlementState: "active", ManagedP2PEnabled: true, RelayEnabled: true, RelayQuotaBytes: 100, RelayRemainingBytes: 50}, want: CloudRouteReady},
		{name: "proto enum active", input: CloudEntitlementProjection{SubscriptionState: "SUBSCRIPTION_STATE_ACTIVE", EntitlementState: "ENTITLEMENT_STATE_ACTIVE", ManagedP2PEnabled: true}, want: CloudRouteReady},
		{name: "cancel at period end", input: CloudEntitlementProjection{SubscriptionState: "cancel_at_period_end", EntitlementState: "active", ManagedP2PEnabled: true}, want: CloudRouteReady},
		{name: "suspended", input: CloudEntitlementProjection{SubscriptionState: "suspended", EntitlementState: "active"}, want: CloudRouteSubscriptionInactive},
		{name: "entitlement expired", input: CloudEntitlementProjection{SubscriptionState: "active", EntitlementState: "expired"}, want: CloudRouteSubscriptionInactive},
		{name: "relay quota", input: CloudEntitlementProjection{SubscriptionState: "active", EntitlementState: "active", ManagedP2PEnabled: true, RelayEnabled: true, RelayQuotaBytes: 100, RelayRemainingBytes: 0}, want: CloudRouteQuotaLimited},
		{name: "no cloud capability", input: CloudEntitlementProjection{SubscriptionState: "active", EntitlementState: "active"}, want: CloudRouteEntitlementDenied},
		{name: "unknown", input: CloudEntitlementProjection{}, want: CloudRouteDegraded},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := CloudRouteStateForEntitlement(test.input); got != test.want {
				t.Fatalf("CloudRouteStateForEntitlement() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCloudRouteStateForErrorCode(t *testing.T) {
	tests := map[string]CloudRouteState{
		"relay_quota_exhausted":       CloudRouteQuotaLimited,
		"relay_concurrency_exhausted": CloudRouteQuotaLimited,
		"subscription_inactive":       CloudRouteSubscriptionInactive,
		"entitlement_denied":          CloudRouteEntitlementDenied,
		"relay_not_in_plan":           CloudRouteEntitlementDenied,
		"unauthenticated":             CloudRouteUnauthenticated,
		"relay_region_unavailable":    CloudRouteDegraded,
		"unavailable":                 CloudRouteDegraded,
		"disabled":                    CloudRouteDisabled,
		"not_enrolled":                CloudRouteNotEnrolled,
		"mystery":                     CloudRouteDegraded,
	}
	for code, want := range tests {
		if got := CloudRouteStateForErrorCode(code); got != want {
			t.Fatalf("CloudRouteStateForErrorCode(%q) = %q, want %q", code, got, want)
		}
	}
}
