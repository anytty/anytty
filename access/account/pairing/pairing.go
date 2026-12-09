// Package accountpairing is the shared CLI/TUI orchestration for the optional
// same-account first connection. It only runs on explicit user action; it never
// gates local, LAN, SSH, pairing, or assist flows.
package accountpairing

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	cloudadapter "github.com/anytty/anytty/access/engine/adapter/cloud"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/access/transport/ticket"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrCloudRouteUnavailable means the selected daemon has no current online
	// Edge locator. Local/Direct/SSH routes and saved credentials remain intact.
	ErrCloudRouteUnavailable = errors.New("Cloud route is unavailable for this daemon")
	// ErrDaemonUnavailable means the account does not own an active daemon with
	// the requested ID. No local endpoint or credential is modified.
	ErrDaemonUnavailable = errors.New("daemon is not available in this account")
)

// ListDaemonsFunc and the other function types are test seams. Production uses
// account.Client for Controller HTTP calls and cloudadapter.BootstrapAccountPeer.
type ListDaemonsFunc func(context.Context, string) (*cloudv1.ListDaemonsResponse, error)
type RequestAttestationFunc func(context.Context, string, string, ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error)
type BootstrapFunc func(context.Context, *cloudclient.Client, cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error)
type UpdateRegistryFunc func(context.Context, string, bool, func(endpoint.Registry) (endpoint.Registry, error)) (endpoint.Registry, error)
type LoadRegistryFunc func(string) (endpoint.Registry, error)

// Options is one explicit same-account pairing attempt.
type Options struct {
	Account      *account.Client
	AccessToken  string
	DaemonID     string
	EndpointID   endpoint.EndpointID // optional
	Label        string
	Product           cloudv1.ClientProduct
	Credentials       *remoteauth.CredentialStore
	CredentialBackend CredentialBackend
	RegistryPath      string
	Cloud        *cloudclient.Client // Edge-only client
	Now          func() time.Time
	ListDaemons  ListDaemonsFunc
	// RequestAttestation defaults to Account.RequestAccountDeviceAttestation.
	RequestAttestation RequestAttestationFunc
	// Bootstrap defaults to cloudadapter.BootstrapAccountPeer.
	Bootstrap BootstrapFunc
	// LoadRegistry defaults to endpoint.Load and is only used for the
	// lock-free planning phase. The final commit still re-reads and revalidates
	// inside UpdateRegistry.
	LoadRegistry   LoadRegistryFunc
	UpdateRegistry UpdateRegistryFunc
}

// Result is the endpoint and credential committed by one Pair call.
type Result struct {
	DaemonID      string
	Endpoint      endpoint.Endpoint
	Credential    remoteauth.ClientAccessCredential
	AlreadySynced bool
}

// NewCredentialStore lets CLI/TUI callers construct the shared secure
// credential store without importing remoteauth themselves.
func NewCredentialStore(dir string) *remoteauth.CredentialStore {
	return remoteauth.NewCredentialStore(dir)
}

