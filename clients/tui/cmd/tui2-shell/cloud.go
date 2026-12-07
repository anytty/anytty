package main

import (
	"fmt"
	"strconv"
	"strings"

	wire "github.com/anytty/anytty/proto/ui"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// cloudRouteStatus is the program-side view of the host's account-wide Cloud
// projection. It is display-only: no field here gates local/SSH/pair/assist
// actions or opens a login flow.
type cloudRouteStatus struct {
	route          string
	detail         string
	accountSession bool
	subscription   string
	plan           string
	entitlement    string
	relayEnabled   bool
	relayQuota     uint64
	relayRemaining uint64
	quotaKnown     bool
}

// cloudStatusFromSource parses the host's kind="cloud" source. It returns nil
// for unrelated sources so the picker snapshot stays unchanged on older hosts.
func cloudStatusFromSource(source *pb.Source) *cloudRouteStatus {
	if source == nil || source.GetKind() != wire.SourceKindCloud {
		return nil
	}
	tags := source.GetTags()
	status := &cloudRouteStatus{
		route:          strings.TrimSpace(tags[wire.SourceTagCloudRoute]),
		detail:         strings.TrimSpace(tags[wire.SourceTagCloudDetail]),
		accountSession: tags[wire.SourceTagCloudAccountSession] == "true",
		subscription:   tags[wire.SourceTagCloudQuotaSubscription],
		plan:           tags[wire.SourceTagCloudQuotaPlan],
		entitlement:    tags[wire.SourceTagCloudQuotaEntitlement],
		relayEnabled:   tags[wire.SourceTagCloudQuotaRelay] == "true",
	}
	if status.route == "" {
		status.route = strings.TrimSpace(source.GetHealth())
	}
	status.relayQuota, _ = strconv.ParseUint(tags[wire.SourceTagCloudQuotaRelayQuota], 10, 64)
	status.relayRemaining, _ = strconv.ParseUint(tags[wire.SourceTagCloudQuotaRelayRemaining], 10, 64)
	status.quotaKnown = status.relayQuota > 0 || status.relayRemaining > 0
	return status
}

// cloudStatusNotice surfaces the route-scoped detail once, when the background
// refresh moves Cloud into a degraded quota/subscription state. It is a
// transient status, never a modal/login prompt, and it never touches local
// endpoints.
func cloudStatusNotice(previous, current *cloudRouteStatus) string {
	if current == nil || strings.TrimSpace(current.detail) == "" {
		return ""
	}
	if previous != nil && previous.route == current.route && previous.detail == current.detail {
		return ""
	}
	switch current.route {
	case "quota_limited", "subscription_inactive", "degraded", "entitlement_denied":
	default:
		return ""
	}
	detail := strings.TrimSpace(current.detail)
	if detail == "AnyTTY Cloud devices have not been loaded yet." {
		return ""
	}
	return detail
}

// cloudStatusLine is the persistent, non-blocking footer hint. The wording is
// route-scoped: unauthenticated Local-First users see no Cloud noise, and
// every degradation state explicitly keeps local/SSH routes usable without
// prompting for a login or upgrade.
func (m *model) cloudStatusLine() string {
	status := m.cloud
	if status == nil {
		return ""
	}
	switch status.route {
	case "", "unauthenticated":
		return ""
	case "ready":
		if status.quotaKnown && status.relayEnabled {
			return fmt.Sprintf("Cloud ready · %s relay left", formatByteCount(status.relayRemaining))
		}
		return ""
	case "quota_limited":
		return "Cloud quota reached · local/SSH active"
	case "subscription_inactive":
		return "Cloud subscription inactive · local/SSH active"
	case "degraded":
		return "Cloud route degraded · local/SSH active"
	case "entitlement_denied":
		return "Cloud route unavailable on plan · local/SSH active"
	case "disabled":
		return "Cloud disabled · local/SSH active"
	case "not_enrolled":
		return "Cloud not enrolled · local/SSH active"
	default:
		return fmt.Sprintf("Cloud %s · local/SSH active", status.route)
	}
}

// formatByteCount keeps the footer quota compact without importing the
// endpoint package into the layout program.
func formatByteCount(value uint64) string {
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

// sourceNeedsAccountPair reports whether one picker endpoint is an ACTIVE
// Cloud-only device that must be paired on selection.
func sourceNeedsAccountPair(source *pb.Source) bool {
	if source == nil || source.GetKind() != wire.SourceKindEndpoint {
		return false
	}
	return source.GetTags()[wire.SourceTagDeviceNeedsAccountPair] == "true"
}

// sourceDeviceStatus reads the additive D3 status tag ("local", "paired",
// "cloud_only"); empty means the host did not project a unified catalog.
func sourceDeviceStatus(source *pb.Source) string {
	if source == nil {
		return ""
	}
	return source.GetTags()[wire.SourceTagDeviceStatus]
}
