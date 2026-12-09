package endpoint

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	cloud "github.com/anytty/anytty/access/cloud"
	accesscontract "github.com/anytty/anytty/access/contract"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	accessruntime "github.com/anytty/anytty/access/runtime"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
)

// DefaultUnifiedCloudTimeout bounds the optional account list/quota refresh.
const DefaultUnifiedCloudTimeout = 5 * time.Second
const DefaultUnifiedPreSyncTimeout = 8 * time.Second

// defaultUnifiedCredentialTimeout bounds local credential-store resolution
// during the first-paint projection. A stale cross-process lock can never
// postpone the local list indefinitely.
const defaultUnifiedCredentialTimeout = 2 * time.Second

// UnifiedCloudQuota is the already-fetched, non-blocking quota projection D3-2
// can render next to the Cloud route state. Empty values mean the account
// commerce snapshot was unavailable; they are not an error.
type UnifiedCloudQuota struct {
	Subscription        string
	Plan                string
	Entitlement         string
	ManagedP2PEnabled   bool
	RelayEnabled        bool
	RelayQuotaBytes     uint64
	RelayRemainingBytes uint64
	PeriodEnd           time.Time
}

// CloudCatalog is one optional-account snapshot: the enrolled daemon list plus
// the account-wide Cloud route/quota state. It never carries an access or
// refresh token.
type CloudCatalog struct {
	Daemons  []*cloudv1.ManagedDaemon
	Route    accesscontract.CloudRouteState
	Detail   string
	Quota    UnifiedCloudQuota
	Warnings []string
}

// CloudCatalogFunc loads the optional-account snapshot. The shared account
// client is the production implementation; tests inject a fake so no network
// is required. It must respect the caller's bounded context.
type CloudCatalogFunc func(context.Context, account.Session) (CloudCatalog, error)

// UnifiedDevice is one device in the Local-First unified catalog. A device can
// be local-only, local+Cloud (same pinned DaemonIdentity) or Cloud-only.
type UnifiedDevice struct {
	EndpointID       string
	Label            string
	Identity         clientendpoint.DaemonIdentity
	LocalConfig      *Config                // nil when the daemon is not in endpoints.yaml
	CloudDaemon      *cloudv1.ManagedDaemon // nil when the daemon is not in the account list
	NeedsAccountPair bool
	Reachability     clientendpoint.EndpointReachability
	Quota            accesscontract.CloudRouteState
	CloudDetail      string
}

// CloudOnly reports whether the device exists only in the optional account
// list. A Cloud-only device must never be rendered as a local offline device.
func (device UnifiedDevice) CloudOnly() bool {
	return device.LocalConfig == nil
}

// LocalOffline reports whether a device that has local-first routes currently
// has none of them usable. A Cloud-only device is never "locally offline"; its
// independent Cloud state is expressed by Reachability.CloudUsable and Quota.
func (device UnifiedDevice) LocalOffline() bool {
	return !device.CloudOnly() && !device.Reachability.Reachable
}

// UnifiedDeviceList is the non-blocking unified catalog projection. Devices
// and Warnings are deterministic; Cloud is orthogonal to local reachability.
type UnifiedDeviceList struct {
	Devices                 []UnifiedDevice
	Warnings                []string
	Cloud                   accesscontract.CloudRouteState
	AccountSessionAvailable bool
	// CloudDetail is the account-wide Cloud/quota summary for D3-2. It is
	// informational: quota/degraded/unauthenticated never abort the local list.
	CloudDetail string
	CloudQuota  UnifiedCloudQuota

	local           unifiedLocalState
	lastCloud       cloudProjection
	hasCloudRefresh bool
}

