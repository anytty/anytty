// Package cloud 把 AnyTTY Cloud 发现/信令组装成与 Direct/SSH 相同的 Go-owned ReadyPeerSession。
// Endpoint planning 和 generation 属于 client/runtime；Controller/Edge 结果不能替代最终 QUIC remote auth。
package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	peeradapter "github.com/anytty/anytty/access/engine/adapter/peer"
	protocoladapter "github.com/anytty/anytty/access/engine/adapter/protocol"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/connecttrace"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const defaultClientName = "anytty-go-cloud"

const cloudLocatorStoreTimeout = 2 * time.Second
const cloudSessionReleaseTimeout = 2 * time.Second

// Dialer 是 Cloud managed Route 的 Go-owned QUIC connector（quic-punch-v1 + quic-relay-v1）。
type Dialer struct {
	Cloud         *cloudclient.Client
	Authorization peeradapter.Authorizer
	Product       cloudv1.ClientProduct
	ClientName    string
	Phase         func(clientruntime.EndpointPhase)
}

// Connect gives the cached Edge locator a short head start, then refreshes through Controller
// when the cached route is unavailable.
func (dialer *Dialer) Connect(ctx context.Context, request clientruntime.AttemptRequest) (result clientruntime.ReadyPeerSession, resultErr error) {
	ctx, trace := connecttrace.Start(ctx, "cloud_route")
	defer func() { trace.End(resultErr) }()
	startedAt := time.Now()
	lastAt := startedAt
	var timingMu sync.Mutex
	reportTiming := func(phase string) {
		timingMu.Lock()
		defer timingMu.Unlock()
		now := time.Now()
		log.Printf("anytty cloud connect generation=%d stage=%s stage_ms=%d total_ms=%d", request.Stamp().Generation, phase, now.Sub(lastAt).Milliseconds(), now.Sub(startedAt).Milliseconds())
		trace.Mark(phase)
		lastAt = now
	}
	if dialer == nil || dialer.Cloud == nil || dialer.Authorization == nil || dialer.Product == cloudv1.ClientProduct_CLIENT_PRODUCT_UNSPECIFIED {
		return nil, errors.New("Cloud connector dependencies are incomplete")
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	if request.Route().Kind != endpoint.RouteCloudQUIC {
		return nil, fmt.Errorf("route %q is not managed Cloud route", request.Route().ID)
	}
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseAuthorizing, clientruntime.EndpointStageAuthorizationPreparing)
	prepared, err := dialer.Authorization.Prepare(ctx, request)
	if err != nil {
		return nil, reportCloudFailure(request.Stamp().Generation, cloudFailureAuthorization, err)
	}
	reportTiming("authorization_prepared")
	signaling, ok := prepared.(peeradapter.PreparedSignalingAuthorization)
	if !ok || len(signaling.CloudRouteGrant()) == 0 {
		return nil, errors.New("Cloud route credential is missing its signed discovery grant")
	}
	cbAuth, ok := prepared.(peeradapter.PreparedChannelBindingAuthorization)
	if !ok {
		return nil, reportCloudFailure(request.Stamp().Generation, cloudFailureDataChannelAuth, errors.New("Cloud authorizer does not support channel-binding authentication"))
	}
	dialer.report(clientruntime.EndpointPhaseSignaling)
	clientName := strings.TrimSpace(dialer.ClientName)
	if clientName == "" {
		clientName = defaultClientName
	}
	verify := func(attemptCtx context.Context, opened *openedCloudPeer) error {
		handshakeTransport, err := opened.handshakeTransport()
		if err != nil {
			return reportCloudFailure(request.Stamp().Generation, cloudFailurePeerFingerprint, err)
		}
		dialer.report(clientruntime.EndpointPhaseAuthorizing)
		clientruntime.ReportEndpointProgress(attemptCtx, clientruntime.EndpointPhaseAuthorizing, clientruntime.EndpointStageTransportAuthorizing)
		binding, err := remoteauth.ChannelBindingFromTransport(opened.TransportBinding())
		if err != nil {
			return reportCloudFailure(request.Stamp().Generation, cloudFailurePeerFingerprint, err)
		}
		if _, err := cbAuth.AuthenticateWithBinding(attemptCtx, handshakeTransport, binding); err != nil {
			return reportCloudFailure(request.Stamp().Generation, cloudFailureDataChannelAuth, fmt.Errorf("authenticate Cloud QUIC session: %w", err))
		}
		reportTiming("quic_authenticated")
		clientruntime.ReportEndpointProgress(attemptCtx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageProtocolOpening)
		opened.protocolClient, err = internalprotocol.NewSessionClient(opened.session, opened.control)
		if err != nil {
			return reportCloudFailure(request.Stamp().Generation, cloudFailureProtocolHello, err)
		}
		if err := opened.protocolClient.Hello(attemptCtx, internalprotocol.Hello{Version: wire.Version, Client: clientName, Capabilities: []string{internalprotocol.ScreenCompressionCapability, internalprotocol.ScreenZstdCapability}}); err != nil {
			return reportCloudFailure(request.Stamp().Generation, cloudFailureProtocolHello, fmt.Errorf("Cloud protocol Hello: %w", err))
		}
		reportTiming("protocol_ready")
		return nil
	}
	resolved, cachedErr := cloudclient.NewCachedCapabilityRoute(signaling.CloudEdgeLocator(), signaling.CloudRouteGrant())
	if cachedErr != nil {
		resolved = nil
	}
	var backupRoutes []*cloudclient.RouteResolution
	if provider, ok := prepared.(backupCloudEdgeLocatorProvider); ok {
		backupRoutes = buildBackupCloudRoutes(resolved, provider.BackupCloudEdgeLocators(), signaling.CloudRouteGrant())
	}
	opened, source, selectedResolution, err := dialCloudRouteWithBackups(
		ctx,
		resolved,
		backupRoutes,
		func(ctx context.Context) (*cloudclient.RouteResolution, error) {
			clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseResolving, clientruntime.EndpointStageCloudDiscovering)
			fresh, resolveErr := dialer.Cloud.Resolve(ctx, signaling.CloudRouteGrant(), signaling)
			if resolveErr == nil {
				reportTiming("controller_resolved")
				if !sameCloudRoute(resolved, fresh) {
					locator, encodeErr := cloudclient.EncodeEdgeLocator(fresh.Locator())
					if encodeErr != nil {
						return nil, fmt.Errorf("encode authenticated Cloud Edge locator: %w", encodeErr)
					}
					storeCloudEdgeLocatorAsync(ctx, request.Stamp().Generation, signaling, locator, "controller_resolve")
				}
			}
			return fresh, resolveErr
		},
		func(ctx context.Context, route *cloudclient.RouteResolution, source cloudRouteSource) (*openedCloudPeer, error) {
			if source == cloudRouteSourceCached || source == cloudRouteSourceBackup {
				clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseResolving, clientruntime.EndpointStageCloudCachedEdge)
			} else {
				clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseResolving, clientruntime.EndpointStageCloudDiscovering)
			}
			return openResolvedCloudPeer(ctx, request, dialer.Cloud, route, signaling.ClientIdentity(), signaling, dialer.Product, dialer.report, verify)
		},
		func(source cloudRouteSource, route *cloudclient.RouteResolution, routeErr error) {
			reportTiming(string(source) + "_edge_failed")
			log.Printf("anytty cloud connect generation=%d route_source=%s route_refresh=%t error_type=%T", request.Stamp().Generation, source, shouldRefreshCloudRoute(routeErr), routeErr)
		},
	)
	if err != nil {
		failureStage := cloudFailureEdgeExchange
		if source == cloudRouteSourceController && selectedResolution == nil {
			failureStage = cloudFailureController
		}
		return nil, reportCloudFailure(request.Stamp().Generation, failureStage, cloudConnectionError(err))
	}
	if source == cloudRouteSourceBackup && selectedResolution != nil {
		promoteBackupCloudEdgeLocator(ctx, request.Stamp().Generation, signaling, selectedResolution)
	}
	protocolClient := opened.protocolClient
	application, err := protocoladapter.NewApplicationClientWithObservedPath(protocolClient, request.Stamp(), string(opened.ObservedPath()))
	if err != nil {
		_ = protocolClient.Close()
		_ = opened.Close()
		return nil, err
	}
	if err := application.MarkReady(clientruntime.ReadyPeerSessionEvidence{
		Identity: request.DaemonIdentity(), IdentityVerified: true, AuthorizationVerified: true, ProtocolVersion: wire.Version,
		SessionCapabilities: protocoladapter.SessionCapabilities(opened.session),
	}); err != nil {
		_ = application.Close()
		_ = opened.Close()
		return nil, err
	}
	dialer.report(clientruntime.EndpointPhaseReady)
	signalSession, transportSession := opened.Release()
	session := newSession(application, signalSession, transportSession)
	return session, nil
}

