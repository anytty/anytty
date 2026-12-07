package endpoint

import (
	"context"
	"fmt"
	"time"

	"github.com/anytty/anytty/access/account"
	accesscontract "github.com/anytty/anytty/access/contract"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

// loadCloudAccountCatalog is the production CloudCatalogFunc. It makes at most
// one daemon-list request and one best-effort commerce request through the
// shared access/account client, refreshes the same owner-only session once on
// expiry/401, and never sends the account token to an Edge or Daemon. The
// caller owns the bounded context (DefaultUnifiedCloudTimeout).
func loadCloudAccountCatalog(ctx context.Context, session account.Session, sessionPath string, now func() time.Time) (CloudCatalog, error) {
	catalog := CloudCatalog{Route: accesscontract.CloudRouteDegraded}
	client, err := account.NewClient(session.ControllerOrigin)
	if err != nil {
		catalog.Detail = fmt.Sprintf("AnyTTY Cloud account client is unavailable: %v", err)
		return catalog, err
	}
	at := now().UTC()
	refresh := func() error {
		refreshed, refreshErr := refreshUnifiedSession(ctx, client, session, sessionPath, at)
		if refreshErr != nil {
			return refreshErr
		}
		session = refreshed
		return nil
	}
	if session.AccessExpired(at) {
		if refreshErr := refresh(); refreshErr != nil {
			catalog.Route = cloudRouteStateForListError(refreshErr)
			catalog.Detail = fmt.Sprintf("AnyTTY Cloud account session could not be refreshed: %v", refreshErr)
			return catalog, refreshErr
		}
	}
	response, listErr := client.ListDaemons(ctx, session.AccessToken)
	if account.IsUnauthenticated(listErr) {
		if refreshErr := refresh(); refreshErr == nil {
			response, listErr = client.ListDaemons(ctx, session.AccessToken)
		}
	}
	if listErr != nil {
		catalog.Route = cloudRouteStateForListError(listErr)
		catalog.Detail = fmt.Sprintf("AnyTTY Cloud devices are unavailable: %v", listErr)
		return catalog, listErr
	}
	catalog.Daemons = response.GetDaemons()

	commerce, commerceErr := client.GetCommerce(ctx, session.AccessToken)
	if account.IsUnauthenticated(commerceErr) {
		if refreshErr := refresh(); refreshErr == nil {
			commerce, commerceErr = client.GetCommerce(ctx, session.AccessToken)
		}
	}
	if commerceErr != nil {
		// The device list is still usable; quota is a display-only degradation.
		catalog.Route = accesscontract.CloudRouteDegraded
		catalog.Detail = fmt.Sprintf("AnyTTY Cloud quota status is unavailable: %v", commerceErr)
		catalog.Warnings = appendUniqueWarnings(catalog.Warnings, catalog.Detail)
		return catalog, nil
	}
	catalog.Quota = unifiedQuotaFromCommerce(commerce)
	catalog.Route = accesscontract.CloudRouteStateForEntitlement(accesscontract.CloudEntitlementProjection{
		SubscriptionState:   commerce.GetSubscription().GetState().String(),
		EntitlementState:    commerce.GetEntitlement().GetState().String(),
		ManagedP2PEnabled:   catalog.Quota.ManagedP2PEnabled,
		RelayEnabled:        catalog.Quota.RelayEnabled,
		RelayQuotaBytes:     catalog.Quota.RelayQuotaBytes,
		RelayRemainingBytes: catalog.Quota.RelayRemainingBytes,
	})
	if catalog.Route == "" {
		catalog.Route = accesscontract.CloudRouteDegraded
	}
	catalog.Detail = cloudQuotaDetail(catalog.Route, catalog.Quota)
	return catalog, nil
}

// refreshUnifiedSession rotates the one shared refresh token and persists it
// back to the same owner-only file. There is deliberately no TUI-specific
// account/session store.
func refreshUnifiedSession(ctx context.Context, client *account.Client, session account.Session, sessionPath string, now time.Time) (account.Session, error) {
	refreshed, err := account.RefreshSession(ctx, client, session, now)
	if err != nil {
		return account.Session{}, err
	}
	if err := account.SaveSession(sessionPath, refreshed); err != nil {
		return account.Session{}, err
	}
	return refreshed, nil
}

func unifiedQuotaFromCommerce(response *cloudv1.GetAccountCommerceResponse) UnifiedCloudQuota {
	quota := UnifiedCloudQuota{}
	if response == nil {
		return quota
	}
	subscription, entitlement, usage := response.GetSubscription(), response.GetEntitlement(), response.GetUsage()
	quota.Subscription = subscription.GetState().String()
	quota.Plan = subscription.GetPlanName()
	quota.Entitlement = entitlement.GetState().String()
	capability := entitlement.GetCapability()
	quota.ManagedP2PEnabled = capability.GetManagedP2PEnabled()
	quota.RelayEnabled = capability.GetRelayEnabled()
	quota.RelayQuotaBytes = capability.GetRelayMaxBytesPerPeriod()
	quota.RelayRemainingBytes = entitlement.GetRelayRemainingBytes()
	if usage != nil {
		if usage.GetQuotaBytes() > 0 {
			quota.RelayQuotaBytes = usage.GetQuotaBytes()
		}
		if usage.GetRemainingBytes() > 0 || usage.GetQuotaBytes() > 0 {
			quota.RelayRemainingBytes = usage.GetRemainingBytes()
		}
		if end := usage.GetPeriodEnd(); end != nil {
			quota.PeriodEnd = end.AsTime().UTC()
		}
	}
	return quota
}

// cloudQuotaDetail is the D3-2-facing summary. Wording stays route-scoped: a
// quota/subscription failure only explains why Cloud is unavailable and never
// implies the local pool or an endpoint is offline.
func cloudQuotaDetail(state accesscontract.CloudRouteState, quota UnifiedCloudQuota) string {
	switch state {
	case accesscontract.CloudRouteReady:
		if quota.RelayQuotaBytes > 0 {
			return fmt.Sprintf("AnyTTY Cloud route is ready (%s relay quota remaining).", humanBytes(quota.RelayRemainingBytes))
		}
		return "AnyTTY Cloud route is ready."
	case accesscontract.CloudRouteQuotaLimited:
		return "AnyTTY Cloud relay quota reached for this period; local, LAN, and SSH routes are unaffected."
	case accesscontract.CloudRouteSubscriptionInactive:
		return "AnyTTY Cloud subscription is inactive; local, LAN, and SSH routes are unaffected."
	case accesscontract.CloudRouteUnauthenticated:
		return "Not signed in to AnyTTY Cloud (optional); local, LAN, and SSH routes are unaffected."
	case accesscontract.CloudRouteEntitlementDenied:
		return "Current plan does not include AnyTTY Cloud routes; local, LAN, and SSH routes are unaffected."
	case accesscontract.CloudRouteDisabled:
		return "AnyTTY Cloud is disabled on this device; local, LAN, and SSH routes are unaffected."
	case accesscontract.CloudRouteNotEnrolled:
		return "This device is not enrolled in AnyTTY Cloud; local, LAN, and SSH routes are unaffected."
	default:
		return "AnyTTY Cloud route status is unavailable; local, LAN, and SSH routes are unaffected."
	}
}

func humanBytes(value uint64) string {
	const unit = uint64(1024)
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	amount := float64(value)
	index := 0
	for amount >= float64(unit) && index < len(units)-1 {
		amount /= float64(unit)
		index++
	}
	return fmt.Sprintf("%.1f %s", amount, units[index])
}