// UnifiedDeviceOptions configures the unified catalog. The zero value reads the
// default CLI/TUI registries and account session and uses the shared account
// client for one bounded Cloud refresh.
type UnifiedDeviceOptions struct {
	// RegistryPaths is the ordered read list of CLI-owned endpoints.yaml files
	// (explicit TUI2_ENDPOINTS/-endpoints first, then the default path).
	RegistryPaths []string
	// CredentialDir overrides the owner-only credential store directory.
	CredentialDir string
	// SessionPath overrides the shared account session file.
	SessionPath string
	// CloudTimeout bounds the optional account list/quota refresh.
	CloudTimeout time.Duration
	// Now is the clock seam used for session expiry.
	Now func() time.Time
	// CloudCatalog replaces the shared account HTTP client (tests, or a host
	// that already has a fresh catalog).
	CloudCatalog CloudCatalogFunc
	// PreSync overrides accountpairing.SyncAccountDevices for background
	// pre-sync of online same-account devices (tests).
	PreSync func(context.Context, accountpairing.SyncOptions) (accountpairing.SyncReport, error)
}

func (options UnifiedDeviceOptions) withDefaults() UnifiedDeviceOptions {
	if len(options.RegistryPaths) == 0 {
		options.RegistryPaths = RegistryPathsFromEnv()
	}
	if strings.TrimSpace(options.CredentialDir) == "" {
		options.CredentialDir = tuiCredentialDir()
	}
	if strings.TrimSpace(options.SessionPath) == "" {
		options.SessionPath = account.DefaultSessionPath()
	}
	if options.CloudTimeout <= 0 {
		options.CloudTimeout = DefaultUnifiedCloudTimeout
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.CloudCatalog == nil {
		sessionPath, now := options.SessionPath, options.Now
		options.CloudCatalog = func(ctx context.Context, session account.Session) (CloudCatalog, error) {
			return loadCloudAccountCatalog(ctx, session, sessionPath, now)
		}
	}
	return options
}

// unifiedLocalState is the immutable Local-First snapshot that does not depend
// on the optional Cloud list. RefreshUnifiedDevicesCloud reuses it so the
// asynchronous refresh never re-reads or mutates the local registry.
type unifiedLocalState struct {
	options          UnifiedDeviceOptions
	sessionAvailable bool
	entries          []sharedEndpointEntry
	warnings         []string
	// loadCatalog captures the account session in a closure instead of
	// storing tokens in a list value that callers may log with %+v.
	loadCatalog func(context.Context) (CloudCatalog, error)
}

// cloudProjection is one refresh result merged into the local snapshot.
type cloudProjection struct {
	Daemons  []*cloudv1.ManagedDaemon
	Route    accesscontract.CloudRouteState
	Detail   string
	Quota    UnifiedCloudQuota
	Warnings []string
}

// LoadUnifiedDevicesLocal returns the Local-First projection immediately. It
// reads endpoints.yaml and the optional account session file, but never calls
// the Controller (or any other network) even when a session exists. The
// returned list can be painted before LoadUnifiedDevices/Refresh...Cloud run.
func LoadUnifiedDevicesLocal(options UnifiedDeviceOptions) UnifiedDeviceList {
	state := loadUnifiedLocalState(options)
	route, detail := state.initialCloudState()
	return state.project(cloudProjection{Route: route, Detail: detail})
}

// RefreshUnifiedDevicesCloud merges the optional account catalog into a list
// returned by LoadUnifiedDevicesLocal. Callers run it in a goroutine; it only
// performs one bounded account refresh and always returns local devices even
// when Cloud is unavailable. The value must preserve the unexported local
// snapshot (copy the value, do not rebuild the struct).
func RefreshUnifiedDevicesCloud(ctx context.Context, local UnifiedDeviceList) UnifiedDeviceList {
	if local.local.options.CloudCatalog == nil {
		// Not produced by LoadUnifiedDevicesLocal: fall back to a full default
		// load instead of silently dropping local devices.
		return LoadUnifiedDevices(ctx, local.local.options)
	}
	if !local.AccountSessionAvailable {
		return local
	}
	projection := loadUnifiedCloudProjection(ctx, local.local)
	if projection.Route == accesscontract.CloudRouteUnauthenticated {
		local.local.sessionAvailable = false
	}
	projected := local.local.project(projection)
	projected.lastCloud = projection
	projected.hasCloudRefresh = true
	return projected
}

// UnifiedDevicesNeedPreSync reports whether any active, online account daemon
// still lacks a local endpoint or usable Cloud route/credential.
func UnifiedDevicesNeedPreSync(list UnifiedDeviceList) bool {
	if !list.AccountSessionAvailable || list.Cloud != accesscontract.CloudRouteReady {
		return false
	}
	for _, d := range list.Devices {
		if d.CloudDaemon != nil && unifiedCloudDaemonConnectable(d.CloudDaemon) && (d.CloudOnly() || !d.Reachability.Cloud) {
			return true
		}
	}
	return false
}

// PreSyncUnifiedDevices runs a bounded, non-fatal background pre-sync for
// online same-account devices missing local credentials, reusing the fetched list.
func PreSyncUnifiedDevices(ctx context.Context, list UnifiedDeviceList, skipDaemonIDs ...string) (accountpairing.SyncReport, bool) {
	if !UnifiedDevicesNeedPreSync(list) {
		return accountpairing.SyncReport{}, false
	}
	opts := list.local.options.withDefaults()
	session, _, ok := loadUnifiedSession(opts.SessionPath, opts.Now)
	if !ok {
		return accountpairing.SyncReport{}, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultUnifiedPreSyncTimeout)
		defer cancel()
	}
	localDaemonID := ""
	if rec, err := cloud.LoadRecord(accessruntime.EnrollmentRecordPath()); err == nil && strings.TrimSpace(rec.AccountID) == strings.TrimSpace(session.Profile.AccountID) {
		localDaemonID = strings.TrimSpace(rec.DaemonID)
	}
	report, err := accountpairing.SyncFromSession(ctx, accountpairing.SessionSyncOptions{
		Session: session, SessionPath: opts.SessionPath, LocalDaemonID: localDaemonID, SkipDaemonIDs: skipDaemonIDs,
		Product: cloudv1.ClientProduct_CLIENT_PRODUCT_TUI, SoftwareVersion: "anytty-tui",
		CredentialDir: opts.CredentialDir, RegistryPath: SharedRegistryPath(),
		Daemons: list.lastCloud.Daemons, Now: opts.Now, SyncFunc: opts.PreSync,
	})
	if err != nil {
		return accountpairing.SyncReport{}, false
	}
	return report, true
}