type cloudEdgeLocatorStore interface {
	StoreCloudEdgeLocator(context.Context, []byte) error
}

// backupCloudEdgeLocatorProvider is an optional extension implemented by real
// credential authorizers that expose cached backup Edge locators for
// Controller-outage failover.
type backupCloudEdgeLocatorProvider interface {
	BackupCloudEdgeLocators() [][]byte
}

const maxBackupCloudEdgeRoutes = 8

func buildBackupCloudRoutes(primary *cloudclient.RouteResolution, rawLocators [][]byte, routeGrant []byte) []*cloudclient.RouteResolution {
	if len(rawLocators) == 0 || len(routeGrant) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(rawLocators)+1)
	if primary != nil && primary.Locator() != nil {
		if edgeID := strings.TrimSpace(primary.Locator().GetEdgeId()); edgeID != "" {
			seen[edgeID] = struct{}{}
		}
	}
	routes := make([]*cloudclient.RouteResolution, 0, min(len(rawLocators), maxBackupCloudEdgeRoutes))
	for _, raw := range rawLocators {
		if len(raw) == 0 {
			continue
		}
		route, err := cloudclient.NewCachedCapabilityRoute(raw, routeGrant)
		if err != nil || route == nil || route.Locator() == nil {
			continue
		}
		edgeID := strings.TrimSpace(route.Locator().GetEdgeId())
		if edgeID != "" {
			if _, duplicate := seen[edgeID]; duplicate {
				continue
			}
			seen[edgeID] = struct{}{}
		}
		routes = append(routes, route)
		if len(routes) >= maxBackupCloudEdgeRoutes {
			break
		}
	}
	if len(routes) == 0 {
		return nil
	}
	return routes
}