// Pair performs (or recovers) one same-account first connection.
//
// The credential is written before the endpoint registry. If the registry
// commit fails after the credential write, a later Pair call observes the
// complete credential, skips the network AccountOpen, and only repairs the
// registry. If the credential write fails, the registry is not committed.
func Pair(ctx context.Context, options Options) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	daemonID := strings.TrimSpace(options.DaemonID)
	if daemonID == "" {
		return Result{}, errors.New("Cloud connect requires a daemon ID")
	}
	credentials := resolveCredentialBackend(options.CredentialBackend, options.Credentials)
	if credentials == nil {
		return Result{}, errors.New("Cloud connect requires a client credential store")
	}
	if options.Product < cloudv1.ClientProduct_CLIENT_PRODUCT_TUI || options.Product > cloudv1.ClientProduct_CLIENT_PRODUCT_DESKTOP_GUI {
		return Result{}, errors.New("Cloud connect requires an official client product")
	}
	listDaemons := options.ListDaemons
	if listDaemons == nil {
		if options.Account == nil {
			return Result{}, errors.New("Cloud connect requires an account client")
		}
		listDaemons = options.Account.ListDaemons
	}
	requestAttestation := options.RequestAttestation
	if requestAttestation == nil {
		if options.Account == nil {
			return Result{}, errors.New("Cloud connect requires an account client")
		}
		requestAttestation = options.Account.RequestAccountDeviceAttestation
	}
	bootstrap := options.Bootstrap
	if bootstrap == nil {
		bootstrap = cloudadapter.BootstrapAccountPeer
	}
	loadRegistry := options.LoadRegistry
	if loadRegistry == nil {
		loadRegistry = endpoint.Load
	}
	updateRegistry := options.UpdateRegistry
	if updateRegistry == nil {
		updateRegistry = endpoint.UpdateContext
	}
	requestedID := endpoint.EndpointID(strings.TrimSpace(string(options.EndpointID)))
	response, err := listDaemons(ctx, strings.TrimSpace(options.AccessToken))
	if err != nil {
		return Result{}, fmt.Errorf("list Cloud daemons: %w", err)
	}
	managed := findManagedDaemon(response.GetDaemons(), daemonID)
	if managed == nil || managed.GetDaemon() == nil {
		return Result{}, fmt.Errorf("%w: daemon %q was not found", ErrDaemonUnavailable, daemonID)
	}
	daemon := managed.GetDaemon()
	if daemon.GetState() != cloudv1.DaemonState_DAEMON_STATE_ACTIVE {
		return Result{}, fmt.Errorf("%w: daemon %q is %s", ErrDaemonUnavailable, daemonID, daemon.GetState().String())
	}
	identity := endpoint.DaemonIdentity{DeviceID: strings.TrimSpace(daemon.GetDeviceId()), DeviceFingerprint: strings.TrimSpace(daemon.GetDeviceFingerprint())}
	if err := identity.Validate(true); err != nil {
		return Result{}, fmt.Errorf("Cloud daemon identity: %w", err)
	}
	label := strings.TrimSpace(options.Label)
	if label == "" {
		label = strings.TrimSpace(daemon.GetDisplayName())
	}
	if label == "" {
		label = daemonID
	}

	// Planning phase: read the registry without its exclusive transaction
	// lock, resolve the local endpoint/credential, then perform Controller
	// attestation and AccountOpen outside endpoints.yaml locking.
	planned, err := loadPairRegistry(options.RegistryPath, loadRegistry)
	if err != nil {
		return Result{}, err
	}
	planned, err = planned.Normalize()
	if err != nil {
		return Result{}, err
	}
	actualID, _, _, err := resolveEndpointID(planned, requestedID, daemonID, identity)
	if err != nil {
		return Result{}, err
	}
	grantRef := accountGrantRef(actualID, identity.DeviceID)
	credential, err := credentials.LoadOrCreateIdentity(ctx, grantRef, string(actualID))
	if err != nil {
		return Result{}, err
	}
	alreadySynced := true
	if !accountCredentialComplete(credential, identity, daemonID, now().UTC()) {
		alreadySynced = false
		credential, err = accountOpen(ctx, options, credentials, managed, identity, actualID, daemonID, grantRef, credential, requestAttestation, bootstrap, now)
		if err != nil {
			return Result{}, err
		}
	}
	// Validate the route projection and credential before taking the final
	// registry transaction; the credential write above is the crash-recovery
	// anchor and a retry reuses it.
	if _, err := accountRoutesWithRef(credential, identity, daemonID, grantRef); err != nil {
		return Result{}, err
	}

	var result Result
	_, err = updateRegistry(ctx, options.RegistryPath, true, func(registry endpoint.Registry) (endpoint.Registry, error) {
		normalized, normalizeErr := registry.Normalize()
		if normalizeErr != nil {
			return endpoint.Registry{}, normalizeErr
		}
		// Revalidate identity pinning and the resolved endpoint under the real
		// transaction. A concurrent writer must produce a deterministic
		// conflict instead of a silent second endpoint for the same identity.
		finalID, targetExists, target, resolveErr := resolveEndpointID(normalized, requestedID, daemonID, identity)
		if resolveErr != nil {
			return endpoint.Registry{}, resolveErr
		}
		if finalID != actualID {
			return endpoint.Registry{}, fmt.Errorf("account pairing endpoint %q changed to %q while Cloud setup was in progress; retry", actualID, finalID)
		}
		current, resolveCredentialErr := credentials.Resolve(ctx, grantRef, string(actualID))
		if resolveCredentialErr != nil {
			return endpoint.Registry{}, fmt.Errorf("account credential %q is unavailable: %w", grantRef, resolveCredentialErr)
		}
		if !accountCredentialComplete(current, identity, daemonID, now().UTC()) {
			return endpoint.Registry{}, fmt.Errorf("account credential %q is incomplete; retry", grantRef)
		}
		routes, routeErr := accountRoutesWithRef(current, identity, daemonID, grantRef)
		if routeErr != nil {
			return endpoint.Registry{}, routeErr
		}
		candidate := endpoint.EndpointCandidate{Source: endpoint.SourceCloud, Identity: identity, SuggestedLabel: label, Routes: routes}
		input := endpoint.EndpointAssemblerInput{Registry: normalized, Candidates: []endpoint.EndpointCandidate{candidate}}
		if targetExists && target.DaemonIdentity.Empty() {
			input.ConfirmedIdentityBindings = []endpoint.ConfirmedIdentityBinding{{EndpointID: actualID, Identity: identity}}
		}
		assembled, assembleErr := endpoint.AssembleEndpoints(input)
		if assembleErr != nil {
			return endpoint.Registry{}, assembleErr
		}
		resolvedID := assembled.ResolvedEndpointIDs[0]
		if resolvedID != actualID {
			if targetExists {
				return endpoint.Registry{}, fmt.Errorf("account identity resolved to endpoint %q instead of %q", resolvedID, actualID)
			}
			if _, exists := assembled.Registry.Endpoints[actualID]; exists {
				return endpoint.Registry{}, fmt.Errorf("endpoint %q already exists", actualID)
			}
			merged := assembled.Registry.Endpoints[resolvedID]
			delete(assembled.Registry.Endpoints, resolvedID)
			merged.ID = actualID
			assembled.Registry.Endpoints[actualID] = merged
			if assembled.Registry.Default == resolvedID {
				assembled.Registry.Default = actualID
			}
			normalized, normalizeErr = assembled.Registry.Normalize()
			if normalizeErr != nil {
				return endpoint.Registry{}, normalizeErr
			}
			assembled.Registry = normalized
		}
		final := assembled.Registry.Endpoints[actualID]
		if !accountEndpointReady(final) {
			return endpoint.Registry{}, fmt.Errorf("endpoint %q has no usable account route", actualID)
		}
		result = Result{DaemonID: daemonID, Endpoint: final, Credential: current, AlreadySynced: alreadySynced}
		return assembled.Registry, nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func loadPairRegistry(path string, load LoadRegistryFunc) (endpoint.Registry, error) {
	registry, err := load(path)
	if err == nil {
		return registry, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		// Pair is a create-if-missing entrypoint. UpdateContext treats an
		// explicit missing path the same way; mirror it for the planning read.
		return endpoint.Registry{Version: endpoint.RegistryVersion, Endpoints: map[endpoint.EndpointID]endpoint.Endpoint{}}, nil
	}
	return endpoint.Registry{}, err
}

func findManagedDaemon(values []*cloudv1.ManagedDaemon, daemonID string) *cloudv1.ManagedDaemon {
	for _, value := range values {
		if value != nil && value.GetDaemon() != nil && value.GetDaemon().GetDaemonId() == daemonID {
			return value
		}
	}
	return nil
}

func resolveEndpointID(registry endpoint.Registry, requested endpoint.EndpointID, daemonID string, identity endpoint.DaemonIdentity) (endpoint.EndpointID, bool, endpoint.Endpoint, error) {
	if requested != "" {
		if target, exists := registry.Endpoints[requested]; exists {
			if !target.DaemonIdentity.Empty() && target.DaemonIdentity != identity {
				return "", false, endpoint.Endpoint{}, fmt.Errorf("endpoint %q is pinned to a different pool identity", requested)
			}
			if target.DaemonIdentity.Empty() {
				for _, other := range registry.List() {
					if other.ID != requested && other.DaemonIdentity == identity {
						return "", false, endpoint.Endpoint{}, fmt.Errorf("pool identity is already pinned to endpoint %q", other.ID)
					}
				}
			}
			return requested, true, target, nil
		}
		for _, other := range registry.List() {
			if other.DaemonIdentity == identity {
				return "", false, endpoint.Endpoint{}, fmt.Errorf("pool identity is already pinned to endpoint %q; endpoint %q cannot override it", other.ID, requested)
			}
		}
		return requested, false, endpoint.Endpoint{}, nil
	}
	for _, other := range registry.List() {
		if other.DaemonIdentity == identity {
			return other.ID, true, other, nil
		}
	}
	defaultID := endpoint.EndpointID(daemonID)
	if target, exists := registry.Endpoints[defaultID]; exists {
		if !target.DaemonIdentity.Empty() {
			return "", false, endpoint.Endpoint{}, fmt.Errorf("endpoint %q is pinned to a different pool identity", defaultID)
		}
		return defaultID, true, target, nil
	}
	return defaultID, false, endpoint.Endpoint{}, nil
}

func accountCredentialComplete(credential remoteauth.ClientAccessCredential, identity endpoint.DaemonIdentity, daemonID string, now time.Time) bool {
	if !credential.Ready() || len(credential.AccountRoute) == 0 {
		return false
	}
	if (len(credential.CloudRouteGrant) == 0) != (len(credential.CloudEdgeLocator) == 0) {
		return false
	}
	if _, err := remoteauth.Verify(credential.CapabilityGrant, identity.DeviceFingerprint, now, nil); err != nil {
		return false
	}
	if len(credential.CloudRouteGrant) != 0 && !storedCloudRouteGrantValid(credential, identity, daemonID, now) {
		return false
	}
	return true
}

func storedCloudRouteGrantValid(credential remoteauth.ClientAccessCredential, identity endpoint.DaemonIdentity, daemonID string, now time.Time) bool {
	projection := &remoteauthpb.AccountRouteProjection{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(credential.AccountRoute, projection); err != nil {
		return false
	}
	devicePublicKey := ed25519.PublicKey(projection.GetIdentity().GetDevicePublicKey())
	if len(devicePublicKey) != ed25519.PublicKeySize || remoteauth.Fingerprint(devicePublicKey) != identity.DeviceFingerprint {
		return false
	}
	envelope := &cloudv1.SignedEnvelope{}
	if err := proto.Unmarshal(credential.CloudRouteGrant, envelope); err != nil {
		return false
	}
	claims, err := ticket.VerifyCloudRouteGrant(envelope, devicePublicKey, daemonID, now)
	return err == nil && bytes.Equal(claims.GetClientPublicKey(), credential.Identity.PublicKey)
}

func accountOpen(
	ctx context.Context,
	options Options,
	credentials CredentialBackend,
	managed *cloudv1.ManagedDaemon,
	identity endpoint.DaemonIdentity,
	actualID endpoint.EndpointID,
	daemonID, grantRef string,
	credential remoteauth.ClientAccessCredential,
	requestAttestation RequestAttestationFunc,
	bootstrap BootstrapFunc,
	now func() time.Time,
) (remoteauth.ClientAccessCredential, error) {
	if options.Cloud == nil {
		return remoteauth.ClientAccessCredential{}, errors.New("Cloud connect requires an Edge-only Cloud client")
	}
	locator := managed.GetEdgeLocator()
	runtimeProjection := managed.GetRuntime()
	if locator == nil || runtimeProjection == nil || !runtimeProjection.GetOnline() {
		return remoteauth.ClientAccessCredential{}, fmt.Errorf("%w: daemon %q is offline or has no current Edge locator", ErrCloudRouteUnavailable, daemonID)
	}
	attestation, err := requestAttestation(ctx, strings.TrimSpace(options.AccessToken), daemonID, credential.Identity.PublicKey)
	if err != nil {
		return remoteauth.ClientAccessCredential{}, fmt.Errorf("request account device attestation: %w", err)
	}
	if err := validateAccountAttestation(attestation, daemonID, managed.GetDaemon().GetAccountId(), credential.Identity.PublicKey, now().UTC()); err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	signer, err := credentials.Signer(ctx, grantRef, credential.Identity)
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	route := endpoint.AccessRoute{
		ID: "cloud", Kind: endpoint.RouteCloudQUIC, Enabled: true, Source: endpoint.SourceCloud, PolicySource: endpoint.SourceCloud,
		TargetDeviceID: identity.DeviceID, RelayMode: endpoint.RelayAuto, RelayTransport: endpoint.RelayTransportTCP,
	}
	result, err := bootstrap(ctx, options.Cloud, cloudadapter.AccountBootstrapRequest{
		EndpointID: actualID, DaemonIdentity: identity, Route: route,
		Locator: locator, Attestation: attestation, AttestationProduct: options.Product,
		Identity: credential.Identity, Signer: signer, ClientLabel: accountClientLabel(options),
	})
	if err != nil {
		return remoteauth.ClientAccessCredential{}, fmt.Errorf("account bootstrap: %w", err)
	}
	if err := verifyAccountResult(result, identity, daemonID, options.Product, credential.Identity.PublicKey, now().UTC()); err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	var accountRoute []byte
	if result.AccountRoute != nil {
		projectedIdentity, projectedRoutes, projectionErr := endpoint.AccountRoutesFromProjection(result.AccountRoute)
		if projectionErr != nil {
			return remoteauth.ClientAccessCredential{}, projectionErr
		}
		if projectedIdentity != identity {
			return remoteauth.ClientAccessCredential{}, errors.New("account route projection belongs to another daemon")
		}
		if len(projectedRoutes) == 0 && len(result.CloudRouteGrant) == 0 {
			return remoteauth.ClientAccessCredential{}, errors.New("account bootstrap returned no usable route")
		}
		accountRoute, err = (proto.MarshalOptions{Deterministic: true}).Marshal(result.AccountRoute)
		if err != nil {
			return remoteauth.ClientAccessCredential{}, fmt.Errorf("encode account route projection: %w", err)
		}
	}
	if len(accountRoute) == 0 && len(result.CloudRouteGrant) == 0 {
		return remoteauth.ClientAccessCredential{}, errors.New("account bootstrap returned no usable route")
	}
	bound, err := credentials.BindAccountGrant(ctx, grantRef, string(actualID), result.Grant, identity.DeviceFingerprint,
		result.CloudRouteGrant, result.CloudEdgeLocator, accountRoute, now().UTC())
	if err != nil {
		return remoteauth.ClientAccessCredential{}, fmt.Errorf("persist account credential: %w", err)
	}
	return bound, nil
}

func validateAccountAttestation(attestation *cloudv1.AccountDeviceAttestation, daemonID, accountID string, clientPublicKey ed25519.PublicKey, now time.Time) error {
	if attestation == nil || attestation.GetDaemonId() != daemonID || attestation.GetAccountId() != strings.TrimSpace(accountID) ||
		!bytes.Equal(attestation.GetClientPublicKey(), clientPublicKey) || strings.TrimSpace(attestation.GetKeyId()) == "" {
		return errors.New("account device attestation does not match this daemon, account, and client key")
	}
	if attestation.GetIssuedAt() == nil || attestation.GetIssuedAt().CheckValid() != nil || attestation.GetExpiresAt() == nil || attestation.GetExpiresAt().CheckValid() != nil {
		return errors.New("account device attestation timestamps are invalid")
	}
	lifetime := attestation.GetExpiresAt().AsTime().Sub(attestation.GetIssuedAt().AsTime())
	if lifetime <= 0 || lifetime > 5*time.Minute+remoteauth.ClockSkewTolerance || !attestation.GetExpiresAt().AsTime().After(now.Add(-remoteauth.ClockSkewTolerance)) {
		return errors.New("account device attestation is expired or outside its 5 minute lifetime")
	}
	return nil
}

func verifyAccountResult(result remoteauth.ClientAccountResult, identity endpoint.DaemonIdentity, daemonID string, product cloudv1.ClientProduct, clientPublicKey ed25519.PublicKey, now time.Time) error {
	if result.Grant == "" || result.Policy.Mode != remoteauth.GrantModePersistent || result.Policy.Origin != remoteauth.GrantOriginAccountAttested {
		return errors.New("account bootstrap did not return a persistent account-attested grant")
	}
	if len(result.DevicePublicKey) != ed25519.PublicKeySize || remoteauth.Fingerprint(result.DevicePublicKey) != identity.DeviceFingerprint {
		return errors.New("account bootstrap DeviceHello key does not match the daemon identity")
	}
	if (len(result.CloudRouteGrant) == 0) != (len(result.CloudEdgeLocator) == 0) {
		return errors.New("account bootstrap Cloud route material is incomplete")
	}
	if len(result.CloudRouteGrant) == 0 && result.AccountRoute != nil {
		for _, route := range result.AccountRoute.GetRoutes() {
			if route.GetCloudQuic() != nil {
				return errors.New("account bootstrap advertised a managed route without Cloud material")
			}
		}
	}
	if len(result.CloudRouteGrant) != 0 {
		envelope := &cloudv1.SignedEnvelope{}
		if err := proto.Unmarshal(result.CloudRouteGrant, envelope); err != nil {
			return fmt.Errorf("decode account CloudRouteGrant: %w", err)
		}
		claims, err := ticket.VerifyCloudRouteGrant(envelope, ed25519.PublicKey(result.DevicePublicKey), daemonID, now)
		if err != nil {
			return fmt.Errorf("verify account CloudRouteGrant: %w", err)
		}
		if !bytes.Equal(claims.GetClientPublicKey(), clientPublicKey) {
			return errors.New("account CloudRouteGrant targets another client key")
		}
		if claims.GetProduct() != product && claims.GetProduct() != cloudv1.ClientProduct_CLIENT_PRODUCT_UNSPECIFIED {
			return fmt.Errorf("account CloudRouteGrant product %s does not match %s", claims.GetProduct(), product)
		}
		if _, err := cloudclient.DecodeEdgeLocator(result.CloudEdgeLocator); err != nil {
			return fmt.Errorf("account Cloud Edge locator: %w", err)
		}
	}
	return nil
}

func accountRoutes(credential remoteauth.ClientAccessCredential, identity endpoint.DaemonIdentity, daemonID string) ([]endpoint.AccessRoute, error) {
	if len(credential.AccountRoute) != 0 {
		projection := &remoteauthpb.AccountRouteProjection{}
		if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(credential.AccountRoute, projection); err != nil {
			return nil, fmt.Errorf("decode stored account route projection: %w", err)
		}
		projectedIdentity, routes, err := endpoint.AccountRoutesFromProjection(projection)
		if err != nil {
			return nil, err
		}
		if projectedIdentity != identity {
			return nil, errors.New("stored account route projection belongs to another daemon")
		}
		if len(routes) != 0 {
			return routes, nil
		}
	}
	if len(credential.CloudRouteGrant) == 0 {
		return nil, errors.New("account credential has no route material")
	}
	return []endpoint.AccessRoute{{
		ID: "cloud", Kind: endpoint.RouteCloudQUIC, Enabled: true, Source: endpoint.SourceCloud, PolicySource: endpoint.SourceCloud,
		TargetDeviceID: identity.DeviceID, AccountProfileRef: "default", RelayMode: endpoint.RelayAuto, RelayTransport: endpoint.RelayTransportTCP,
	}}, nil
}

func accountRoutesWithRef(credential remoteauth.ClientAccessCredential, identity endpoint.DaemonIdentity, daemonID, grantRef string) ([]endpoint.AccessRoute, error) {
	routes, err := accountRoutes(credential, identity, daemonID)
	if err != nil {
		return nil, err
	}
	for index := range routes {
		switch routes[index].Kind {
		case endpoint.RouteDirectQUIC, endpoint.RouteSSHTCP:
			routes[index].CredentialRef = grantRef
		case endpoint.RouteCloudQUIC:
			routes[index].CredentialRef = grantRef
			if strings.TrimSpace(routes[index].AccountProfileRef) == "" {
				routes[index].AccountProfileRef = "default"
			}
		default:
			return nil, fmt.Errorf("account route projection contains unsupported route kind %q", routes[index].Kind)
		}
	}
	return routes, nil
}

func accountEndpointReady(value endpoint.Endpoint) bool {
	for _, route := range value.Routes {
		switch route.Kind {
		case endpoint.RouteDirectQUIC, endpoint.RouteSSHTCP, endpoint.RouteCloudQUIC:
			if strings.TrimSpace(route.CredentialRef) != "" {
				return true
			}
		}
	}
	return false
}

func accountGrantRef(endpointID endpoint.EndpointID, deviceID string) string {
	digest := sha256.Sum256([]byte(string(endpointID) + "\x00" + strings.TrimSpace(deviceID)))
	return "account-" + hex.EncodeToString(digest[:12])
}

func accountClientLabel(options Options) string {
	if label := strings.TrimSpace(options.Label); label != "" {
		return label
	}
	return "anytty-cli"
}