// ReloadUnifiedDevicesLocal re-reads local endpoints.yaml and re-projects
// against the previously fetched Cloud snapshot without network calls.
func ReloadUnifiedDevicesLocal(existing UnifiedDeviceList) UnifiedDeviceList {
	state := loadUnifiedLocalState(existing.local.options)
	if !existing.hasCloudRefresh {
		route, detail := state.initialCloudState()
		return state.project(cloudProjection{Route: route, Detail: detail})
	}
	projected := state.project(existing.lastCloud)
	projected.lastCloud, projected.hasCloudRefresh = existing.lastCloud, true
	return projected
}

// LoadUnifiedDevices is the one-shot local+Cloud loader. It loads local
// devices first and only then performs the bounded Cloud refresh, so callers
// that need first paint should use LoadUnifiedDevicesLocal plus
// RefreshUnifiedDevicesCloud instead of blocking on this call.
func LoadUnifiedDevices(ctx context.Context, options UnifiedDeviceOptions) UnifiedDeviceList {
	return RefreshUnifiedDevicesCloud(ctx, LoadUnifiedDevicesLocal(options))
}

func loadUnifiedLocalState(options UnifiedDeviceOptions) unifiedLocalState {
	options = options.withDefaults()
	entries, warnings := loadSharedEndpointEntries(options.RegistryPaths...)
	session, sessionWarnings, available := loadUnifiedSession(options.SessionPath, options.Now)
	warnings = appendUniqueWarnings(warnings, sessionWarnings...)
	state := unifiedLocalState{
		options: options, sessionAvailable: available,
		entries: entries, warnings: warnings,
	}
	if available {
		state.loadCatalog = func(ctx context.Context) (CloudCatalog, error) {
			return options.CloudCatalog(ctx, session)
		}
	}
	return state
}