func promoteBackupCloudEdgeLocator(ctx context.Context, generation clientruntime.SessionGeneration, store cloudEdgeLocatorStore, selected *cloudclient.RouteResolution) {
	if selected == nil || selected.Locator() == nil {
		return
	}
	locator, err := cloudclient.EncodeEdgeLocator(selected.Locator())
	if err != nil {
		log.Printf("anytty cloud connect generation=%d stage=backup_locator_encode_failed error_type=%T", generation, err)
		return
	}
	storeCloudEdgeLocatorAsync(ctx, generation, store, locator, "backup_failover")
}

func storeCloudEdgeLocatorAsync(ctx context.Context, generation clientruntime.SessionGeneration, store cloudEdgeLocatorStore, locator []byte, reason string) {
	if ctx == nil || store == nil || len(locator) == 0 {
		return
	}
	go func(locator []byte) {
		storeContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), cloudLocatorStoreTimeout)
		defer cancel()
		if err := store.StoreCloudEdgeLocator(storeContext, locator); err != nil {
			log.Printf("anytty cloud connect generation=%d stage=locator_store_failed reason=%s error_type=%T", generation, reason, err)
			return
		}
		log.Printf("anytty cloud connect generation=%d stage=locator_stored reason=%s", generation, reason)
	}(append([]byte(nil), locator...))
}

type cloudRouteSource string

const (
	cloudRouteSourceCached     cloudRouteSource = "cached"
	cloudRouteSourceController cloudRouteSource = "controller"
	cloudRouteSourceBackup     cloudRouteSource = "backup"
)

// backupEdgeAttemptTimeout caps each backup Edge failover attempt so one blackholed
// backup Edge does not consume the entire connection budget.
var backupEdgeAttemptTimeout = 4 * time.Second

// dialCloudRoute queries Controller only when the cached locator is absent or
// fails with a refreshable error. A slow but viable cached route is not a reason
// to contact Controller. Authentication/lifecycle rejection remains terminal.
func dialCloudRoute(
	ctx context.Context,
	cached *cloudclient.RouteResolution,
	resolve func(context.Context) (*cloudclient.RouteResolution, error),
	open func(context.Context, *cloudclient.RouteResolution, cloudRouteSource) (*openedCloudPeer, error),
	onFailure func(cloudRouteSource, *cloudclient.RouteResolution, error),
) (*openedCloudPeer, cloudRouteSource, *cloudclient.RouteResolution, error) {
	return dialCloudRouteWithBackups(ctx, cached, nil, resolve, open, onFailure)
}

