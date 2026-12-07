package endpoint

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	accesscontract "github.com/anytty/anytty/access/contract"
	pionadapter "github.com/anytty/anytty/access/engine/adapter/webrtc/pion"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/google/uuid"
)

// DefaultUnifiedPairingTimeout bounds one explicit on-demand pairing attempt
// (session refresh + Controller attestation + AccountOpen + local commit). It
// is never part of first paint and never blocks local/LAN/SSH routes.
const DefaultUnifiedPairingTimeout = 2 * time.Minute

var (
	// ErrUnifiedPairingUnauthenticated means the optional account session is
	// missing, expired, or rejected. It is non-fatal: local routes stay as-is.
	ErrUnifiedPairingUnauthenticated = errors.New("AnyTTY Cloud account session is unavailable")
	// ErrUnifiedPairingUnavailable means the selected daemon cannot be paired
	// right now (offline, inactive, another account, or Cloud route failure).
	// Existing local endpoints, credentials and connections are untouched.
	ErrUnifiedPairingUnavailable = errors.New("AnyTTY Cloud pairing is unavailable")
)

// PairingOptions configures one on-demand same-account pairing. The zero value
// uses the shared CLI/TUI registry, credential store and account session.
type PairingOptions struct {
	// RegistryPaths is the ordered read list used to detect an already paired
	// local endpoint (explicit TUI2_ENDPOINTS/-endpoints first, then default).
	RegistryPaths []string
	// RegistryPath is the write target for the daemon-issued endpoint. It
	// defaults to the CLI-owned default endpoints.yaml; explicit read-only
	// registries are never written.
	RegistryPath string
	// CredentialDir overrides the shared owner-only credential store.
	CredentialDir string
	// SessionPath overrides the shared account session file.
	SessionPath string
	// Timeout bounds the whole pairing attempt.
	Timeout time.Duration
	// Now is the clock seam used for session/grant expiry.
	Now func() time.Time
	// LoadSession is a test seam; nil uses account.LoadSession.
	LoadSession func(string) (account.Session, error)
	// Pair is a test seam; nil uses accountpairing.Pair. Tests replace it to
	// count calls or inject Controller/Edge fakes while keeping the shared
	// pairing semantics.
	Pair func(context.Context, accountpairing.Options) (accountpairing.Result, error)
}