// loadUnifiedSession reuses the single CLI/TUI account session. A missing or
// unusable session is a normal Local-First state, never a login wall.
func loadUnifiedSession(path string, now func() time.Time) (account.Session, []string, bool) {
	session, err := account.LoadSession(path)
	switch {
	case errors.Is(err, account.ErrSessionNotFound):
		return account.Session{}, nil, false
	case err != nil:
		return account.Session{}, []string{
			fmt.Sprintf("AnyTTY Cloud account session %s could not be read: %v (local, LAN, and SSH routes are unaffected)", path, err),
		}, false
	case session.Expired(now().UTC()):
		return account.Session{}, []string{
			"AnyTTY Cloud account session expired; run `anytty cloud login` when you want Cloud routes (local, LAN, and SSH routes are unaffected)",
		}, false
	default:
		return session, nil, true
	}
}

func (state unifiedLocalState) initialCloudState() (accesscontract.CloudRouteState, string) {
	if !state.sessionAvailable {
		return accesscontract.CloudRouteUnauthenticated, ""
	}
	return accesscontract.CloudRouteDegraded, "AnyTTY Cloud devices have not been loaded yet."
}

func loadUnifiedCloudProjection(ctx context.Context, state unifiedLocalState) cloudProjection {
	if state.loadCatalog == nil {
		return cloudProjection{
			Route:  accesscontract.CloudRouteDegraded,
			Detail: "AnyTTY Cloud catalog is unavailable; local routes are unaffected.",
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, state.options.CloudTimeout)
	defer cancel()
	catalog, err := state.loadCatalog(ctx)
	projection := cloudProjection{
		Daemons: catalog.Daemons, Route: catalog.Route, Detail: catalog.Detail,
		Quota: catalog.Quota, Warnings: appendUniqueWarnings(nil, catalog.Warnings...),
	}
	if projection.Route == "" {
		if err != nil {
			projection.Route = cloudRouteStateForListError(err)
		} else {
			// A catalog without an explicit route has not proven Cloud is
			// ready; stay conservative instead of inventing a usable route.
			projection.Route = accesscontract.CloudRouteDegraded
		}
	}
	if err != nil {
		projection.Daemons = nil
		projection.Warnings = appendUniqueWarnings(projection.Warnings,
			fmt.Sprintf("AnyTTY Cloud devices are unavailable: %v. Local, LAN, SSH, pair, and assist routes are unaffected.", err))
	}
	if projection.Detail == "" {
		projection.Detail = cloudQuotaDetail(projection.Route, projection.Quota)
	}
	return projection
}

// cloudRouteStateForListError maps a Controller/list/transport failure to a
// route-only state. Unknown and transport failures stay degraded; they never
// become a local endpoint offline state.
func cloudRouteStateForListError(err error) accesscontract.CloudRouteState {
	if err == nil {
		return accesscontract.CloudRouteReady
	}
	if account.IsUnauthenticated(err) {
		return accesscontract.CloudRouteUnauthenticated
	}
	return accesscontract.CloudRouteStateForErrorCode(cloudAPIErrorCode(err))
}

func cloudAPIErrorCode(err error) string {
	var apiError *account.APIError
	if errors.As(err, &apiError) {
		return apiError.Code
	}
	return ""
}

func (state unifiedLocalState) project(cloud cloudProjection) UnifiedDeviceList {
	warnings := appendUniqueWarnings(nil, state.warnings...)
	warnings = appendUniqueWarnings(warnings, cloud.Warnings...)
	list := UnifiedDeviceList{
		Warnings:                warnings,
		Cloud:                   cloud.Route,
		CloudDetail:             cloud.Detail,
		CloudQuota:              cloud.Quota,
		AccountSessionAvailable: state.sessionAvailable,
		local:                   state,
	}
	if list.Cloud == "" {
		list.Cloud = accesscontract.CloudRouteUnauthenticated
		if state.sessionAvailable {
			list.Cloud = accesscontract.CloudRouteDegraded
		}
	}
	if list.CloudDetail == "" {
		list.CloudDetail = cloudQuotaDetail(list.Cloud, list.CloudQuota)
	}

	byIdentity, cloudOrder, cloudWarnings := indexUnifiedCloudDaemons(cloud.Daemons)
	list.Warnings = appendUniqueWarnings(list.Warnings, cloudWarnings...)
	credentials := remoteauth.NewCredentialStore(state.options.CredentialDir)
	supported := DefaultRouteKinds()
	credentialCtx, cancelCredentials := context.WithTimeout(context.Background(), defaultUnifiedCredentialTimeout)
	defer cancelCredentials()

	entries := append([]sharedEndpointEntry(nil), state.entries...)
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Endpoint.ID < entries[j].Endpoint.ID
	})
	takenIDs := make(map[string]bool, len(entries)+len(cloudOrder))
	for _, entry := range entries {
		takenIDs[string(entry.Endpoint.ID)] = true
	}

	devices := make([]UnifiedDevice, 0, len(entries)+len(cloudOrder))
	owners := make(map[clientendpoint.DaemonIdentity]string, len(entries))
	merged := make(map[clientendpoint.DaemonIdentity]bool, len(cloudOrder))
	for _, entry := range entries {
		identity := entry.Endpoint.DaemonIdentity
		if !identity.Empty() {
			if ownerID, duplicate := owners[identity]; duplicate {
				list.Warnings = appendUniqueWarnings(list.Warnings, fmt.Sprintf(
					"endpoint %s repeats the pool identity of endpoint %s; listed once", entry.Endpoint.ID, ownerID))
				continue
			}
			owners[identity] = string(entry.Endpoint.ID)
		}
		var managed *cloudv1.ManagedDaemon
		if !identity.Empty() {
			managed = byIdentity[identity]
		}
		var attached *cloudv1.ManagedDaemon
		if managed != nil {
			attached = proto.Clone(managed).(*cloudv1.ManagedDaemon)
			merged[identity] = true
		}
		device, warning := unifiedLocalDevice(credentialCtx, entry.Endpoint, attached, cloud, credentials, supported)
		list.Warnings = appendUniqueWarnings(list.Warnings, warning)
		devices = append(devices, device)
	}

	for _, managed := range cloudOrder {
		identity := managedIdentity(managed)
		if merged[identity] {
			continue
		}
		daemonID := strings.TrimSpace(managed.GetDaemon().GetDaemonId())
		endpointID, renamed := unifiedCloudEndpointID(daemonID, identity, takenIDs)
		if renamed {
			list.Warnings = appendUniqueWarnings(list.Warnings, fmt.Sprintf(
				"AnyTTY Cloud daemon %s is listed as %s because endpoint %s already exists with a different identity",
				daemonID, endpointID, daemonID))
		}
		devices = append(devices, unifiedCloudDevice(endpointID, managed, cloud))
	}

	sortUnifiedDevices(devices)
	list.Devices = devices
	return list
}