// dialCloudRouteWithBackups tries the primary cached Edge first, refreshes via
// Controller on refreshable failure, and if Controller is also unreachable
// (strict outage allowlist) falls back to cached backup Edge locators with a
// bounded per-Edge timeout without bypassing authentication or lifecycle rejections.
func dialCloudRouteWithBackups(
	ctx context.Context,
	cached *cloudclient.RouteResolution,
	backups []*cloudclient.RouteResolution,
	resolve func(context.Context) (*cloudclient.RouteResolution, error),
	open func(context.Context, *cloudclient.RouteResolution, cloudRouteSource) (*openedCloudPeer, error),
	onFailure func(cloudRouteSource, *cloudclient.RouteResolution, error),
) (*openedCloudPeer, cloudRouteSource, *cloudclient.RouteResolution, error) {
	if ctx == nil || resolve == nil || open == nil {
		return nil, "", nil, errors.New("Cloud route recovery dependencies are incomplete")
	}
	if err := ctx.Err(); err != nil {
		return nil, "", nil, err
	}
	openRoute := func(attemptCtx context.Context, route *cloudclient.RouteResolution, source cloudRouteSource) (*openedCloudPeer, error) {
		opened, err := open(attemptCtx, route, source)
		if err == nil && opened == nil {
			err = fmt.Errorf("%s Cloud route returned no peer", source)
		}
		if err != nil {
			if opened != nil {
				_ = opened.Close()
				opened = nil
			}
			if onFailure != nil {
				onFailure(source, route, err)
			}
		}
		return opened, err
	}
	var cachedFailure error
	if cached != nil {
		opened, err := openRoute(ctx, cached, cloudRouteSourceCached)
		if err == nil {
			return opened, cloudRouteSourceCached, cached, nil
		}
		if ctx.Err() != nil || !shouldRefreshCloudRoute(err) {
			return nil, cloudRouteSourceCached, cached, err
		}
		cachedFailure = err
	}
	fresh, err := resolve(ctx)
	if err == nil && fresh == nil {
		err = errors.New("Cloud route resolver returned no route")
	}
	if err != nil {
		if len(backups) > 0 && shouldTryBackupCloudEdges(ctx, err) {
			candidates := filterBackupCloudCandidates(cached, backups)
			for idx, backup := range candidates {
				if ctx.Err() != nil {
					break
				}
				attemptTimeout := backupEdgeAttemptTimeout
				if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
					remaining := time.Until(deadline)
					if remaining <= 0 {
						break
					}
					fairShare := remaining / time.Duration(len(candidates)-idx)
					if fairShare > 0 && fairShare < attemptTimeout {
						attemptTimeout = fairShare
					}
				}
				backupCtx, cancelBackup := context.WithTimeout(ctx, attemptTimeout)
				opened, backupErr := openRoute(backupCtx, backup, cloudRouteSourceBackup)
				cancelBackup()
				if backupErr == nil {
					return opened, cloudRouteSourceBackup, backup, nil
				}
				if ctx.Err() != nil {
					break
				}
				// A per-Edge attempt timeout while the outer ctx is still live
				// should move on to the next backup Edge rather than aborting.
				if errors.Is(backupErr, context.DeadlineExceeded) {
					continue
				}
				if !shouldRefreshCloudRoute(backupErr) {
					return nil, cloudRouteSourceBackup, backup, backupErr
				}
			}
		}
		if cachedFailure != nil {
			err = combinedCloudRouteFailure(cachedFailure, err)
		}
		return nil, cloudRouteSourceController, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, cloudRouteSourceController, fresh, err
	}
	opened, err := openRoute(ctx, fresh, cloudRouteSourceController)
	if err != nil && cachedFailure != nil {
		err = combinedCloudRouteFailure(cachedFailure, err)
	}
	return opened, cloudRouteSourceController, fresh, err
}

func filterBackupCloudCandidates(primary *cloudclient.RouteResolution, backups []*cloudclient.RouteResolution) []*cloudclient.RouteResolution {
	tried := make(map[string]struct{}, len(backups)+1)
	if primary != nil && primary.Locator() != nil {
		if primaryID := strings.TrimSpace(primary.Locator().GetEdgeId()); primaryID != "" {
			tried[primaryID] = struct{}{}
		}
	}
	candidates := make([]*cloudclient.RouteResolution, 0, len(backups))
	for _, backup := range backups {
		if backup == nil || backup.Locator() == nil {
			continue
		}
		edgeID := strings.TrimSpace(backup.Locator().GetEdgeId())
		if edgeID != "" {
			if _, already := tried[edgeID]; already {
				continue
			}
			tried[edgeID] = struct{}{}
		}
		candidates = append(candidates, backup)
	}
	return candidates
}