func (options PairingOptions) withDefaults() PairingOptions {
	if len(options.RegistryPaths) == 0 {
		options.RegistryPaths = RegistryPathsFromEnv()
	}
	if strings.TrimSpace(options.RegistryPath) == "" {
		options.RegistryPath = SharedRegistryPath()
	}
	if strings.TrimSpace(options.CredentialDir) == "" {
		options.CredentialDir = tuiCredentialDir()
	}
	if strings.TrimSpace(options.SessionPath) == "" {
		options.SessionPath = account.DefaultSessionPath()
	}
	if options.Timeout <= 0 {
		options.Timeout = DefaultUnifiedPairingTimeout
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.LoadSession == nil {
		options.LoadSession = account.LoadSession
	}
	if options.Pair == nil {
		options.Pair = accountpairing.Pair
	}
	return options
}

// EnsureUnifiedDevicePaired performs the optional same-account first connection
// for one Cloud-only device. It is strictly on demand:
//   - NeedsAccountPair=false is a no-op;
//   - an already paired local endpoint/credential is a no-op (no attestation,
//     no Pair, no registry write);
//   - a missing session, non-active/offline/other-account daemon, Cloud quota
//     failure or transport failure returns a typed non-fatal error and leaves
//     local, LAN, SSH, credentials, pools and sockets unchanged.
//
// On success the returned device carries the daemon-committed local config so
// the caller (D3-2) can register it with endpoint.Manager.
func EnsureUnifiedDevicePaired(ctx context.Context, device UnifiedDevice, options PairingOptions) (UnifiedDevice, error) {
	if !device.NeedsAccountPair {
		return device, nil
	}
	options = options.withDefaults()
	if ctx == nil {
		ctx = context.Background()
	}
	if refreshed, ok := options.pairedDevice(ctx, device); ok {
		return refreshed, nil
	}
	session, err := options.LoadSession(options.SessionPath)
	if err != nil {
		if errors.Is(err, account.ErrSessionNotFound) {
			detail := "Not signed in to AnyTTY Cloud (optional); local, LAN, and SSH routes are unaffected."
			return device.withCloudFailure(accesscontract.CloudRouteUnauthenticated, detail),
				fmt.Errorf("%w: sign in with `anytty cloud login` to connect via AnyTTY Cloud", ErrUnifiedPairingUnauthenticated)
		}
		return device.withCloudFailure(accesscontract.CloudRouteUnauthenticated, err.Error()),
			fmt.Errorf("%w: %v", ErrUnifiedPairingUnauthenticated, err)
	}
	now := options.Now().UTC()
	if session.Expired(now) {
		detail := "AnyTTY Cloud account session expired; local, LAN, and SSH routes are unaffected."
		return device.withCloudFailure(accesscontract.CloudRouteUnauthenticated, detail),
			fmt.Errorf("%w: AnyTTY Cloud account session expired; run `anytty cloud login` when you want Cloud routes", ErrUnifiedPairingUnauthenticated)
	}
	managed := device.CloudDaemon
	if managed == nil || managed.GetDaemon() == nil {
		return device, fmt.Errorf("%w: the device has no AnyTTY Cloud daemon record", ErrUnifiedPairingUnavailable)
	}
	daemon := managed.GetDaemon()
	daemonID := strings.TrimSpace(daemon.GetDaemonId())
	if daemonID == "" {
		return device, fmt.Errorf("%w: the Cloud daemon has no daemon ID", ErrUnifiedPairingUnavailable)
	}
	if device.Identity.Empty() {
		device.Identity = managedIdentity(managed)
	}
	if err := device.Identity.Validate(true); err != nil {
		return device, fmt.Errorf("%w: device identity: %v", ErrUnifiedPairingUnavailable, err)
	}
	if identity := managedIdentity(managed); identity != device.Identity {
		return device, fmt.Errorf("%w: the Cloud identity changed; refresh the device list", ErrUnifiedPairingUnavailable)
	}
	if accountID := strings.TrimSpace(daemon.GetAccountId()); accountID != "" && accountID != strings.TrimSpace(session.Profile.AccountID) {
		return device, fmt.Errorf("%w: daemon %s belongs to another account", ErrUnifiedPairingUnavailable, daemonID)
	}
	if daemon.GetState() != cloudv1.DaemonState_DAEMON_STATE_ACTIVE {
		return device, fmt.Errorf("%w: daemon %s is %s; only active devices can be paired",
			ErrUnifiedPairingUnavailable, daemonID, strings.ToLower(strings.TrimPrefix(daemon.GetState().String(), "DAEMON_STATE_")))
	}
	if managed.GetEdgeLocator() == nil || !managed.GetRuntime().GetOnline() {
		return device, fmt.Errorf("%w: daemon %s is offline; retry after it reconnects", ErrUnifiedPairingUnavailable, daemonID)
	}

	pairCtx, cancel := context.WithTimeout(ctx, options.Timeout)
	defer cancel()
	accountClient, err := account.NewClient(session.ControllerOrigin)
	if err != nil {
		return device, fmt.Errorf("%w: %v", ErrUnifiedPairingUnavailable, err)
	}
	if session.AccessExpired(now) {
		refreshed, refreshErr := refreshUnifiedSession(pairCtx, accountClient, session, options.SessionPath, now)
		if refreshErr != nil {
			if account.IsUnauthenticated(refreshErr) {
				return device.withCloudFailure(accesscontract.CloudRouteUnauthenticated, refreshErr.Error()),
					fmt.Errorf("%w: %v", ErrUnifiedPairingUnauthenticated, refreshErr)
			}
			return device.withCloudFailure(accesscontract.CloudRouteDegraded, refreshErr.Error()),
				fmt.Errorf("%w: %v", ErrUnifiedPairingUnavailable, refreshErr)
		}
		session = refreshed
	}
	edgeClient, err := cloudclient.NewEdgeClient(cloudclient.Config{
		BootID: uuid.NewString(), SoftwareVersion: "anytty-tui",
	})
	if err != nil {
		return device, fmt.Errorf("%w: %v", ErrUnifiedPairingUnavailable, err)
	}
	result, err := options.Pair(pairCtx, accountpairing.Options{
		Account: accountClient, AccessToken: session.AccessToken, DaemonID: daemonID,
		EndpointID:   clientendpoint.EndpointID(strings.TrimSpace(device.EndpointID)),
		Label:        strings.TrimSpace(device.Label),
		Product:      cloudv1.ClientProduct_CLIENT_PRODUCT_TUI,
		Credentials:  accountpairing.NewCredentialStore(options.CredentialDir),
		RegistryPath: options.RegistryPath,
		Peers:        pionadapter.Factory{}, Cloud: edgeClient, Now: options.Now,
	})
	if err != nil {
		if errors.Is(err, accountpairing.ErrCloudRouteUnavailable) || errors.Is(err, accountpairing.ErrDaemonUnavailable) {
			state := cloudRouteStateForListError(err)
			return device.withCloudFailure(state, err.Error()),
				fmt.Errorf("%w: daemon %s: %w", ErrUnifiedPairingUnavailable, daemonID, err)
		}
		return device.withCloudFailure("", err.Error()),
			fmt.Errorf("pair AnyTTY Cloud device %s: %w", daemonID, err)
	}
	if result.Endpoint.DaemonIdentity != device.Identity {
		return device, fmt.Errorf("%w: pairing returned a different pool identity", ErrUnifiedPairingUnavailable)
	}
	return unifiedRefreshedDevice(ctx, device, result.Endpoint, accountpairing.NewCredentialStore(options.CredentialDir)), nil
}

// pairedDevice detects a complete local endpoint+credential for the same
// pinned identity. This is the idempotency anchor: a second explicit pair call
// never requests a new attestation or writes the registry again.
func (options PairingOptions) pairedDevice(ctx context.Context, device UnifiedDevice) (UnifiedDevice, bool) {
	entries, _ := loadSharedEndpointEntries(options.RegistryPaths...)
	credentials := accountpairing.NewCredentialStore(options.CredentialDir)
	var target clientendpoint.Endpoint
	found := false
	for _, entry := range entries {
		if device.EndpointID != "" && string(entry.Endpoint.ID) == device.EndpointID {
			target, found = entry.Endpoint, true
			break
		}
	}
	if !found && !device.Identity.Empty() {
		for _, entry := range entries {
			if entry.Endpoint.DaemonIdentity != device.Identity {
				continue
			}
			target, found = entry.Endpoint, true
			break
		}
	}
	if !found || device.Identity.Empty() || target.DaemonIdentity != device.Identity {
		return device, false
	}
	if !unifiedEndpointPaired(ctx, target, credentials) {
		return device, false
	}
	return unifiedRefreshedDevice(ctx, device, target, credentials), true
}

func unifiedEndpointPaired(ctx context.Context, target clientendpoint.Endpoint, credentials *remoteauth.CredentialStore) bool {
	found := false
	for _, route := range target.RouteList() {
		switch route.Kind {
		case clientendpoint.RouteDirectWebRTCTCP, clientendpoint.RouteSSHWebRTCTCP, clientendpoint.RouteManagedWebRTC:
		default:
			continue
		}
		reference := strings.TrimSpace(route.CredentialRef)
		if reference == "" {
			continue
		}
		found = true
		credential, err := credentials.ResolveContext(ctx, reference)
		if err != nil || credential.EndpointID != string(target.ID) || !credential.Ready() {
			return false
		}
	}
	return found
}

// withCloudFailure annotates the returned device with the route-level reason
// without touching local routes, credentials or the registry. An empty state
// keeps the device's previously loaded quota state.
func (device UnifiedDevice) withCloudFailure(state accesscontract.CloudRouteState, detail string) UnifiedDevice {
	if state != "" {
		device.Quota = state
	}
	if detail = strings.TrimSpace(detail); detail != "" {
		device.CloudDetail = detail
		device.Reachability.CloudDetail = detail
	}
	return device
}

func unifiedRefreshedDevice(ctx context.Context, device UnifiedDevice, target clientendpoint.Endpoint, credentials *remoteauth.CredentialStore) UnifiedDevice {
	refreshed := device
	refreshed.EndpointID = string(target.ID)
	refreshed.Identity = target.DaemonIdentity
	if label := strings.TrimSpace(target.Label); label != "" {
		refreshed.Label = label
	}
	if cfg, ok := configFromSharedEndpoint(target); ok {
		refreshed.LocalConfig = &cfg
	}
	refreshed.NeedsAccountPair = false
	if refreshed.Quota == accesscontract.CloudRouteReady {
		refreshed.CloudDetail = ""
	}
	reachability, _ := unifiedEndpointReachability(ctx, target, refreshed.Quota, credentials, DefaultRouteKinds())
	reachability.CloudDetail = refreshed.CloudDetail
	refreshed.Reachability = reachability
	return refreshed
}