// indexUnifiedCloudDaemons validates and de-duplicates the optional account
// list by pinned DaemonIdentity. Order is deterministic (daemon ID, then
// fingerprint) and every skipped entry becomes a non-fatal warning.
func indexUnifiedCloudDaemons(values []*cloudv1.ManagedDaemon) (map[clientendpoint.DaemonIdentity]*cloudv1.ManagedDaemon, []*cloudv1.ManagedDaemon, []string) {
	ordered := make([]*cloudv1.ManagedDaemon, 0, len(values))
	var warnings []string
	for _, value := range values {
		if value == nil || value.GetDaemon() == nil {
			warnings = appendUniqueWarnings(warnings, "AnyTTY Cloud device list contained an empty entry; ignored")
			continue
		}
		if strings.TrimSpace(value.GetDaemon().GetDaemonId()) == "" {
			warnings = appendUniqueWarnings(warnings, "AnyTTY Cloud device list contained a daemon without an ID; ignored")
			continue
		}
		ordered = append(ordered, value)
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := ordered[i].GetDaemon().GetDaemonId(), ordered[j].GetDaemon().GetDaemonId()
		if left != right {
			return left < right
		}
		return managedIdentity(ordered[i]).DeviceFingerprint < managedIdentity(ordered[j]).DeviceFingerprint
	})

	byIdentity := make(map[clientendpoint.DaemonIdentity]*cloudv1.ManagedDaemon, len(ordered))
	unique := make([]*cloudv1.ManagedDaemon, 0, len(ordered))
	for _, value := range ordered {
		identity := managedIdentity(value)
		if err := identity.Validate(true); err != nil {
			warnings = appendUniqueWarnings(warnings, fmt.Sprintf(
				"AnyTTY Cloud daemon %s has no pinned device identity; ignored", value.GetDaemon().GetDaemonId()))
			continue
		}
		if first, duplicate := byIdentity[identity]; duplicate {
			warnings = appendUniqueWarnings(warnings, fmt.Sprintf(
				"AnyTTY Cloud daemon %s repeats the pool identity of daemon %s; listed once",
				value.GetDaemon().GetDaemonId(), first.GetDaemon().GetDaemonId()))
			continue
		}
		byIdentity[identity] = value
		unique = append(unique, value)
	}
	return byIdentity, unique, warnings
}