// shouldTryBackupCloudEdges uses a strict allowlist of Controller reachability/outage
// failures. Authoritative Controller rejections (offline daemon, blocked/deleted,
// entitlement, auth, precondition, quota, invalid argument, etc.) never fail over
// to cached backup Edges.
func shouldTryBackupCloudEdges(ctx context.Context, controllerErr error) bool {
	if ctx == nil || ctx.Err() != nil || controllerErr == nil {
		return false
	}
	if cloudclient.IsDaemonOffline(controllerErr) ||
		cloudclient.IsAdminDisconnect(controllerErr) ||
		cloudclient.IsDaemonBlocked(controllerErr) ||
		cloudclient.IsDaemonDeleted(controllerErr) ||
		cloudclient.EntitlementFailure(controllerErr) != nil ||
		cloudclient.SignalRejectionCode(controllerErr) != "" {
		return false
	}
	if st, ok := status.FromError(controllerErr); ok && st.Code() != codes.OK && st.Code() != codes.Unknown {
		switch st.Code() {
		case codes.Unavailable, codes.DeadlineExceeded:
			return true
		default:
			return false
		}
	}
	if errors.Is(controllerErr, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(controllerErr, &netErr) {
		return true
	}
	if errors.Is(controllerErr, io.EOF) || errors.Is(controllerErr, io.ErrUnexpectedEOF) {
		return true
	}
	var errno syscall.Errno
	return errors.As(controllerErr, &errno)
}

func combinedCloudRouteFailure(cachedErr, controllerErr error) error {
	cause := errors.Join(
		fmt.Errorf("cached Cloud route failed: %w", cachedErr),
		fmt.Errorf("Controller Cloud route failed: %w", controllerErr),
	)
	return &clientruntime.Error{
		Code:      clientruntime.ErrorUnavailable,
		Message:   cause.Error(),
		Cause:     cause,
		Retryable: true,
	}
}

func sameCloudRoute(left, right *cloudclient.RouteResolution) bool {
	if left == nil || right == nil {
		return left == right
	}
	return proto.Equal(left.Locator(), right.Locator())
}

func shouldRefreshCloudRoute(err error) bool {
	if err == nil {
		return false
	}
	if cloudclient.ShouldRefreshEdgeLocator(err) {
		return true
	}
	if cloudclient.SignalRejectionCode(err) != "" {
		return false
	}
	var authErr *remoteauth.HandshakeError
	if errors.As(err, &authErr) {
		switch authErr.Code {
		case remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_UNSPECIFIED,
			remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL,
			remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_INTERNAL:
		default:
			return false
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if cloudclient.IsAdminDisconnect(err) || cloudclient.IsDaemonBlocked(err) || cloudclient.IsDaemonDeleted(err) || cloudclient.EntitlementFailure(err) != nil {
		return false
	}
	switch status.Code(err) {
	case codes.Unauthenticated, codes.PermissionDenied:
		return false
	default:
		return true
	}
}

func (dialer *Dialer) report(phase clientruntime.EndpointPhase) {
	if dialer != nil && dialer.Phase != nil {
		dialer.Phase(phase)
	}
}

func cloudConnectionError(err error) error {
	failure := cloudclient.EntitlementFailure(err)
	switch {
	case cloudclient.IsAdminDisconnect(err):
		return cloudSignalingTermination(err)
	case cloudclient.IsDaemonBlocked(err):
		return &clientruntime.Error{Code: clientruntime.ErrorDaemonBlocked, Message: "pool Cloud access is temporarily disabled", Cause: err, Retryable: true}
	case cloudclient.IsDaemonDeleted(err):
		return &clientruntime.Error{Code: clientruntime.ErrorDaemonDeleted, Message: "pool Cloud enrollment was deleted", Cause: err}
	case failure != nil && failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_QUOTA_EXHAUSTED:
		return &clientruntime.Error{Code: clientruntime.ErrorRelayQuotaExhausted, Message: cloudEntitlementMessage(failure), Cause: err}
	case failure != nil && failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_CONCURRENCY_EXHAUSTED:
		return &clientruntime.Error{Code: clientruntime.ErrorRelayConcurrencyExhausted, Message: cloudEntitlementMessage(failure), Cause: err}
	case failure != nil && failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_SERVICE_UNAVAILABLE:
		return &clientruntime.Error{Code: clientruntime.ErrorUnavailable, Message: cloudEntitlementMessage(failure), Cause: err, Retryable: true}
	case failure != nil && failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_NOT_IN_PLAN:
		return &clientruntime.Error{Code: clientruntime.ErrorRelayNotInPlan, Message: cloudEntitlementMessage(failure), Cause: err}
	case failure != nil && failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_SUBSCRIPTION_INACTIVE:
		return &clientruntime.Error{Code: clientruntime.ErrorSubscriptionInactive, Message: cloudEntitlementMessage(failure), Cause: err}
	case failure != nil && failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_REGION_UNAVAILABLE:
		return &clientruntime.Error{Code: clientruntime.ErrorRelayRegionUnavailable, Message: cloudEntitlementMessage(failure), Cause: err}
	case failure != nil:
		return &clientruntime.Error{Code: clientruntime.ErrorEntitlement, Message: cloudEntitlementMessage(failure), Cause: err}
	case retryableCloudRPC(status.Code(err)):
		return &clientruntime.Error{Code: clientruntime.ErrorUnavailable, Message: cloudRPCFailureMessage(err), Cause: err, Retryable: true}
	default:
		return err
	}
}

func cloudRPCFailureMessage(err error) string {
	code := status.Code(err)
	detail := strings.Join(strings.Fields(status.Convert(err).Message()), " ")
	if detail == "" {
		return fmt.Sprintf("Cloud connection failed (RPC %s)", code)
	}
	return fmt.Sprintf("Cloud connection failed (RPC %s): %s", code, detail)
}

func retryableCloudRPC(code codes.Code) bool {
	switch code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Aborted, codes.ResourceExhausted, codes.NotFound:
		return true
	default:
		return false
	}
}

func cloudEntitlementMessage(failure *cloudv1.CloudEntitlementFailure) string {
	if failure == nil {
		return "Cloud entitlement denied"
	}
	switch failure.GetCode() {
	case cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_DAEMON_LIMIT_EXHAUSTED:
		return "Cloud pool connection limit is reached; stop another Cloud pool or upgrade the plan. Direct and SSH remain available"
	case cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_QUOTA_EXHAUSTED:
		return "Relay traffic quota is exhausted; Direct, P2P, and SSH remain available"
	case cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_CONCURRENCY_EXHAUSTED:
		return "Relay concurrency is full; keep the existing connection or use Direct, P2P, or SSH"
	case cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_NOT_IN_PLAN:
		return "Relay is not included in the current AnyTTY Cloud plan"
	case cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_SUBSCRIPTION_INACTIVE:
		return "AnyTTY Cloud subscription is inactive; Direct and SSH remain available"
	case cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_RELAY_REGION_UNAVAILABLE:
		return "Relay is unavailable in the selected region; Direct and SSH remain available"
	default:
		return "Relay authorization is temporarily unavailable"
	}
}

// Session 把 authenticated application client 与获胜的 Cloud QUIC session 绑定到同一 generation。
type Session struct {
	*protocoladapter.ApplicationClient
	signaling *cloudclient.SignalSession
	transport transport.Session
	closeOnce sync.Once
	closeErr  error
	done      chan struct{}
	errMu     sync.Mutex
	err       error
}

type cloudSessionSignaling interface {
	Done() <-chan struct{}
	PathConfirmed() bool
	ReleaseAndWait(context.Context) error
}

func releaseCloudSession(signaling cloudSessionSignaling) (err error) {
	if signaling == nil || !signaling.PathConfirmed() {
		return nil
	}
	select {
	case <-signaling.Done():
		return nil
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), cloudSessionReleaseTimeout)
	defer cancel()
	started := time.Now()
	defer func() {
		log.Printf("anytty cloud close stage=edge_release elapsed_ms=%d error_type=%T", time.Since(started).Milliseconds(), err)
	}()
	return signaling.ReleaseAndWait(ctx)
}

func newSession(application *protocoladapter.ApplicationClient, signaling *cloudclient.SignalSession, transportSession transport.Session) *Session {
	session := &Session{ApplicationClient: application, signaling: signaling, transport: transportSession, done: make(chan struct{})}
	go func() { <-application.Done(); session.finish(application.Err()) }()
	if signaling != nil {
		go func() { <-signaling.Done(); session.finish(cloudSignalingTermination(signaling.Err())) }()
	}
	return session
}

// TransportSession exposes the authenticated transport.Session for optional
// desktop media wiring. It is read-only evidence and must not be read raw.
func (session *Session) TransportSession() transport.Session {
	if session == nil {
		return nil
	}
	return session.transport
}

// MediaSession returns nil on Cloud QUIC sessions; desktop media sessions are
// opened on demand via TransportSession().OpenMedia().
func (session *Session) MediaSession() transport.MediaSession {
	return nil
}

func cloudSignalingTermination(err error) error {
	if cloudclient.IsAdminDisconnect(err) {
		message := strings.TrimSpace(err.Error())
		if message == "" {
			message = "This connection was closed by an administrator"
		}
		return &clientruntime.Error{Code: clientruntime.ErrorConnectionStopped, Message: message, Cause: err}
	}
	if err != nil {
		return &clientruntime.Error{Code: clientruntime.ErrorUnavailable, Message: "Cloud signaling was interrupted", Cause: err, Retryable: true}
	}
	return &clientruntime.Error{Code: clientruntime.ErrorUnavailable, Message: "Cloud signaling ended", Retryable: true}
}

func (session *Session) Done() <-chan struct{} {
	if session == nil || session.done == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return session.done
}

func (session *Session) Err() error {
	if session == nil {
		return nil
	}
	session.errMu.Lock()
	defer session.errMu.Unlock()
	return session.err
}

func (session *Session) finish(cause error) {
	if session == nil {
		return
	}
	session.closeOnce.Do(func() {
		session.errMu.Lock()
		session.err = cause
		session.errMu.Unlock()
		if err := releaseCloudSession(session.signaling); err != nil {
			session.closeErr = errors.Join(session.closeErr, err)
		}
		if session.ApplicationClient != nil {
			session.closeErr = errors.Join(session.closeErr, session.ApplicationClient.Close())
		}
		if session.transport != nil {
			session.closeErr = errors.Join(session.closeErr, session.transport.Close())
		}
		if session.signaling != nil {
			session.closeErr = errors.Join(session.closeErr, session.signaling.Close())
		}
		close(session.done)
	})
}

// ExecuteApplication 执行 generated Proto application command。
func (session *Session) ExecuteApplication(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	return session.ApplicationSession.Forward(ctx, command, false)
}

// ExecuteApplicationTerminal 为 resource-producing command 保留 terminal result。
func (session *Session) ExecuteApplicationTerminal(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	return session.ApplicationSession.Forward(ctx, command, true)
}

// ConnectionSnapshot 返回 Cloud QUIC 会话的地址与网络计数。
func (session *Session) ConnectionSnapshot(at time.Time) (clientruntime.ConnectionSnapshot, bool) {
	if session == nil || session.ApplicationClient == nil {
		return clientruntime.ConnectionSnapshot{}, false
	}
	result := clientruntime.ConnectionSnapshot{RouteID: session.Stamp().RouteID, RouteKind: endpoint.RouteCloudQUIC, ObservedPath: session.ObservedPath(), SampledAt: at.UTC(), Connected: true}
	fillCloudQUICConnectionSnapshot(&result, session.transport)
	return result, true
}

// Close 幂等释放 protocol、QUIC session 与 signaling。
func (session *Session) Close() error {
	if session == nil {
		return nil
	}
	session.finish(session.observedCloseCause())
	return session.closeErr
}

func (session *Session) observedCloseCause() error {
	if session == nil {
		return nil
	}
	var applicationErr error
	applicationDone := false
	if session.ApplicationClient != nil {
		select {
		case <-session.ApplicationClient.Done():
			applicationDone = true
			applicationErr = session.ApplicationClient.Err()
		default:
		}
	}
	if session.signaling != nil {
		select {
		case <-session.signaling.Done():
			signalErr := cloudSignalingTermination(session.signaling.Err())
			if cloudclient.IsAdminDisconnect(signalErr) {
				return signalErr
			}
			if applicationDone {
				return applicationErr
			}
			return signalErr
		default:
		}
	}
	if applicationDone {
		return applicationErr
	}
	return nil
}

var _ clientruntime.PeerConnector = (*Dialer)(nil)
var _ clientruntime.ApplicationReadyPeerSession = (*Session)(nil)
