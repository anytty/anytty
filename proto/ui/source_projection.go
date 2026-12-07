package proto

// Source projection kinds and tag keys used by the tui2 host to carry the
// Local-First unified device catalog (access/docs/PHASE_D_WORKFLOW.zh-CN.md
// WP-D3) to layout programs without adding fields to the wire schema.
//
// Source.Tags is already an append-only map on the stable Source message, so
// the catalog projection stays additive: older programs ignore these keys and
// newer programs can render the account/Cloud state without a protocol bump.
const (
	// SourceKindTerminal is an attachable terminal.
	SourceKindTerminal = "terminal"
	// SourceKindEndpoint is a daemon endpoint placeholder with no terminal.
	SourceKindEndpoint = "endpoint"
	// SourceKindCloud is the account-wide Cloud route/quota projection. It is
	// informational only: it never represents an offline terminal or endpoint.
	SourceKindCloud = "cloud"
)

const (
	// SourceTagDeviceStatus is "local", "paired" or "cloud_only".
	SourceTagDeviceStatus = "device.status"
	// SourceTagDeviceNeedsAccountPair is "true" for an ACTIVE Cloud-only device
	// that can be paired on demand.
	SourceTagDeviceNeedsAccountPair = "device.needs_account_pair"
	// SourceTagDeviceCloudRoute is the route-level CloudRouteState.
	SourceTagDeviceCloudRoute = "device.cloud_route"
	// SourceTagDeviceCloudDetail is the route-scoped Cloud explanation.
	SourceTagDeviceCloudDetail = "device.cloud_detail"
	// SourceTagDeviceCloudUsable reports whether the Cloud route is ready. It is
	// independent from SourceTagDeviceReachable.
	SourceTagDeviceCloudUsable = "device.cloud_usable"
	// SourceTagDeviceReachable reports whether a local/LAN/SSH route can carry a
	// session. Cloud state never changes this bit.
	SourceTagDeviceReachable = "device.reachable"
	// SourceTagDeviceLocal/LAN/SSH/Cloud are the orthogonal route bits.
	SourceTagDeviceLocal = "device.local"
	SourceTagDeviceLAN   = "device.lan"
	SourceTagDeviceSSH   = "device.ssh"
	SourceTagDeviceCloud = "device.cloud"
	// SourceTagDeviceAccountSession reports whether the optional account session
	// was available when the catalog was projected.
	SourceTagDeviceAccountSession = "device.account_session"
)

const (
	// SourceTagCloudRoute is the account-wide route-level CloudRouteState.
	SourceTagCloudRoute = "cloud.route"
	// SourceTagCloudDetail is the account-wide route/quota explanation.
	SourceTagCloudDetail = "cloud.detail"
	// SourceTagCloudAccountSession reports whether the account is signed in.
	SourceTagCloudAccountSession = "cloud.account_session"
	// SourceTagCloudQuota* are display-only commerce values. Empty/zero means
	// the commerce snapshot was unavailable; they are never errors.
	SourceTagCloudQuotaSubscription   = "cloud.quota.subscription"
	SourceTagCloudQuotaPlan           = "cloud.quota.plan"
	SourceTagCloudQuotaEntitlement    = "cloud.quota.entitlement"
	SourceTagCloudQuotaManagedP2P     = "cloud.quota.managed_p2p"
	SourceTagCloudQuotaRelay          = "cloud.quota.relay"
	SourceTagCloudQuotaRelayQuota     = "cloud.quota.relay_quota_bytes"
	SourceTagCloudQuotaRelayRemaining = "cloud.quota.relay_remaining_bytes"
	SourceTagCloudQuotaPeriodEnd      = "cloud.quota.period_end"
)