func managedIdentity(managed *cloudv1.ManagedDaemon) clientendpoint.DaemonIdentity {
	daemon := managed.GetDaemon()
	return clientendpoint.DaemonIdentity{
		DeviceID:          strings.TrimSpace(daemon.GetDeviceId()),
		DeviceFingerprint: strings.TrimSpace(daemon.GetDeviceFingerprint()),
	}
}

// unifiedCloudEndpointID keeps a Cloud-only device addressable without ever
// shadowing a local endpoint ID. Renaming is deterministic and only happens
// when a local endpoint with the daemon ID is pinned to another identity.
func unifiedCloudEndpointID(daemonID string, identity clientendpoint.DaemonIdentity, taken map[string]bool) (string, bool) {
	base := strings.TrimSpace(daemonID)
	if base == "" {
		base = identity.DeviceID
	}
	candidate := base
	renamed := taken[candidate]
	if renamed {
		candidate = "cloud-" + base
	}
	if taken[candidate] {
		digest := sha256.Sum256([]byte(identity.DeviceID + "\x00" + identity.DeviceFingerprint))
		candidate = "cloud-" + base + "-" + hex.EncodeToString(digest[:4])
		renamed = true
	}
	for suffix := 2; taken[candidate]; suffix++ {
		candidate = fmt.Sprintf("cloud-%s-%d", base, suffix)
		renamed = true
	}
	taken[candidate] = true
	return candidate, renamed
}

func unifiedLocalDevice(ctx context.Context, target clientendpoint.Endpoint, managed *cloudv1.ManagedDaemon, cloud cloudProjection, credentials *remoteauth.CredentialStore, supported []clientendpoint.RouteKind) (UnifiedDevice, string) {
	device := UnifiedDevice{
		EndpointID:  string(target.ID),
		Label:       strings.TrimSpace(target.Label),
		Identity:    target.DaemonIdentity,
		CloudDaemon: managed,
		Quota:       cloud.Route,
	}
	if device.Label == "" {
		device.Label = string(target.ID)
	}
	if cfg, ok := configFromSharedEndpoint(target); ok {
		device.LocalConfig = &cfg
	}
	reachability, warning := unifiedEndpointReachability(ctx, target, cloud.Route, credentials, supported)
	if managed != nil || endpointHasManagedRoute(target) {
		reachability.CloudDetail = unifiedCloudDeviceDetail(managed, false, cloud.Route, cloud.Detail)
	}
	device.Reachability = reachability
	device.CloudDetail = reachability.CloudDetail
	return device, warning
}

func endpointHasManagedRoute(target clientendpoint.Endpoint) bool {
	for _, route := range target.Routes {
		if route.Kind == clientendpoint.RouteCloudQUIC {
			return true
		}
	}
	return false
}

func unifiedCloudDevice(endpointID string, managed *cloudv1.ManagedDaemon, cloud cloudProjection) UnifiedDevice {
	daemon := managed.GetDaemon()
	label := strings.TrimSpace(daemon.GetDisplayName())
	if label == "" {
		label = strings.TrimSpace(daemon.GetDaemonId())
	}
	device := UnifiedDevice{
		EndpointID:       endpointID,
		Label:            label,
		Identity:         managedIdentity(managed),
		CloudDaemon:      proto.Clone(managed).(*cloudv1.ManagedDaemon),
		NeedsAccountPair: daemon.GetState() == cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
		Quota:            cloud.Route,
	}
	reachability := unifiedCloudOnlyReachability(endpointID, managed, cloud.Route)
	reachability.CloudDetail = unifiedCloudDeviceDetail(managed, true, cloud.Route, cloud.Detail)
	device.Reachability = reachability
	device.CloudDetail = reachability.CloudDetail
	return device
}

// unifiedEndpointReachability projects one local endpoint with the shared D4b
// planner semantics. Managed routes are disabled unless the account Cloud
// route is ready and the stored credential is complete; local/LAN/SSH routes
// are evaluated independently and never inherit a Cloud quota failure.
func unifiedEndpointReachability(ctx context.Context, target clientendpoint.Endpoint, cloudState accesscontract.CloudRouteState, credentials *remoteauth.CredentialStore, supported []clientendpoint.RouteKind) (clientendpoint.EndpointReachability, string) {
	planning := target
	planning.Routes = make(map[clientendpoint.RouteID]clientendpoint.AccessRoute, len(target.Routes))
	for id, route := range target.Routes {
		planning.Routes[id] = route
	}
	cloudUsable := cloudState == accesscontract.CloudRouteReady
	availableRefs := make([]string, 0)
	seenRefs := make(map[string]bool)
	addRef := func(ref string) {
		ref = strings.TrimSpace(ref)
		if ref == "" || seenRefs[ref] {
			return
		}
		seenRefs[ref] = true
		availableRefs = append(availableRefs, ref)
	}
	for _, route := range target.RouteList() {
		if !route.Enabled {
			continue
		}
		switch route.Kind {
		case clientendpoint.RouteCloudQUIC:
			if !cloudUsable || !unifiedRouteCredentialAvailable(ctx, credentials, target.ID, route.CredentialRef, true) {
				planned := planning.Routes[route.ID]
				planned.Enabled = false
				planning.Routes[route.ID] = planned
				continue
			}
			addRef(route.CredentialRef)
		case clientendpoint.RouteDirectQUIC:
			if unifiedRouteCredentialAvailable(ctx, credentials, target.ID, route.CredentialRef, false) {
				addRef(route.CredentialRef)
			}
		case clientendpoint.RouteSSHTCP:
			if unifiedRouteCredentialAvailable(ctx, credentials, target.ID, route.CredentialRef, false) {
				addRef(route.CredentialRef)
			}
			if unifiedRouteCredentialAvailable(ctx, credentials, target.ID, route.SSHCredentialRef, false) {
				addRef(route.SSHCredentialRef)
			}
		}
	}
	availability, err := clientendpoint.EvaluateRouteAvailability(clientendpoint.RouteAvailabilityRequest{
		Endpoint: target, PlanningEndpoint: planning,
		SupportedRouteKinds: supported, AvailableCredentialRefs: availableRefs,
	})
	if err != nil {
		projection := clientendpoint.ReachabilityForEndpoint(target.ID, cloudState, nil)
		return projection, fmt.Sprintf("endpoint %s route availability: %v", target.ID, err)
	}
	return clientendpoint.ReachabilityForAvailability(target.ID, cloudState, availability), ""
}

func unifiedRouteCredentialAvailable(ctx context.Context, credentials *remoteauth.CredentialStore, endpointID clientendpoint.EndpointID, reference string, cloud bool) bool {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		// No credential requirement (bare local/direct route). Managed routes
		// always need a CloudRouteGrant, so they are handled below.
		return !cloud
	}
	if credentials == nil {
		return false
	}
	credential, err := credentials.ResolveContext(ctx, reference)
	if err != nil || credential.EndpointID != string(endpointID) || !credential.Ready() {
		return false
	}
	if cloud && len(credential.CloudRouteGrant) == 0 {
		return false
	}
	return true
}

// unifiedCloudOnlyReachability never invents a local/LAN/SSH route. Reachable
// stays false for a Cloud-only device by construction; CloudUsable expresses
// whether the independent Cloud route can carry a session.
func unifiedCloudOnlyReachability(endpointID string, managed *cloudv1.ManagedDaemon, state accesscontract.CloudRouteState) clientendpoint.EndpointReachability {
	available := state == accesscontract.CloudRouteReady && unifiedCloudDaemonConnectable(managed)
	reason := clientendpoint.RouteAvailabilityCloudUnavailable
	if available {
		reason = clientendpoint.RouteAvailabilityAvailable
	}
	return clientendpoint.ReachabilityForAvailability(clientendpoint.EndpointID(endpointID), state, []clientendpoint.RouteAvailability{{
		RouteID: "cloud", Kind: clientendpoint.RouteCloudQUIC, Available: available, Reason: reason,
	}})
}

func unifiedCloudDaemonConnectable(managed *cloudv1.ManagedDaemon) bool {
	if managed == nil || managed.GetDaemon().GetState() != cloudv1.DaemonState_DAEMON_STATE_ACTIVE {
		return false
	}
	return managed.GetRuntime().GetOnline() && managed.GetEdgeLocator() != nil
}

func unifiedCloudDeviceDetail(managed *cloudv1.ManagedDaemon, cloudOnly bool, state accesscontract.CloudRouteState, globalDetail string) string {
	if managed != nil {
		daemonState := managed.GetDaemon().GetState()
		if daemonState != cloudv1.DaemonState_DAEMON_STATE_ACTIVE {
			name := strings.ToLower(strings.TrimPrefix(daemonState.String(), "DAEMON_STATE_"))
			return fmt.Sprintf("AnyTTY Cloud route for this device is %s; automatic account pairing is unavailable.", name)
		}
		if cloudOnly && (!managed.GetRuntime().GetOnline() || managed.GetEdgeLocator() == nil) {
			return "This device is currently offline on AnyTTY Cloud; automatic account pairing is available once it reconnects."
		}
	}
	if state != accesscontract.CloudRouteReady {
		return globalDetail
	}
	return ""
}

func sortUnifiedDevices(devices []UnifiedDevice) {
	sort.SliceStable(devices, func(i, j int) bool {
		left, right := unifiedDeviceSortLabel(devices[i]), unifiedDeviceSortLabel(devices[j])
		if !strings.EqualFold(left, right) {
			return strings.ToLower(left) < strings.ToLower(right)
		}
		if left != right {
			return left < right
		}
		if devices[i].EndpointID != devices[j].EndpointID {
			return devices[i].EndpointID < devices[j].EndpointID
		}
		return devices[i].Identity.DeviceFingerprint < devices[j].Identity.DeviceFingerprint
	})
}

func unifiedDeviceSortLabel(device UnifiedDevice) string {
	if label := strings.TrimSpace(device.Label); label != "" {
		return label
	}
	return device.EndpointID
}

// appendUniqueWarnings keeps warning order stable (registry path order, then
// Cloud catalog order) while dropping empty and exact duplicate messages.
func appendUniqueWarnings(warnings []string, extra ...string) []string {
	if len(extra) == 0 {
		return warnings
	}
	seen := make(map[string]struct{}, len(warnings)+len(extra))
	for _, warning := range warnings {
		if warning = strings.TrimSpace(warning); warning != "" {
			seen[warning] = struct{}{}
		}
	}
	for _, warning := range extra {
		warning = strings.TrimSpace(warning)
		if warning == "" {
			continue
		}
		if _, duplicate := seen[warning]; duplicate {
			continue
		}
		seen[warning] = struct{}{}
		warnings = append(warnings, warning)
	}
	return warnings
}
