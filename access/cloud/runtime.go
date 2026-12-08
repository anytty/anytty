package cloud

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"math"
	mathrand "math/rand/v2"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	remote "github.com/anytty/anytty/access/remote"
	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	"github.com/anytty/anytty/access/transport/securetransport"
	"github.com/anytty/anytty/access/transport/ticket"
	"github.com/anytty/anytty/access/transport/webrtc"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	grpc_health_v1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Config 是 pool Cloud owner 的稳定 identity、发现记录和真实 P2P answerer 装配。
type Config struct {
	Record      EnrollmentRecord
	RecordPath  string
	Identity    remoteauth.Identity
	Answerer    webrtc.Answerer
	AccessStore *remoteauth.AccessStore
	// Account verifies same-account Controller attestations for Cloud relay
	// admission. It is only a precheck; AccountOpen remains the authority.
	Account               remoteauth.AccountAttestationVerifier
	SoftwareVersion       string
	ControllerAddress     string
	ControllerServerName  string
	ControllerCAPEM       []byte
	Logger                *slog.Logger
	RetryMinimum          time.Duration
	RetryMaximum          time.Duration
	BindingRefreshMinimum time.Duration
	BindingRefreshBefore  time.Duration
	ConnectAttemptTimeout time.Duration
	// AssistRegistrationTimeout bounds one AgentGateway assist code registration.
	// It never runs under a broker lock; nonpositive uses five seconds.
	AssistRegistrationTimeout time.Duration
	SessionCleanupTimeout     time.Duration
	// GrantRevoker closes daemon-local sessions after an account-subject
	// revocation has already been persisted in AccessStore. It must only consume
	// grant IDs and must not mutate authorization truth.
	GrantRevoker func([]string)
	// MaxCloudSessions includes active and closing peers; nonpositive uses 256.
	MaxCloudSessions int
	// DisableQUICPunch omits quic-punch-v1 from AgentHello supported_transports
	// and rejects punch offers (used for legacy/compatibility testing).
	DisableQUICPunch bool
	Now              func() time.Time
}

// Runtime 持有可刷新的 enrollment 路由材料和当前 AgentGateway 在线状态。
type Runtime struct {
	config               Config
	bootID               string
	attemptGeneration    atomic.Uint64
	agentReadySequence   atomic.Uint64
	agentReadyAt         atomic.Int64
	recordMu             sync.RWMutex
	record               EnrollmentRecord
	recordPersistMu      sync.Mutex
	lifecycleMu          sync.Mutex
	daemonState          *cloudv1.DaemonStateRecord
	readyConnectionID    string
	lifecycleAck         uint64
	cloudSessions        map[string]*cloudSession
	cloudClosingSessions map[string]*cloudSession
	enrollmentDeleted    bool
	operationMu          sync.Mutex
	connectMu            sync.Mutex
	recordChanges        chan struct{}
	attemptMu            sync.Mutex
	activeAttemptID      string
	activeCancel         context.CancelFunc
	connectionFailureMu  sync.RWMutex
	connectionFailure    *cloudv1.CloudEntitlementFailure
	assist               assistBridge
	legacyEdgeMu         sync.Mutex
	legacyEdgeKey        string
	edgeNetMu            sync.RWMutex
	edgeNet              activeEdgeNetwork
	punchCertMu          sync.Mutex
	punchCert            tls.Certificate
	punchCertExpiresAt   time.Time
}

type activeEdgeNetwork struct {
	edgePublicIPs     []string
	natProbeEndpoints []*cloudv1.CloudNATProbeEndpoint
	peerSTUNAddr      netip.AddrPort
}

var errEdgeReselected = errors.New("pool Edge reselection requested")

var errCloudSessionCapacity = errors.New("pool Cloud session capacity is exhausted")

const (
	defaultBindingRefreshBefore  = 30 * 24 * time.Hour
	defaultSessionCleanupTimeout = 5 * time.Second
	defaultMaxCloudSessions      = 256
)

type agentDiagnosticStage string

const (
	agentDiagnosticConnect       agentDiagnosticStage = "connect"
	agentDiagnosticEdgeChallenge agentDiagnosticStage = "edge_challenge"
	agentDiagnosticAgentReady    agentDiagnosticStage = "agent_ready"
	agentDiagnosticDisconnected  agentDiagnosticStage = "disconnected"
)

// EnrollmentProgressStage identifies user-visible milestones during first enrollment.
type EnrollmentProgressStage string

const (
	EnrollmentProgressDiscovering EnrollmentProgressStage = "discovering"
	EnrollmentProgressCandidates  EnrollmentProgressStage = "candidates"
	EnrollmentProgressMeasuring   EnrollmentProgressStage = "measuring"
	EnrollmentProgressMeasured    EnrollmentProgressStage = "measured"
	EnrollmentProgressSelecting   EnrollmentProgressStage = "selecting"
	EnrollmentProgressSelected    EnrollmentProgressStage = "selected"
)

// EnrollmentProgress contains only public Edge routing information suitable for logs.
type EnrollmentProgress struct {
	Stage        EnrollmentProgressStage
	Candidates   []*cloudv1.DaemonEdgeCandidate
	Measurements []*cloudv1.DaemonEdgeMeasurement
	Selection    *cloudv1.DaemonEdgeSelection
	SelectedEdge *cloudv1.EdgeLocator
}

// EnrollmentProgressFunc receives synchronous first-enrollment progress updates.
type EnrollmentProgressFunc func(EnrollmentProgress)

type authorizedRuntimeOptions struct {
	pionLogger           *slog.Logger
	recordPath           string
	controllerAddress    string
	controllerServerName string
	controllerCAPEM      []byte
	assist               remoteauth.AssistAuthorizer
	account              remoteauth.AccountAttestationVerifier
	grantRevoker         func([]string)
}

type cloudSession struct {
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

// AuthorizedRuntimeOption configures process-owned dependencies for the Cloud WebRTC answerer.
type AuthorizedRuntimeOption func(*authorizedRuntimeOptions)

// WithPionLogger routes embedded Pion diagnostics through the pool logger.
func WithPionLogger(logger *slog.Logger) AuthorizedRuntimeOption {
	return func(options *authorizedRuntimeOptions) {
		options.pionLogger = logger
	}
}

// WithEnrollmentRecordPath allows DELETED to remove only the Cloud enrollment record.
func WithEnrollmentRecordPath(path string) AuthorizedRuntimeOption {
	return func(options *authorizedRuntimeOptions) {
		options.recordPath = strings.TrimSpace(path)
	}
}

// WithAssistAuthorizer enables AssistOpen on the Cloud WebRTC answerer.
func WithAssistAuthorizer(authorizer remoteauth.AssistAuthorizer) AuthorizedRuntimeOption {
	return func(options *authorizedRuntimeOptions) {
		options.assist = authorizer
	}
}

// WithAccountAttestationVerifier enables AccountOpen on the Cloud WebRTC answerer.
func WithAccountAttestationVerifier(verifier remoteauth.AccountAttestationVerifier) AuthorizedRuntimeOption {
	return func(options *authorizedRuntimeOptions) {
		options.account = verifier
	}
}

// WithGrantRevoker installs the daemon-local session closer used after an
// account-subject revocation is durably persisted. The callback receives only
// revoked grant IDs; it cannot change the AccessStore.
func WithGrantRevoker(revoker func([]string)) AuthorizedRuntimeOption {
	return func(options *authorizedRuntimeOptions) {
		options.grantRevoker = revoker
	}
}

// WithControllerEndpoint configures the stable Controller used to refresh a stale Edge binding.
func WithControllerEndpoint(address, serverName string, caPEM []byte) AuthorizedRuntimeOption {
	return func(options *authorizedRuntimeOptions) {
		options.controllerAddress = strings.TrimSpace(address)
		options.controllerServerName = strings.TrimSpace(serverName)
		options.controllerCAPEM = append([]byte(nil), caPEM...)
	}
}

// NewAuthorizedRuntime 把现有 pool Core/DeviceIdentity/AccessStore 接到真实 WebRTC Answerer。
// cmd composition root 只传 owner 和只读 session 观测回调，不需要依赖 Cloud 内部的 Pion 装配类型；
// 回调不能修改授权、PeerSession 或 Cloud generation 真值。
func NewAuthorizedRuntime(record EnrollmentRecord, identity remoteauth.Identity, accessStore *remoteauth.AccessStore, core remote.SessionCore, softwareVersion string, onSessionStart func(), onSessionError func(error), runtimeOptions ...AuthorizedRuntimeOption) (*Runtime, error) {
	if accessStore == nil {
		return nil, errors.New("pool Cloud runtime requires AccessStore")
	}
	if core == nil {
		return nil, errors.New("pool Cloud runtime requires a Session core")
	}
	options := authorizedRuntimeOptions{}
	for _, apply := range runtimeOptions {
		if apply != nil {
			apply(&options)
		}
	}
	acceptor := remote.SessionAcceptor{
		SessionCore: core, Identity: identity, AccessStore: accessStore, Assist: options.assist, Account: options.account,
	}
	if desktopCapable, ok := core.(interface{ DesktopEnabled() bool }); ok && desktopCapable.DesktopEnabled() {
		// Only desktop-capable endpoints wait for media. Terminal-only
		// access servers must not pay the media-ready timeout on every
		// non-desktop Cloud connection.
		acceptor.RequireMedia = true
	}
	answerer := webrtc.Answerer{
		SessionHandler: acceptor,
		PionLogger:     options.pionLogger,
		OnSessionStart: onSessionStart,
		OnSessionError: onSessionError,
	}
	runtime, err := NewRuntime(Config{
		Record: record, RecordPath: options.recordPath, Identity: identity, Answerer: answerer, AccessStore: accessStore, Account: options.account, SoftwareVersion: softwareVersion,
		ControllerAddress: options.controllerAddress, ControllerServerName: options.controllerServerName, ControllerCAPEM: options.controllerCAPEM,
		Logger: options.pionLogger, GrantRevoker: options.grantRevoker,
	})
	if err != nil {
		return nil, err
	}
	if err := accessStore.ConfigureManagedRouteGrantIssuer(runtime.issueCloudRouteGrant); err != nil {
		return nil, err
	}
	if err := accessStore.ConfigureManagedAccountRouteIssuer(runtime.issueAccountCloudRouteGrant); err != nil {
		return nil, err
	}
	if err := accessStore.ConfigureManagedPairingBootstrapIssuer(runtime.managedPairingBootstrap); err != nil {
		return nil, err
	}
	return runtime, nil
}

// NewRuntime 验证 Cloud owner 与 Session 端到端授权 handler 已真实接线。
func NewRuntime(config Config) (*Runtime, error) {
	if err := config.Record.Validate(); err != nil {
		return nil, err
	}
	if err := config.Identity.Validate(); err != nil {
		return nil, err
	}
	config.SoftwareVersion = strings.TrimSpace(config.SoftwareVersion)
	if config.SoftwareVersion == "" || config.Answerer.SessionHandler == nil || config.AccessStore == nil {
		return nil, errors.New("pool Cloud runtime requires version and authorized WebRTC Answerer")
	}
	if config.RetryMinimum <= 0 {
		config.RetryMinimum = 250 * time.Millisecond
	}
	if config.RetryMaximum < config.RetryMinimum {
		config.RetryMaximum = 5 * time.Second
	}
	config.ControllerAddress = strings.TrimSpace(config.ControllerAddress)
	config.ControllerServerName = strings.TrimSpace(config.ControllerServerName)
	if (config.ControllerAddress == "") != (config.ControllerServerName == "") {
		return nil, errors.New("Controller address and server name must be configured together")
	}
	if config.BindingRefreshMinimum <= 0 {
		config.BindingRefreshMinimum = 10 * time.Second
	}
	if config.BindingRefreshBefore <= 0 {
		config.BindingRefreshBefore = defaultBindingRefreshBefore
	}
	if config.Now == nil {
		config.Now = func() time.Time { return time.Now().UTC() }
	}
	if config.ConnectAttemptTimeout <= 0 {
		config.ConnectAttemptTimeout = 15 * time.Second
	}
	if config.SessionCleanupTimeout <= 0 {
		config.SessionCleanupTimeout = defaultSessionCleanupTimeout
	}
	return &Runtime{
		config: config, bootID: uuid.NewString(),
		record:               cloneEnrollmentRecord(config.Record),
		recordChanges:        make(chan struct{}, 1),
		cloudSessions:        make(map[string]*cloudSession),
		cloudClosingSessions: make(map[string]*cloudSession),
	}, nil
}

// Run 维持 AgentGateway 长连接；Controller/Edge 失败只撤销 Presence 并有界重新解析。
func (runtime *Runtime) Run(ctx context.Context) error {
	delay := runtime.config.RetryMinimum
	var lastRefresh time.Time
	if runtime.config.ControllerAddress != "" {
		lastRefresh = runtime.now()
		if _, err := runtime.reselect(ctx, false, "", 0, true, false, ""); err != nil {
			if runtime.config.Logger != nil {
				runtime.config.Logger.Warn("anytty cloud initial Edge selection failed; continuing with cached enrollment", "error", err)
			}
		} else if runtime.daemonDeleted() {
			return nil
		}
	}
	var stopBindingMaintenance context.CancelFunc
	var bindingMaintenanceDone chan struct{}
	if runtime.config.ControllerAddress != "" {
		maintenanceContext, cancelMaintenance := context.WithCancel(ctx)
		stopBindingMaintenance = cancelMaintenance
		bindingMaintenanceDone = make(chan struct{})
		go func() {
			defer close(bindingMaintenanceDone)
			runtime.maintainBinding(maintenanceContext)
		}()
		defer func() {
			stopBindingMaintenance()
			<-bindingMaintenanceDone
		}()
	}
	for ctx.Err() == nil {
		readySequence := runtime.agentReadySequence.Load()
		runtime.reportAgentDiagnostic(agentDiagnosticConnect, runtime.attemptGeneration.Load()+1, nil)
		err := runtime.connectOnce(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		runtime.recordConnectionFailure(err)
		if errors.Is(err, errEdgeReselected) {
			delay = runtime.config.RetryMinimum
			continue
		}
		runtime.reportAgentDiagnostic(agentDiagnosticDisconnected, runtime.attemptGeneration.Load(), err)
		if runtime.daemonDeleted() {
			return nil
		}
		failedBeforeReady := runtime.agentReadySequence.Load() == readySequence
		if err != nil && failedBeforeReady && runtime.config.ControllerAddress != "" && (lastRefresh.IsZero() || runtime.now().Sub(lastRefresh) >= runtime.config.BindingRefreshMinimum) {
			lastRefresh = runtime.now()
			if _, refreshErr := runtime.reselect(ctx, false, "", 0, true, true, runtime.currentRecordEdgeID()); refreshErr == nil {
				if runtime.daemonDeleted() {
					return nil
				}
				delay = runtime.config.RetryMinimum
				continue
			}
			if runtime.daemonDeleted() {
				return nil
			}
		}
		delay = runtime.retryDelayAfterAttempt(delay, readySequence, err, time.Now())
		timer := time.NewTimer(jitterRetryDelay(delay))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if delay < runtime.config.RetryMaximum {
			delay *= 2
			if delay > runtime.config.RetryMaximum {
				delay = runtime.config.RetryMaximum
			}
		}
	}
	return ctx.Err()
}

func (runtime *Runtime) retryDelayAfterAttempt(delay time.Duration, readySequence uint64, err error, now time.Time) time.Duration {
	if err == nil {
		return runtime.config.RetryMinimum
	}
	if runtime.agentReadySequence.Load() == readySequence {
		return delay
	}
	readyAt := time.Unix(0, runtime.agentReadyAt.Load())
	resetAfter := runtime.config.RetryMaximum
	if resetAfter < runtime.config.RetryMinimum {
		resetAfter = runtime.config.RetryMinimum
	}
	if !now.Before(readyAt) && now.Sub(readyAt) >= resetAfter {
		return runtime.config.RetryMinimum
	}
	return delay
}

func jitterRetryDelay(delay time.Duration) time.Duration {
	if delay <= 0 {
		return 0
	}
	return delay/2 + time.Duration(mathrand.Int64N(int64(delay)))
}

func (runtime *Runtime) connectOnce(ctx context.Context) error {
	record := runtime.currentRecord()
	binding := &cloudv1.SignedEnvelope{}
	locator := &cloudv1.EdgeLocator{}
	if proto.Unmarshal(record.DaemonBinding, binding) != nil || proto.Unmarshal(record.EdgeLocator, locator) != nil {
		return errors.New("Cloud enrollment binding or Edge locator is invalid")
	}
	return runtime.connectEdge(ctx, record.DaemonID, binding, locator, runtime.config.ConnectAttemptTimeout)
}

func (runtime *Runtime) newAgentHello(binding *cloudv1.SignedEnvelope, attemptGeneration uint64) *cloudv1.AgentHello {
	return runtime.newAgentHelloWithCapabilities(binding, attemptGeneration, !runtime.config.DisableQUICPunch)
}

func (runtime *Runtime) newAgentHelloWithCapabilities(binding *cloudv1.SignedEnvelope, attemptGeneration uint64, includeSupportedTransports bool) *cloudv1.AgentHello {
	record := runtime.currentRecord()
	hello := &cloudv1.AgentHello{
		DaemonBinding: binding, SoftwareVersion: runtime.config.SoftwareVersion, AttemptGeneration: attemptGeneration,
		AppliedAccountRevocationSeq: record.AccountRevocationSeq,
	}
	if includeSupportedTransports {
		hello.SupportedTransports = []string{
			cloudprotocol.CloudTransportQUICPunchV1,
			cloudprotocol.CloudTransportWebRTCV1,
		}
	}
	return hello
}

func edgeLocatorKey(locator *cloudv1.EdgeLocator) string {
	if locator == nil {
		return ""
	}
	return strings.TrimSpace(locator.GetEdgeId()) + "|" + strings.TrimSpace(locator.GetPublicEndpoint())
}

func (runtime *Runtime) isLegacyEdge(locator *cloudv1.EdgeLocator) bool {
	key := edgeLocatorKey(locator)
	if key == "" {
		return false
	}
	runtime.legacyEdgeMu.Lock()
	defer runtime.legacyEdgeMu.Unlock()
	return runtime.legacyEdgeKey == key
}

func (runtime *Runtime) markLegacyEdge(locator *cloudv1.EdgeLocator) {
	key := edgeLocatorKey(locator)
	if key == "" {
		return
	}
	runtime.legacyEdgeMu.Lock()
	runtime.legacyEdgeKey = key
	runtime.legacyEdgeMu.Unlock()
}

func (runtime *Runtime) clearLegacyEdge() {
	runtime.legacyEdgeMu.Lock()
	runtime.legacyEdgeKey = ""
	runtime.legacyEdgeMu.Unlock()
}

func (runtime *Runtime) setActiveEdgeNetwork(ready *cloudv1.AgentReady, edgePeer *peer.Peer, locator *cloudv1.EdgeLocator) {
	var netInfo activeEdgeNetwork
	if ready != nil {
		netInfo.edgePublicIPs = append([]string(nil), ready.GetEdgePublicIps()...)
		for _, ep := range ready.GetNatProbeEndpoints() {
			if ep != nil {
				netInfo.natProbeEndpoints = append(netInfo.natProbeEndpoints, proto.Clone(ep).(*cloudv1.CloudNATProbeEndpoint))
			}
		}
	}
	netInfo.peerSTUNAddr = extractEdgePeerSTUNAddr(edgePeer, locator)
	runtime.edgeNetMu.Lock()
	runtime.edgeNet = netInfo
	runtime.edgeNetMu.Unlock()
}

func (runtime *Runtime) clearActiveEdgeNetwork() {
	runtime.edgeNetMu.Lock()
	runtime.edgeNet = activeEdgeNetwork{}
	runtime.edgeNetMu.Unlock()
}

func (runtime *Runtime) currentEdgeNetwork() activeEdgeNetwork {
	runtime.edgeNetMu.RLock()
	defer runtime.edgeNetMu.RUnlock()
	out := activeEdgeNetwork{
		edgePublicIPs: append([]string(nil), runtime.edgeNet.edgePublicIPs...),
		peerSTUNAddr:  runtime.edgeNet.peerSTUNAddr,
	}
	for _, ep := range runtime.edgeNet.natProbeEndpoints {
		if ep != nil {
			out.natProbeEndpoints = append(out.natProbeEndpoints, proto.Clone(ep).(*cloudv1.CloudNATProbeEndpoint))
		}
	}
	return out
}

func extractEdgePeerSTUNAddr(edgePeer *peer.Peer, locator *cloudv1.EdgeLocator) netip.AddrPort {
	if edgePeer == nil || edgePeer.Addr == nil {
		return netip.AddrPort{}
	}
	ap, err := netip.ParseAddrPort(strings.TrimSpace(edgePeer.Addr.String()))
	if err != nil || !ap.IsValid() {
		return netip.AddrPort{}
	}
	ip := ap.Addr().Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" || netpath.IsFakeIP(ip) {
		return netip.AddrPort{}
	}
	if ip.IsLoopback() && !edgeLocatorIsLoopback(locator) {
		return netip.AddrPort{}
	}
	port := ap.Port()
	if locator != nil {
		if _, portStr, splitErr := splitHostPortSafe(locator.GetPublicEndpoint()); splitErr == nil {
			if parsedPort, pErr := strconv.Atoi(strings.TrimSpace(portStr)); pErr == nil && parsedPort > 0 && parsedPort <= 65535 {
				port = uint16(parsedPort)
			}
		}
	}
	if port == 0 {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(ip, port)
}

func splitHostPortSafe(endpoint string) (string, string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", "", errors.New("empty endpoint")
	}
	idx := strings.LastIndexByte(endpoint, ':')
	if idx <= 0 || idx == len(endpoint)-1 {
		return "", "", errors.New("missing port")
	}
	host := strings.TrimPrefix(strings.TrimSuffix(endpoint[:idx], "]"), "[")
	return host, endpoint[idx+1:], nil
}

func isLegacyAgentHelloRejection(err error) bool {
	if err == nil {
		return false
	}
	if status.Code(err) == codes.Unauthenticated {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "agenthello proof") || strings.Contains(lower, "proof input is incomplete")
}

func (runtime *Runtime) connectEdge(ctx context.Context, daemonID string, binding *cloudv1.SignedEnvelope, locator *cloudv1.EdgeLocator, connectAttemptTimeout time.Duration) (err error) {
	// A Runtime owns one AgentGateway and one Cloud session registry. Keep
	// attempts serial so stale cleanup cannot account for a different attempt.
	runtime.connectMu.Lock()
	defer runtime.connectMu.Unlock()
	if binding == nil || locator == nil {
		return errors.New("pool binding or Edge locator is incomplete")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(locator.GetCaCertificatePem()) {
		return errors.New("Edge CA certificate is invalid")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: locator.GetServerName()}
	connection, err := netpath.NewGRPCClient(locator.GetPublicEndpoint(), credentials.NewTLS(tlsConfig))
	if err != nil {
		return err
	}
	defer connection.Close()
	attemptCtx, cancelAttempt := context.WithCancel(ctx)
	attemptID := uuid.NewString()
	runtime.setActiveAttempt(attemptID, cancelAttempt)
	stopAttemptTimeout := connectAttemptTimeoutGuard(connectAttemptTimeout, cancelAttempt)
	var peers sync.WaitGroup
	workerDone := make(chan struct{}, 2)
	startedWorkers := 0
	defer func() {
		runtime.clearLegacyEdge()
		runtime.clearActiveEdgeNetwork()
		stopAttemptTimeout()
		runtime.clearActiveAttempt(attemptID)
		cancelAttempt()
		_ = connection.Close()
		if !waitWorkerCompletion(workerDone, startedWorkers, runtime.config.SessionCleanupTimeout) {
			if runtime.config.Logger != nil {
				runtime.config.Logger.Warn("anytty cloud pool AgentGateway worker cleanup timed out", "timeout", runtime.config.SessionCleanupTimeout)
			}
		}
		if !runtime.waitCloudSessions(runtime.config.SessionCleanupTimeout) {
			stale := runtime.detachCloudSessions()
			if runtime.config.Logger != nil {
				runtime.config.Logger.Warn("anytty cloud pool WebRTC sessions detached after cleanup timeout", "sessions", stale, "timeout", runtime.config.SessionCleanupTimeout)
			}
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	var (
		stream       cloudv1.AgentGateway_ConnectClient
		challenge    *cloudv1.EdgeChallenge
		connectionID string
		command      *cloudv1.EdgeCommand
		edgePeer     peer.Peer
	)
	includeSupportedTransports := !runtime.config.DisableQUICPunch && !runtime.isLegacyEdge(locator)
	for helloAttempt := 0; helloAttempt < 2; helloAttempt++ {
		edgePeer = peer.Peer{}
		stream, err = cloudv1.NewAgentGatewayClient(connection).Connect(attemptCtx, grpc.Peer(&edgePeer))
		if err != nil {
			return err
		}
		challengeCommand, recvErr := stream.Recv()
		if recvErr != nil {
			return recvErr
		}
		challenge, err = validateAgentGatewayChallenge(challengeCommand, locator.GetEdgeId(), time.Now().UTC())
		if err != nil {
			return err
		}
		connectionID = uuid.NewString()
		attemptGeneration := runtime.attemptGeneration.Add(1)
		runtime.reportAgentDiagnostic(agentDiagnosticEdgeChallenge, attemptGeneration, nil)
		hello := &cloudv1.AgentEvent{
			ProtocolVersion: cloudprotocol.AgentGatewayVersion,
			MessageId:       uuid.NewString(),
			SenderId:        daemonID,
			BootId:          runtime.bootID,
			ConnectionId:    connectionID,
			StreamSeq:       1,
			SentAt:          timestamppb.Now(),
			Payload:         &cloudv1.AgentEvent_Hello{Hello: runtime.newAgentHelloWithCapabilities(binding, attemptGeneration, includeSupportedTransports)},
		}
		proof, signErr := ticket.SignAgentHelloProof(runtime.config.Identity, challenge, hello, time.Now().UTC())
		if signErr != nil {
			return signErr
		}
		hello.GetHello().DeviceProof = proof
		if sendErr := stream.Send(hello); sendErr != nil {
			if errors.Is(sendErr, io.EOF) {
				if _, trailerErr := stream.Recv(); trailerErr != nil {
					sendErr = trailerErr
				}
			}
			if includeSupportedTransports && isLegacyAgentHelloRejection(sendErr) {
				runtime.markLegacyEdge(locator)
				includeSupportedTransports = false
				_ = stream.CloseSend()
				if runtime.config.Logger != nil {
					runtime.config.Logger.Info("anytty cloud pool retrying AgentHello without supported_transports for legacy Edge", "edge_id", locator.GetEdgeId())
				}
				continue
			}
			return sendErr
		}
		command, err = stream.Recv()
		if err != nil {
			if includeSupportedTransports && isLegacyAgentHelloRejection(err) {
				runtime.markLegacyEdge(locator)
				includeSupportedTransports = false
				_ = stream.CloseSend()
				if runtime.config.Logger != nil {
					runtime.config.Logger.Info("anytty cloud pool retrying AgentHello without supported_transports for legacy Edge", "edge_id", locator.GetEdgeId())
				}
				continue
			}
			return err
		}
		break
	}
	if command.GetReady() == nil || command.GetProtocolVersion() != cloudprotocol.AgentGatewayVersion || command.GetSenderId() != challenge.GetEdgeId() || command.GetBootId() != challenge.GetEdgeBootId() || command.GetConnectionId() != connectionID || command.GetStreamSeq() != 2 {
		return errors.New("AgentReady is invalid")
	}
	interval := command.GetReady().GetHeartbeat().GetInterval().AsDuration()
	daemonState := command.GetReady().GetDaemonState()
	if interval <= 0 || validateDaemonState(daemonState, daemonID) != nil {
		return errors.New("AgentReady heartbeat is invalid")
	}
	if err := runtime.applyDaemonState(attemptCtx, daemonState); err != nil {
		return err
	}
	runtime.setActiveEdgeNetwork(command.GetReady(), &edgePeer, locator)
	stopAttemptTimeout()
	runtime.markAgentReady(connectionID)
	runtime.reportAgentDiagnostic(agentDiagnosticAgentReady, command.GetReady().GetGeneration(), nil)
	defer runtime.clearAgentReady(connectionID)
	outbound := make(chan *cloudv1.AgentEvent, 32)
	writerErrors := make(chan error, 1)
	receive := make(chan error, 1)
	startedWorkers = 2
	go func() {
		defer func() { workerDone <- struct{}{} }()
		runtime.runAgentWriter(attemptCtx, stream, daemonID, runtime.bootID, connectionID, 1, outbound, writerErrors)
	}()
	go func() {
		defer func() { workerDone <- struct{}{} }()
		runtime.runEdgeCommands(attemptCtx, stream, command.GetReady().GetGeneration(), outbound, receive, &peers)
	}()
	runtime.installAssistTransport(connectionID, outbound)
	defer runtime.clearAssistTransport(connectionID)
	outbound <- lifecycleResult(command.GetReady().GetGeneration(), daemonState, nil)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case writeErr := <-writerErrors:
			return writeErr
		case recvErr := <-receive:
			if errors.Is(recvErr, io.EOF) {
				return nil
			}
			return recvErr
		case <-ticker.C:
			event := &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_Heartbeat{Heartbeat: &cloudv1.AgentHeartbeat{Generation: command.GetReady().GetGeneration()}}}
			select {
			case outbound <- event:
			default:
				return errors.New("AgentGateway writer queue is full")
			}
		}
	}
}

func connectAttemptTimeoutGuard(timeout time.Duration, cancel context.CancelFunc) func() {
	if timeout <= 0 {
		return func() {}
	}
	var once sync.Once
	var mu sync.Mutex
	stopped := false
	timer := time.AfterFunc(timeout, func() {
		mu.Lock()
		defer mu.Unlock()
		if !stopped {
			cancel()
		}
	})
	return func() {
		once.Do(func() {
			mu.Lock()
			stopped = true
			mu.Unlock()
			timer.Stop()
		})
	}
}

func (runtime *Runtime) reportAgentDiagnostic(stage agentDiagnosticStage, generation uint64, err error) {
	logger := runtime.config.Logger
	if logger == nil {
		return
	}
	attributes := []any{"stage", string(stage), "generation", generation}
	if locator := runtime.currentEdgeLocator(); locator != nil {
		attributes = append(attributes, "edge_id", locator.GetEdgeId(), "edge_name", locator.GetName(), "edge_region", locator.GetRegion(), "endpoint", locator.GetPublicEndpoint())
	}
	if err != nil {
		attributes = append(attributes, "rpc_code", status.Code(err).String())
		logger.Warn("anytty cloud pool state", attributes...)
		return
	}
	logger.Info("anytty cloud pool state", attributes...)
}

func (runtime *Runtime) currentEdgeLocator() *cloudv1.EdgeLocator {
	record := runtime.currentRecord()
	locator := &cloudv1.EdgeLocator{}
	if proto.Unmarshal(record.EdgeLocator, locator) != nil || strings.TrimSpace(locator.GetEdgeId()) == "" {
		return nil
	}
	return locator
}

func validateAgentGatewayChallenge(command *cloudv1.EdgeCommand, expectedEdgeID string, now time.Time) (*cloudv1.EdgeChallenge, error) {
	if command == nil || command.GetProtocolVersion() != cloudprotocol.AgentGatewayVersion || command.GetChallenge() == nil || strings.TrimSpace(command.GetMessageId()) == "" ||
		command.GetStreamSeq() != 1 || command.GetSentAt() == nil || command.GetSentAt().CheckValid() != nil {
		return nil, errors.New("AgentGateway EdgeChallenge envelope is invalid")
	}
	challenge := command.GetChallenge()
	if err := ticket.ValidateEdgeChallenge(challenge, cloudv1.EdgeChallengeTarget_EDGE_CHALLENGE_TARGET_AGENT_GATEWAY, now); err != nil {
		return nil, err
	}
	if challenge.GetEdgeId() != strings.TrimSpace(expectedEdgeID) || command.GetSenderId() != challenge.GetEdgeId() || command.GetBootId() != challenge.GetEdgeBootId() ||
		command.GetConnectionId() != challenge.GetStreamId() || !proto.Equal(command.GetSentAt(), challenge.GetIssuedAt()) {
		return nil, errors.New("AgentGateway EdgeChallenge identity is invalid")
	}
	return proto.Clone(challenge).(*cloudv1.EdgeChallenge), nil
}

func (runtime *Runtime) runAgentWriter(ctx context.Context, stream cloudv1.AgentGateway_ConnectClient, daemonID, bootID, connectionID string, sequence uint64, outbound <-chan *cloudv1.AgentEvent, failures chan<- error) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-outbound:
			sequence++
			event.ProtocolVersion = cloudprotocol.AgentGatewayVersion
			event.MessageId = uuid.NewString()
			event.SenderId = daemonID
			event.BootId = bootID
			event.ConnectionId = connectionID
			event.StreamSeq = sequence
			event.SentAt = timestamppb.Now()
			if err := stream.Send(event); err != nil {
				select {
				case failures <- err:
				default:
				}
				return
			}
			if result := event.GetLifecycleResult(); result != nil && result.GetApplied() {
				runtime.markLifecycleAcknowledged(connectionID, result.GetDaemonState().GetStateRevision())
			}
		}
	}
}

func (runtime *Runtime) runEdgeCommands(ctx context.Context, stream cloudv1.AgentGateway_ConnectClient, generation uint64, outbound chan<- *cloudv1.AgentEvent, failures chan<- error, peers *sync.WaitGroup) {
	for {
		command, err := stream.Recv()
		if err != nil {
			failures <- err
			return
		}
		var response *cloudv1.AgentEvent
		switch {
		case command.GetAuthorize() != nil:
			authorize := command.GetAuthorize()
			if authorize.GetAgentGeneration() != generation || strings.TrimSpace(authorize.GetCorrelationId()) == "" || strings.TrimSpace(authorize.GetSessionId()) == "" || len(authorize.GetClientPublicKey()) != ed25519.PublicKeySize {
				failures <- errors.New("Edge client authorization command is invalid")
				return
			}
			allowed := runtime.allowsCloudAccess(authorize.GetClientPublicKey(), authorize.GetAccessMode(), authorize.GetPairingClaimSha256(), time.Now().UTC())
			result := &cloudv1.AgentAuthorizationResult{CorrelationId: authorize.GetCorrelationId(), SessionId: authorize.GetSessionId(), Authorized: allowed}
			if !allowed {
				result.Code, result.Message = cloudAccessRejection(authorize.GetAccessMode())
			}
			response = &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_Authorization{Authorization: result}}
		case command.GetOffer() != nil:
			offer := command.GetOffer()
			if offer.GetAgentGeneration() != generation || strings.TrimSpace(offer.GetCorrelationId()) == "" || strings.TrimSpace(offer.GetSessionId()) == "" {
				failures <- errors.New("Edge signaling command is invalid")
				return
			}
			response = runtime.answerOffer(ctx, offer, peers)
		case command.GetLifecycle() != nil:
			lifecycle := command.GetLifecycle()
			if lifecycle.GetAgentGeneration() != generation || validateDaemonState(lifecycle.GetDaemonState(), runtime.currentRecord().DaemonID) != nil {
				failures <- errors.New("Edge pool lifecycle command is invalid")
				return
			}
			applyErr := runtime.applyDaemonState(ctx, lifecycle.GetDaemonState())
			response = lifecycleResult(generation, lifecycle.GetDaemonState(), applyErr)
		case command.GetEdgeReselect() != nil:
			request := command.GetEdgeReselect()
			if request.GetAgentGeneration() != generation {
				failures <- errors.New("Edge reselection command generation is invalid")
				return
			}
			if _, reselectErr := runtime.reselect(ctx, false, "", 0, true, true, ""); reselectErr != nil {
				failures <- reselectErr
				return
			}
			failures <- errEdgeReselected
			return
		case command.GetDaemonSubjectRevocation() != nil:
			result := runtime.applySubjectRevocations(generation, command.GetDaemonSubjectRevocation())
			response = &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_DaemonSubjectRevocationResult{DaemonSubjectRevocationResult: result}}
		case command.GetAssistCodeResult() != nil:
			result := command.GetAssistCodeResult()
			if strings.TrimSpace(result.GetCorrelationId()) == "" || (!result.GetApplied() && strings.TrimSpace(result.GetErrorCode()) == "") || (result.GetApplied() && strings.TrimSpace(result.GetErrorCode()) != "") {
				failures <- errors.New("Edge assist code result is invalid")
				return
			}
			// A late result for a timed-out or cancelled request is safe to
			// ignore: the local broker already decided based on its own bound.
			runtime.deliverAssistResult(result)
			continue
		default:
			failures <- errors.New("Edge command payload is unsupported")
			return
		}
		select {
		case <-ctx.Done():
			return
		case outbound <- response:
		default:
			failures <- errors.New("AgentGateway writer queue is full")
			return
		}
	}
}

func (runtime *Runtime) answerOffer(ctx context.Context, offer *cloudv1.AgentOffer, peers *sync.WaitGroup) *cloudv1.AgentEvent {
	reject := func(code, message string) *cloudv1.AgentEvent {
		return &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_Rejected{Rejected: &cloudv1.AgentSignalRejected{CorrelationId: offer.GetCorrelationId(), SessionId: offer.GetSessionId(), Code: code, Message: message}}}
	}
	if !runtime.allowsCloudAccess(offer.GetClientPublicKey(), offer.GetAccessMode(), offer.GetPairingClaimSha256(), time.Now().UTC()) {
		code, message := cloudAccessRejection(offer.GetAccessMode())
		return reject(code, message)
	}
	if offer.GetPunchOffer() != nil {
		return runtime.answerPunchOffer(ctx, offer, peers, reject)
	}
	candidates := make([]webrtc.ICECandidate, 0, len(offer.GetCandidates()))
	for _, candidate := range offer.GetCandidates() {
		if candidate != nil {
			candidates = append(candidates, webrtc.ICECandidate{Candidate: candidate.GetCandidate(), SDPMid: candidate.GetSdpMid(), SDPMLineIndex: candidate.GetSdpMlineIndex(), UsernameFragment: candidate.GetUsernameFragment()})
		}
	}
	iceServers := make([]webrtc.ICEServer, 0, 1)
	if url := cloudprotocol.EdgeSTUNURL(runtime.currentEdgeLocator().GetPublicEndpoint()); url != "" {
		iceServers = append(iceServers, webrtc.ICEServer{URLs: []string{url}})
	}
	if relay := offer.GetRelay(); relay != nil {
		if len(relay.GetUrls()) == 0 || strings.TrimSpace(relay.GetUsername()) == "" || strings.TrimSpace(relay.GetCredential()) == "" {
			return reject("RELAY_INVALID", "Edge supplied incomplete Relay ICE material")
		}
		urls, filterErr := filterPoolRelayICEURLs(relay.GetUrls(), offer.GetRelayTransport())
		if filterErr != nil {
			return reject("RELAY_INVALID", "Edge supplied invalid Relay ICE material")
		}
		if !hasPoolTURNICEURL(urls) {
			return reject("RELAY_UNAVAILABLE", "Edge supplied no Relay ICE server for the requested transport")
		}
		iceServers = append(iceServers, webrtc.ICEServer{URLs: urls, Username: relay.GetUsername(), Credential: relay.GetCredential()})
	}
	sessionCtx, session, admissionErr := runtime.beginCloudSession(ctx, offer.GetSessionId(), peers)
	if admissionErr != nil {
		return reject("DAEMON_UNAVAILABLE", admissionErr.Error())
	}
	answerer := runtime.config.Answerer
	answerer.RequireRelay = answerer.RequireRelay || requiresPoolRelayCandidate(offer)
	onPeerClosed := answerer.OnPeerClosed
	var peerClosed sync.Once
	finish := func() {
		runtime.finishCloudSession(offer.GetSessionId(), session, peers)
		if onPeerClosed != nil {
			onPeerClosed()
		}
	}
	answerer.OnPeerClosed = func() {
		peerClosed.Do(finish)
	}
	answer, err := answerer.Answer(sessionCtx, &webrtc.SignalingOffer{SessionID: offer.GetSessionId(), SDP: offer.GetOfferSdp(), Candidates: candidates}, iceServers)
	if err != nil {
		peerClosed.Do(finish)
		return reject("ANSWER_FAILED", "pool could not establish P2P signaling")
	}
	wireCandidates := make([]*cloudv1.CloudICECandidate, 0, len(answer.Candidates))
	for _, candidate := range answer.Candidates {
		wireCandidates = append(wireCandidates, &cloudv1.CloudICECandidate{Candidate: candidate.Candidate, SdpMid: candidate.SDPMid, SdpMlineIndex: candidate.SDPMLineIndex, UsernameFragment: candidate.UsernameFragment})
	}
	return &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_Answer{Answer: &cloudv1.AgentAnswer{CorrelationId: offer.GetCorrelationId(), SessionId: offer.GetSessionId(), AnswerSdp: answer.SDP, Candidates: wireCandidates}}}
}

func validateDaemonState(state *cloudv1.DaemonStateRecord, daemonID string) error {
	if state == nil || state.GetDaemonId() != strings.TrimSpace(daemonID) || state.GetStateRevision() == 0 {
		return errors.New("pool lifecycle state is invalid")
	}
	switch state.GetState() {
	case cloudv1.DaemonState_DAEMON_STATE_ACTIVE, cloudv1.DaemonState_DAEMON_STATE_BLOCKED, cloudv1.DaemonState_DAEMON_STATE_DELETED:
		return nil
	default:
		return errors.New("pool lifecycle state is invalid")
	}
}

func lifecycleResult(generation uint64, state *cloudv1.DaemonStateRecord, applyErr error) *cloudv1.AgentEvent {
	result := &cloudv1.DaemonLifecycleResult{DaemonState: proto.Clone(state).(*cloudv1.DaemonStateRecord), AgentGeneration: generation, Applied: applyErr == nil}
	if applyErr != nil {
		result.ErrorMessage = applyErr.Error()
	}
	return &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_LifecycleResult{LifecycleResult: result}}
}

type subjectRevocationCandidate struct {
	seq         uint64
	fingerprint string
}

// applySubjectRevocations validates the entire batch before mutating local
// truth. Revocation durability order is deliberate:
//  1. AccessStore persists RevokedAt and only then returns grant IDs;
//  2. GrantRevoker closes matching local sessions;
//  3. the EnrollmentRecord cursor is persisted;
//  4. the in-memory record advances only after SaveRecord succeeds.
//
// A crash between (1) and (3) replays the same revocation on reconnect; the
// store call is idempotent. A failed SaveRecord therefore reports applied=false
// with the previous cursor, never a cursor that does not cover durable state.
// Harness-only runtimes with an empty RecordPath advance the in-memory cursor;
// production always configures a durable path.
func (runtime *Runtime) applySubjectRevocations(expectedGeneration uint64, command *cloudv1.DaemonSubjectRevocationCommand) *cloudv1.DaemonSubjectRevocationResult {
	result := &cloudv1.DaemonSubjectRevocationResult{}
	if command == nil {
		result.ErrorMessage = "account subject revocation command is missing"
		return result
	}
	result.AgentGeneration = command.GetAgentGeneration()
	record := runtime.currentRecord()
	result.AppliedRevocationSeq = record.AccountRevocationSeq
	fail := func(message string) *cloudv1.DaemonSubjectRevocationResult {
		result.Applied = false
		result.ErrorMessage = message
		return result
	}
	if command.GetAgentGeneration() != expectedGeneration {
		return fail("account subject revocation agent generation is stale")
	}
	if runtime.config.AccessStore == nil {
		return fail("client access store is unavailable")
	}
	if strings.TrimSpace(record.AccountID) == "" {
		return fail("Cloud enrollment account is unavailable")
	}
	seen := make(map[uint64]string, len(command.GetRevocations()))
	candidates := make([]subjectRevocationCandidate, 0, len(command.GetRevocations()))
	for _, revocation := range command.GetRevocations() {
		if revocation == nil {
			return fail("account subject revocation entry is missing")
		}
		if revocation.GetAccountId() != record.AccountID {
			return fail("account subject revocation account does not match enrollment")
		}
		fingerprint := strings.TrimSpace(revocation.GetSubjectKeyFingerprint())
		if fingerprint == "" {
			return fail("account subject revocation requires subject_key_fingerprint")
		}
		seq := revocation.GetRevocationSeq()
		if seq == 0 {
			return fail("account subject revocation sequence is invalid")
		}
		if revokedAt := revocation.GetRevokedAt(); revokedAt != nil {
			if err := revokedAt.CheckValid(); err != nil {
				return fail("account subject revocation timestamp is invalid")
			}
		}
		if previous, duplicate := seen[seq]; duplicate {
			if previous != fingerprint {
				return fail("account subject revocation sequence is ambiguous")
			}
			continue
		}
		seen[seq] = fingerprint
		candidates = append(candidates, subjectRevocationCandidate{seq: seq, fingerprint: fingerprint})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].seq < candidates[j].seq })
	for _, candidate := range candidates {
		if candidate.seq <= record.AccountRevocationSeq {
			continue
		}
		revokedGrantIDs, err := runtime.config.AccessStore.RevokeSubjectKeyByOrigin(candidate.fingerprint, remoteauth.GrantOriginAccountAttested)
		if err != nil {
			return fail("account subject revocation could not be persisted: " + err.Error())
		}
		runtime.notifyGrantRevoked(revokedGrantIDs)
		runtime.recordPersistMu.Lock()
		updated := runtime.currentRecord()
		updated.AccountRevocationSeq = candidate.seq
		if path := strings.TrimSpace(runtime.config.RecordPath); path != "" {
			if err := SaveRecord(path, updated); err != nil {
				runtime.recordPersistMu.Unlock()
				return fail("account revocation cursor could not be persisted: " + err.Error())
			}
		}
		runtime.replaceRecord(updated)
		runtime.recordPersistMu.Unlock()
		record = updated
		result.AppliedRevocationSeq = candidate.seq
	}
	result.Applied = true
	return result
}

func (runtime *Runtime) notifyGrantRevoked(grantIDs []string) {
	if runtime == nil || runtime.config.GrantRevoker == nil || len(grantIDs) == 0 {
		return
	}
	runtime.config.GrantRevoker(append([]string(nil), grantIDs...))
}

func (runtime *Runtime) applyDaemonState(ctx context.Context, state *cloudv1.DaemonStateRecord) error {
	if err := validateDaemonState(state, runtime.currentRecord().DaemonID); err != nil {
		return err
	}
	clone := proto.Clone(state).(*cloudv1.DaemonStateRecord)
	runtime.lifecycleMu.Lock()
	current := runtime.daemonState
	if current != nil && clone.GetStateRevision() < current.GetStateRevision() {
		runtime.lifecycleMu.Unlock()
		return errors.New("pool lifecycle state is stale")
	}
	if current != nil && clone.GetStateRevision() == current.GetStateRevision() && current.GetStateRevision() != 0 && !proto.Equal(current, clone) {
		runtime.lifecycleMu.Unlock()
		return errors.New("pool lifecycle revision conflicts with current state")
	}
	if current != nil && current.GetState() == cloudv1.DaemonState_DAEMON_STATE_DELETED && !proto.Equal(current, clone) {
		runtime.lifecycleMu.Unlock()
		return errors.New("deleted pool lifecycle state is terminal")
	}
	if current == nil || current.GetStateRevision() != clone.GetStateRevision() {
		runtime.lifecycleAck = 0
	}
	runtime.daemonState = clone
	sessions := make([]*cloudSession, 0, len(runtime.cloudSessions))
	if clone.GetState() != cloudv1.DaemonState_DAEMON_STATE_ACTIVE {
		for _, session := range runtime.cloudSessions {
			sessions = append(sessions, session)
		}
	}
	runtime.lifecycleMu.Unlock()

	for _, session := range sessions {
		session.cancel()
	}
	for _, session := range sessions {
		select {
		case <-session.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if clone.GetState() == cloudv1.DaemonState_DAEMON_STATE_DELETED {
		if runtime.config.AccessStore == nil {
			return errors.New("client access store is unavailable")
		}
		if runtime.config.RecordPath == "" {
			return errors.New("Cloud enrollment record path is unavailable")
		}
		// Revoke account-attested grants first and delete the enrollment record
		// last. The record is the only way this daemon can reconnect and retry a
		// partially failed DELETED transition after a crash or Store failure.
		revokedGrantIDs, err := runtime.config.AccessStore.RevokeAllByOrigin(remoteauth.GrantOriginAccountAttested)
		if err != nil {
			return err
		}
		runtime.notifyGrantRevoked(revokedGrantIDs)
		if err := runtime.config.AccessStore.DisableManagedCloudRoute(); err != nil {
			return err
		}
		if err := DeleteRecord(runtime.config.RecordPath); err != nil {
			return err
		}
		runtime.lifecycleMu.Lock()
		runtime.enrollmentDeleted = true
		runtime.lifecycleMu.Unlock()
	}
	return nil
}

func (runtime *Runtime) beginCloudSession(parent context.Context, sessionID string, peers *sync.WaitGroup) (context.Context, *cloudSession, error) {
	runtime.lifecycleMu.Lock()
	defer runtime.lifecycleMu.Unlock()
	if !runtime.cloudActiveLocked() {
		return nil, nil, errors.New("pool Cloud access is not active")
	}
	if runtime.cloudSessions[sessionID] != nil || runtime.cloudClosingSessions[sessionID] != nil {
		return nil, nil, errors.New("pool Cloud session ID is already active or closing")
	}
	limit := runtime.config.MaxCloudSessions
	if limit <= 0 {
		limit = defaultMaxCloudSessions
	}
	// Detached peers retain their slot until their real finalizer returns.
	if len(runtime.cloudSessions)+len(runtime.cloudClosingSessions) >= limit {
		return nil, nil, errCloudSessionCapacity
	}
	ctx, cancel := context.WithCancel(parent)
	session := &cloudSession{cancel: cancel, done: make(chan struct{})}
	peers.Add(1)
	runtime.cloudSessions[sessionID] = session
	return ctx, session, nil
}

func waitWorkerCompletion(done <-chan struct{}, count int, timeout time.Duration) bool {
	if count <= 0 {
		return true
	}
	if timeout <= 0 {
		timeout = defaultSessionCleanupTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for remaining := count; remaining > 0; remaining-- {
		select {
		case <-done:
		case <-timer.C:
			return false
		}
	}
	return true
}

func (runtime *Runtime) waitCloudSessions(timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = defaultSessionCleanupTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		runtime.lifecycleMu.Lock()
		sessions := make([]*cloudSession, 0, len(runtime.cloudSessions))
		for _, session := range runtime.cloudSessions {
			sessions = append(sessions, session)
		}
		runtime.lifecycleMu.Unlock()
		if len(sessions) == 0 {
			return true
		}
		for _, session := range sessions {
			select {
			case <-session.done:
			case <-timer.C:
				return false
			}
		}
	}
}

func (runtime *Runtime) detachCloudSessions() int {
	runtime.lifecycleMu.Lock()
	sessions := make(map[string]*cloudSession, len(runtime.cloudSessions))
	for sessionID, session := range runtime.cloudSessions {
		sessions[sessionID] = session
		delete(runtime.cloudSessions, sessionID)
		if runtime.cloudClosingSessions == nil {
			runtime.cloudClosingSessions = make(map[string]*cloudSession)
		}
		runtime.cloudClosingSessions[sessionID] = session
	}
	runtime.lifecycleMu.Unlock()
	for _, session := range sessions {
		// The WebRTC owner already received cancellation. Keep a closing tombstone
		// until its real callback arrives so the same session ID cannot be reused.
		session.cancel()
	}
	return len(sessions)
}

func (runtime *Runtime) finishCloudSession(sessionID string, session *cloudSession, peers *sync.WaitGroup) {
	session.once.Do(func() {
		session.cancel()
		runtime.lifecycleMu.Lock()
		if runtime.cloudSessions[sessionID] == session {
			delete(runtime.cloudSessions, sessionID)
		}
		if runtime.cloudClosingSessions[sessionID] == session {
			delete(runtime.cloudClosingSessions, sessionID)
		}
		runtime.lifecycleMu.Unlock()
		close(session.done)
		peers.Done()
	})
}

func (runtime *Runtime) cloudActive() bool {
	runtime.lifecycleMu.Lock()
	defer runtime.lifecycleMu.Unlock()
	return runtime.cloudActiveLocked()
}

func (runtime *Runtime) cloudActiveLocked() bool {
	return runtime.readyConnectionID != "" && runtime.daemonState != nil &&
		runtime.daemonState.GetState() == cloudv1.DaemonState_DAEMON_STATE_ACTIVE &&
		runtime.lifecycleAck == runtime.daemonState.GetStateRevision()
}

func (runtime *Runtime) markAgentReady(connectionID string) {
	runtime.recordConnectionFailure(nil)
	runtime.lifecycleMu.Lock()
	runtime.readyConnectionID = connectionID
	runtime.lifecycleAck = 0
	runtime.lifecycleMu.Unlock()
	runtime.agentReadyAt.Store(time.Now().UnixNano())
	runtime.agentReadySequence.Add(1)
}

func (runtime *Runtime) clearAgentReady(connectionID string) {
	runtime.lifecycleMu.Lock()
	if runtime.readyConnectionID == connectionID {
		runtime.readyConnectionID = ""
		runtime.lifecycleAck = 0
	}
	runtime.lifecycleMu.Unlock()
}

func (runtime *Runtime) markLifecycleAcknowledged(connectionID string, revision uint64) {
	runtime.lifecycleMu.Lock()
	if runtime.readyConnectionID == connectionID && runtime.daemonState != nil && runtime.daemonState.GetStateRevision() == revision {
		runtime.lifecycleAck = revision
	}
	runtime.lifecycleMu.Unlock()
}

func (runtime *Runtime) daemonDeleted() bool {
	runtime.lifecycleMu.Lock()
	defer runtime.lifecycleMu.Unlock()
	return runtime.daemonState != nil && runtime.daemonState.GetState() == cloudv1.DaemonState_DAEMON_STATE_DELETED && runtime.enrollmentDeleted
}

func (runtime *Runtime) allowsCloudAccess(clientPublicKey []byte, mode cloudv1.CloudClientAccessMode, pairingClaimDigest []byte, now time.Time) bool {
	if runtime == nil || !runtime.cloudActive() || runtime.config.AccessStore == nil || len(clientPublicKey) != ed25519.PublicKeySize {
		return false
	}
	publicKey := ed25519.PublicKey(clientPublicKey)
	switch mode {
	case cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY:
		return len(pairingClaimDigest) == 0 && runtime.config.AccessStore.AllowsClientPublicKey(publicKey, now)
	case cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_PAIRING:
		return runtime.config.AccessStore.AllowsPairingClaimDigest(pairingClaimDigest, publicKey, now)
	case cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_ACCOUNT:
		// Account admission is deliberately independent of a long-lived
		// CloudRouteGrant: the first same-account connection has none yet. Edge
		// only relays signaling after this precheck; AccountOpen inside the
		// DataChannel re-verifies the attestation, account, and daemon binding.
		return len(pairingClaimDigest) == 0 && runtime.config.Account != nil
	default:
		return false
	}
}

func cloudAccessRejection(mode cloudv1.CloudClientAccessMode) (string, string) {
	switch mode {
	case cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY:
		return "CLIENT_REVOKED", "client access is not active"
	case cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_ACCOUNT:
		return "ACCOUNT_ADMISSION_UNAVAILABLE", "same-account Cloud admission is not available"
	default:
		return "PAIRING_CLAIM_INVALID", "pairing claim is not active"
	}
}

func cloneEnrollmentRecord(record EnrollmentRecord) EnrollmentRecord {
	record.DaemonBinding = append([]byte(nil), record.DaemonBinding...)
	record.EdgeLocator = append([]byte(nil), record.EdgeLocator...)
	return record
}

func (runtime *Runtime) currentRecord() EnrollmentRecord {
	runtime.recordMu.RLock()
	defer runtime.recordMu.RUnlock()
	return cloneEnrollmentRecord(runtime.record)
}

func (runtime *Runtime) replaceRecord(record EnrollmentRecord) {
	runtime.recordMu.Lock()
	runtime.record = cloneEnrollmentRecord(record)
	runtime.recordMu.Unlock()
	runtime.clearLegacyEdge()
	select {
	case runtime.recordChanges <- struct{}{}:
	default:
	}
}

func (runtime *Runtime) activeRecord() (EnrollmentRecord, error) {
	runtime.lifecycleMu.Lock()
	defer runtime.lifecycleMu.Unlock()
	if !runtime.cloudActiveLocked() {
		return EnrollmentRecord{}, errors.New("Cloud pairing requires an active Edge connection")
	}
	return runtime.currentRecord(), nil
}

func (runtime *Runtime) issueCloudRouteGrant(clientPublicKey ed25519.PublicKey, product uint32, issuedAt, expiresAt time.Time) ([]byte, []byte, error) {
	record, err := runtime.activeRecord()
	if err != nil {
		return nil, nil, err
	}
	return runtime.signCloudRouteGrant(record, clientPublicKey, product, issuedAt, expiresAt)
}

// issueAccountCloudRouteGrant signs AccountOpen route material from the
// persisted enrollment record. It deliberately does not require an active
// AgentGateway or a cloudActiveLocked() lifecycle acknowledgement: Cloud quota or
// an offline Edge degrades only the Cloud route, never local account grants.
func (runtime *Runtime) issueAccountCloudRouteGrant(clientPublicKey ed25519.PublicKey, product uint32, issuedAt, expiresAt time.Time) ([]byte, []byte, error) {
	return runtime.signCloudRouteGrant(runtime.currentRecord(), clientPublicKey, product, issuedAt, expiresAt)
}

func (runtime *Runtime) signCloudRouteGrant(record EnrollmentRecord, clientPublicKey ed25519.PublicKey, product uint32, issuedAt, expiresAt time.Time) ([]byte, []byte, error) {
	if strings.TrimSpace(record.DaemonID) == "" || len(record.EdgeLocator) == 0 {
		return nil, nil, errors.New("Cloud enrollment record is unavailable for CloudRouteGrant")
	}
	locator := &cloudv1.EdgeLocator{}
	if err := proto.Unmarshal(record.EdgeLocator, locator); err != nil || strings.TrimSpace(locator.GetEdgeId()) == "" ||
		strings.TrimSpace(locator.GetPublicEndpoint()) == "" || strings.TrimSpace(locator.GetServerName()) == "" || len(locator.GetCaCertificatePem()) == 0 {
		return nil, nil, errors.New("Cloud enrollment Edge locator is invalid for CloudRouteGrant")
	}
	clientProduct := cloudv1.ClientProduct(product)
	if clientProduct == cloudv1.ClientProduct_CLIENT_PRODUCT_UNSPECIFIED || clientProduct > cloudv1.ClientProduct_CLIENT_PRODUCT_DESKTOP_GUI {
		return nil, nil, errors.New("CloudRouteGrant client product is invalid")
	}
	grantProduct := clientProduct
	if clientProduct == cloudv1.ClientProduct_CLIENT_PRODUCT_CLI {
		grantProduct = cloudv1.ClientProduct_CLIENT_PRODUCT_UNSPECIFIED
	}
	claims := &cloudv1.CloudRouteGrantClaims{GrantId: uuid.NewString(), DaemonId: record.DaemonID, ClientPublicKey: append([]byte(nil), clientPublicKey...), Product: grantProduct, IssuedAt: timestamppb.New(issuedAt.UTC())}
	if !expiresAt.IsZero() {
		claims.ExpiresAt = timestamppb.New(expiresAt.UTC())
	}
	envelope, err := ticket.SignCloudRouteGrant(runtime.config.Identity, claims)
	if err != nil {
		return nil, nil, err
	}
	grant, err := proto.MarshalOptions{Deterministic: true}.Marshal(envelope)
	return grant, append([]byte(nil), record.EdgeLocator...), err
}

func (runtime *Runtime) managedPairingBootstrap() (*remoteauthpb.PairingManagedRouteSeed, error) {
	record, err := runtime.activeRecord()
	if err != nil {
		return nil, err
	}
	locator := &cloudv1.EdgeLocator{}
	if err := proto.Unmarshal(record.EdgeLocator, locator); err != nil {
		return nil, errors.New("pool Cloud runtime Edge locator is invalid")
	}
	caFingerprint, err := securetransport.EdgeCACertificateDERFingerprint(locator.GetCaCertificatePem())
	if err != nil {
		return nil, err
	}
	return &remoteauthpb.PairingManagedRouteSeed{
		DaemonId: record.DaemonID, EdgeId: locator.GetEdgeId(), PublicEndpoint: locator.GetPublicEndpoint(), ServerName: locator.GetServerName(),
		CaCertificateDerSha256: caFingerprint,
	}, nil
}

func (runtime *Runtime) refreshBinding(ctx context.Context) error {
	runtime.operationMu.Lock()
	defer runtime.operationMu.Unlock()
	_, err := runtime.refreshBindingRequest(ctx, nil, false, "", 0, true)
	return err
}

func (runtime *Runtime) maintainBinding(ctx context.Context) {
	retryDelay := runtime.config.BindingRefreshMinimum
	if retryDelay <= 0 {
		retryDelay = 10 * time.Second
	}
	for ctx.Err() == nil {
		delay := runtime.bindingRefreshDelay(runtime.now())
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-runtime.recordChanges:
				timer.Stop()
				continue
			case <-timer.C:
			}
		}
		previousEdgeID := runtime.currentRecordEdgeID()
		_, err := runtime.reselect(ctx, false, "", 0, true, false, "")
		if err == nil {
			retryDelay = runtime.config.BindingRefreshMinimum
			if runtime.daemonDeleted() {
				runtime.interruptActiveAttempt()
				return
			}
			if currentEdgeID := runtime.currentRecordEdgeID(); currentEdgeID != "" && currentEdgeID != previousEdgeID {
				runtime.interruptActiveAttempt()
			}
			continue
		}
		timer := time.NewTimer(retryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-runtime.recordChanges:
			timer.Stop()
			continue
		case <-timer.C:
		}
		if retryDelay < time.Hour {
			retryDelay *= 2
			if retryDelay > time.Hour {
				retryDelay = time.Hour
			}
		}
	}
}

func (runtime *Runtime) bindingRefreshDelay(now time.Time) time.Duration {
	record := runtime.currentRecord()
	envelope := &cloudv1.SignedEnvelope{}
	claims := &cloudv1.DaemonBindingClaims{}
	if proto.Unmarshal(record.DaemonBinding, envelope) != nil || proto.Unmarshal(envelope.GetPayload(), claims) != nil || claims.GetExpiresAt() == nil || claims.GetExpiresAt().CheckValid() != nil {
		return 0
	}
	refreshBefore := runtime.config.BindingRefreshBefore
	if refreshBefore <= 0 {
		refreshBefore = defaultBindingRefreshBefore
	}
	deadline := claims.GetExpiresAt().AsTime().Add(-refreshBefore)
	if !now.Before(deadline) {
		return 0
	}
	return deadline.Sub(now)
}

func (runtime *Runtime) now() time.Time {
	if runtime.config.Now != nil {
		return runtime.config.Now().UTC()
	}
	return time.Now().UTC()
}

func (runtime *Runtime) refreshBindingRequest(ctx context.Context, measurements []*cloudv1.DaemonEdgeMeasurement, changePreference bool, preferredEdgeID string, expectedPreferenceRevision uint64, persistBinding bool) (*cloudv1.DaemonEdgeSelection, error) {
	record := runtime.currentRecord()
	var roots *x509.CertPool
	if len(runtime.config.ControllerCAPEM) != 0 {
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(runtime.config.ControllerCAPEM) {
			return nil, errors.New("Cloud Controller CA certificate is invalid")
		}
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13, ServerName: runtime.config.ControllerServerName, RootCAs: roots}
	connection, err := netpath.NewGRPCClient(runtime.config.ControllerAddress, credentials.NewTLS(tlsConfig))
	if err != nil {
		return nil, err
	}
	defer connection.Close()
	rpcCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		timeout := runtime.config.ConnectAttemptTimeout
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		var cancel context.CancelFunc
		rpcCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	client := cloudv1.NewEnrollmentServiceClient(connection)
	challenge, err := client.BeginDaemonBindingRefresh(rpcCtx, &cloudv1.BeginDaemonBindingRefreshRequest{DaemonId: record.DaemonID})
	if err != nil {
		return nil, err
	}
	proof, err := remoteauth.SignDeviceIdentityProof(runtime.config.Identity, challenge.GetChallenge())
	if err != nil {
		return nil, err
	}
	completed, err := client.CompleteDaemonBindingRefresh(rpcCtx, &cloudv1.CompleteDaemonBindingRefreshRequest{ChallengeId: challenge.GetChallengeId(), DeviceProof: proof, EdgeMeasurements: measurements, ChangePreference: changePreference, PreferredEdgeId: strings.TrimSpace(preferredEdgeID), ExpectedPreferenceRevision: expectedPreferenceRevision})
	if err != nil {
		return nil, err
	}
	pool := completed.GetDaemon()
	if pool == nil || pool.GetDaemonId() != record.DaemonID || pool.GetAccountId() != record.AccountID ||
		pool.GetDeviceId() != runtime.config.Identity.DeviceID || pool.GetDeviceFingerprint() != runtime.config.Identity.Fingerprint {
		return nil, errors.New("pool binding refresh identity is invalid")
	}
	state := &cloudv1.DaemonStateRecord{DaemonId: pool.GetDaemonId(), State: pool.GetState(), StateRevision: pool.GetStateRevision()}
	if pool.GetState() == cloudv1.DaemonState_DAEMON_STATE_DELETED {
		if completed.GetDaemonBinding() != nil || completed.GetEdgeLocator() != nil {
			return nil, errors.New("deleted pool binding refresh returned route material")
		}
		return completed.GetEdgeSelection(), runtime.applyDaemonState(ctx, state)
	}
	if completed.GetDaemonBinding() == nil || completed.GetEdgeLocator() == nil {
		return nil, errors.New("pool binding refresh response is incomplete")
	}
	bindingClaims := &cloudv1.DaemonBindingClaims{}
	if err := proto.Unmarshal(completed.GetDaemonBinding().GetPayload(), bindingClaims); err != nil ||
		bindingClaims.GetDeviceId() != runtime.config.Identity.DeviceID || !ed25519.PublicKey(bindingClaims.GetDevicePublicKey()).Equal(runtime.config.Identity.PublicKey) {
		return nil, errors.New("pool binding refresh identity is invalid")
	}
	if !persistBinding {
		return completed.GetEdgeSelection(), runtime.applyDaemonState(ctx, state)
	}
	binding, err := proto.MarshalOptions{Deterministic: true}.Marshal(completed.GetDaemonBinding())
	if err != nil {
		return nil, err
	}
	locatorPayload, err := proto.MarshalOptions{Deterministic: true}.Marshal(completed.GetEdgeLocator())
	if err != nil {
		return nil, err
	}
	updated := EnrollmentRecord{
		Version: recordVersion, DaemonID: record.DaemonID, AccountID: record.AccountID, DisplayName: pool.GetDisplayName(),
		DaemonBinding: binding, EdgeLocator: locatorPayload, EnrolledAt: record.EnrolledAt,
		AccountAttestationPublicKey: append([]byte(nil), completed.GetAccountAttestationPublicKey()...),
		AccountAttestationKeyID:     strings.TrimSpace(completed.GetAccountAttestationKeyId()),
	}
	if err := updated.Validate(); err != nil {
		return nil, err
	}
	if runtime.config.RecordPath == "" {
		return nil, errors.New("Cloud enrollment record path is unavailable")
	}
	runtime.recordPersistMu.Lock()
	// Read the cursor under the same serialization used by revocation cursor
	// persistence so a concurrent binding refresh cannot roll it back.
	updated.AccountRevocationSeq = runtime.currentRecord().AccountRevocationSeq
	if err := SaveRecord(runtime.config.RecordPath, updated); err != nil {
		runtime.recordPersistMu.Unlock()
		return nil, err
	}
	runtime.replaceRecord(updated)
	runtime.recordPersistMu.Unlock()
	return completed.GetEdgeSelection(), runtime.applyDaemonState(ctx, state)
}

// EdgeSelection probes every currently advertised Edge and returns the Controller's final ranking.
func (runtime *Runtime) EdgeSelection(ctx context.Context) (*cloudv1.DaemonEdgeSelection, error) {
	return runtime.reselect(ctx, false, "", 0, false, false, "")
}

// PreferEdge persists a soft preference, probes candidates, and reconnects the Cloud control stream.
func (runtime *Runtime) PreferEdge(ctx context.Context, edgeID string, expectedRevision uint64) (*cloudv1.DaemonEdgeSelection, error) {
	if expectedRevision == 0 {
		return nil, errors.New("Edge preference revision is required")
	}
	return runtime.reselect(ctx, true, strings.TrimSpace(edgeID), expectedRevision, true, true, "")
}

// ReselectEdge keeps the current preference and immediately probes/reconnects without restarting the pool.
func (runtime *Runtime) ReselectEdge(ctx context.Context) (*cloudv1.DaemonEdgeSelection, error) {
	return runtime.reselect(ctx, false, "", 0, true, true, "")
}

func (runtime *Runtime) reselect(ctx context.Context, changePreference bool, preferredEdgeID string, expectedRevision uint64, persistBinding, reconnect bool, failedEdgeID string) (*cloudv1.DaemonEdgeSelection, error) {
	runtime.operationMu.Lock()
	defer runtime.operationMu.Unlock()
	selection, err := runtime.refreshBindingRequest(ctx, nil, changePreference, preferredEdgeID, expectedRevision, false)
	if err != nil {
		return nil, err
	}
	if runtime.daemonDeleted() {
		return selection, nil
	}
	if selection == nil {
		return nil, errors.New("pool Edge selection is unavailable")
	}
	runtime.reportEdgeCandidates(selection.GetCandidates())
	measurements := runtime.probeEdges(ctx, selection.GetCandidates())
	measurements = markEdgeMeasurementUnreachable(measurements, failedEdgeID)
	runtime.reportEdgeMeasurements(selection.GetCandidates(), measurements)
	selection, err = runtime.refreshBindingRequest(ctx, measurements, false, "", 0, persistBinding)
	if err != nil {
		return nil, err
	}
	if runtime.daemonDeleted() {
		return selection, nil
	}
	if selection == nil {
		return nil, errors.New("pool Edge selection result is unavailable")
	}
	runtime.reportEdgeRanking(selection)
	if reconnect {
		runtime.interruptActiveAttempt()
	}
	return proto.Clone(selection).(*cloudv1.DaemonEdgeSelection), nil
}

func (runtime *Runtime) reportEdgeCandidates(candidates []*cloudv1.DaemonEdgeCandidate) {
	if runtime.config.Logger == nil {
		return
	}
	runtime.config.Logger.Info("anytty cloud Edge candidates", "count", len(candidates))
	for _, candidate := range candidates {
		locator := candidate.GetLocator()
		runtime.config.Logger.Info("anytty cloud Edge candidate", "edge_id", locator.GetEdgeId(), "edge_name", locator.GetName(), "edge_region", locator.GetRegion(), "endpoint", locator.GetPublicEndpoint(), "online", candidate.GetOnline(), "eligible", candidate.GetEligible())
	}
}

func (runtime *Runtime) reportEdgeMeasurements(candidates []*cloudv1.DaemonEdgeCandidate, measurements []*cloudv1.DaemonEdgeMeasurement) {
	if runtime.config.Logger == nil {
		return
	}
	locators := make(map[string]*cloudv1.EdgeLocator, len(candidates))
	for _, candidate := range candidates {
		if locator := candidate.GetLocator(); locator != nil {
			locators[locator.GetEdgeId()] = locator
		}
	}
	for _, measurement := range measurements {
		locator := locators[measurement.GetEdgeId()]
		runtime.config.Logger.Info("anytty cloud Edge measurement", "edge_id", measurement.GetEdgeId(), "edge_name", locator.GetName(), "edge_region", locator.GetRegion(), "reachable", measurement.GetReachable(), "latency_ms", measurement.GetConnectLatencyMs(), "failure_rate", measurement.GetConnectionFailureRate(), "samples", measurement.GetSampleCount())
	}
}

func (runtime *Runtime) reportEdgeRanking(selection *cloudv1.DaemonEdgeSelection) {
	if runtime.config.Logger == nil {
		return
	}
	for index, candidate := range selection.GetCandidates() {
		locator := candidate.GetLocator()
		measurement := candidate.GetMeasurement()
		runtime.config.Logger.Info("anytty cloud Edge ranking", "rank", index+1, "edge_id", locator.GetEdgeId(), "edge_name", locator.GetName(), "edge_region", locator.GetRegion(), "score", candidate.GetScore(), "latency_ms", measurement.GetConnectLatencyMs(), "failure_rate", measurement.GetConnectionFailureRate(), "status", candidate.GetStatus())
	}
	runtime.config.Logger.Info("anytty cloud Edge selected", "edge_id", selection.GetSelectedEdgeId())
}

func (runtime *Runtime) currentRecordEdgeID() string {
	record := runtime.currentRecord()
	locator := &cloudv1.EdgeLocator{}
	if err := proto.Unmarshal(record.EdgeLocator, locator); err != nil {
		return ""
	}
	return locator.GetEdgeId()
}

func markEdgeMeasurementUnreachable(measurements []*cloudv1.DaemonEdgeMeasurement, edgeID string) []*cloudv1.DaemonEdgeMeasurement {
	edgeID = strings.TrimSpace(edgeID)
	if edgeID == "" {
		return measurements
	}
	now := timestamppb.Now()
	for _, measurement := range measurements {
		if measurement.GetEdgeId() != edgeID {
			continue
		}
		measurement.Reachable = false
		measurement.ConnectLatencyMs = 0
		measurement.ConnectionFailureRate = 1
		if measurement.SampleCount == 0 {
			measurement.SampleCount = 1
		}
		measurement.MeasuredAt = now
		return measurements
	}
	return append(measurements, &cloudv1.DaemonEdgeMeasurement{
		EdgeId: edgeID, Reachable: false, ConnectionFailureRate: 1, SampleCount: 1, MeasuredAt: now,
	})
}

func (runtime *Runtime) probeEdges(ctx context.Context, candidates []*cloudv1.DaemonEdgeCandidate) []*cloudv1.DaemonEdgeMeasurement {
	return probeEdgeCandidates(ctx, candidates)
}

func probeEdgeCandidates(ctx context.Context, candidates []*cloudv1.DaemonEdgeCandidate) []*cloudv1.DaemonEdgeMeasurement {
	result := make([]*cloudv1.DaemonEdgeMeasurement, len(candidates))
	var workers sync.WaitGroup
	limit := make(chan struct{}, 4)
	for index, candidate := range candidates {
		index, locator := index, candidate.GetLocator()
		if locator == nil || !shouldProbeEdgeCandidate(candidate) {
			continue
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			select {
			case <-ctx.Done():
				return
			case limit <- struct{}{}:
			}
			defer func() { <-limit }()
			result[index] = probeEdge(ctx, locator)
		}()
	}
	workers.Wait()
	compact := make([]*cloudv1.DaemonEdgeMeasurement, 0, len(result))
	for _, value := range result {
		if value != nil {
			compact = append(compact, value)
		}
	}
	return compact
}

func shouldProbeEdgeCandidate(candidate *cloudv1.DaemonEdgeCandidate) bool {
	if candidate.GetEligible() {
		return true
	}
	return candidate.GetOnline() && (candidate.GetPreferred() || candidate.GetCurrent())
}

func probeEdge(parent context.Context, locator *cloudv1.EdgeLocator) *cloudv1.DaemonEdgeMeasurement {
	const samples = 3
	var success int
	var latency time.Duration
	for range samples {
		started := time.Now()
		probeCtx, cancel := context.WithTimeout(parent, 2*time.Second)
		roots := x509.NewCertPool()
		validCA := roots.AppendCertsFromPEM(locator.GetCaCertificatePem())
		if validCA {
			connection, err := netpath.NewGRPCClient(locator.GetPublicEndpoint(), credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: locator.GetServerName()}))
			if err == nil {
				_, err = grpc_health_v1.NewHealthClient(connection).Check(probeCtx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
				_ = connection.Close()
			}
			if err == nil {
				success++
				latency += time.Since(started)
			}
		}
		cancel()
		if parent.Err() != nil {
			break
		}
	}
	latencyMS := uint32(0)
	if success > 0 {
		latencyMS = uint32(math.Round(float64(latency/time.Duration(success)) / float64(time.Millisecond)))
	}
	return &cloudv1.DaemonEdgeMeasurement{EdgeId: locator.GetEdgeId(), Reachable: success > 0, ConnectLatencyMs: latencyMS, ConnectionFailureRate: float64(samples-success) / samples, SampleCount: samples, MeasuredAt: timestamppb.Now()}
}

func (runtime *Runtime) setActiveAttempt(id string, cancel context.CancelFunc) {
	runtime.attemptMu.Lock()
	runtime.activeAttemptID, runtime.activeCancel = id, cancel
	runtime.attemptMu.Unlock()
}

func (runtime *Runtime) clearActiveAttempt(id string) {
	runtime.attemptMu.Lock()
	if runtime.activeAttemptID == id {
		runtime.activeAttemptID, runtime.activeCancel = "", nil
	}
	runtime.attemptMu.Unlock()
}

func (runtime *Runtime) interruptActiveAttempt() {
	runtime.attemptMu.Lock()
	cancel := runtime.activeCancel
	runtime.attemptMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Enroll 使用一次性 code 和现有 DeviceIdentity 完成 challenge，并返回可持久化最小记录。
func Enroll(ctx context.Context, controllerAddress, controllerServerName, code string, tlsConfig *tls.Config, identity remoteauth.Identity) (EnrollmentRecord, error) {
	return EnrollWithProgress(ctx, controllerAddress, controllerServerName, code, tlsConfig, identity, nil)
}

// EnrollWithProgress reports the public candidate, measurement, and ranking stages.
func EnrollWithProgress(ctx context.Context, controllerAddress, controllerServerName, code string, tlsConfig *tls.Config, identity remoteauth.Identity, report EnrollmentProgressFunc) (EnrollmentRecord, error) {
	if err := identity.Validate(); err != nil {
		return EnrollmentRecord{}, err
	}
	if tlsConfig == nil {
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS13, ServerName: controllerServerName}
	} else {
		tlsConfig = tlsConfig.Clone()
	}
	connection, err := netpath.NewGRPCClient(strings.TrimSpace(controllerAddress), credentials.NewTLS(tlsConfig))
	if err != nil {
		return EnrollmentRecord{}, err
	}
	defer connection.Close()
	client := cloudv1.NewEnrollmentServiceClient(connection)
	reportEnrollmentProgress(report, EnrollmentProgress{Stage: EnrollmentProgressDiscovering})
	challenge, err := client.BeginDaemonEnrollment(ctx, &cloudv1.BeginDaemonEnrollmentRequest{EnrollmentCode: strings.TrimSpace(code), DeviceId: identity.DeviceID, DeviceFingerprint: identity.Fingerprint, DevicePublicKey: append([]byte(nil), identity.PublicKey...)})
	if err != nil {
		return EnrollmentRecord{}, err
	}
	identityChallenge := challenge.GetIdentityChallenge()
	if identityChallenge == nil || len(challenge.GetEdgeCandidates()) == 0 {
		return EnrollmentRecord{}, errors.New("pool enrollment challenge has no Edge candidates")
	}
	candidates := cloneEdgeCandidates(challenge.GetEdgeCandidates())
	reportEnrollmentProgress(report, EnrollmentProgress{Stage: EnrollmentProgressCandidates, Candidates: candidates})
	reportEnrollmentProgress(report, EnrollmentProgress{Stage: EnrollmentProgressMeasuring, Candidates: candidates})
	measurements := probeEdgeCandidates(ctx, challenge.GetEdgeCandidates())
	if len(measurements) != len(challenge.GetEdgeCandidates()) {
		if err := ctx.Err(); err != nil {
			return EnrollmentRecord{}, err
		}
		return EnrollmentRecord{}, errors.New("pool enrollment could not measure every Edge candidate")
	}
	reportEnrollmentProgress(report, EnrollmentProgress{Stage: EnrollmentProgressMeasured, Candidates: candidates, Measurements: cloneEdgeMeasurements(measurements)})
	proof, err := remoteauth.SignDeviceIdentityProof(identity, identityChallenge.GetChallenge())
	if err != nil {
		return EnrollmentRecord{}, err
	}
	reportEnrollmentProgress(report, EnrollmentProgress{Stage: EnrollmentProgressSelecting, Candidates: candidates, Measurements: cloneEdgeMeasurements(measurements)})
	completed, err := client.CompleteDaemonEnrollment(ctx, &cloudv1.CompleteDaemonEnrollmentRequest{ChallengeId: identityChallenge.GetChallengeId(), DeviceProof: proof, EdgeMeasurements: measurements})
	if err != nil {
		return EnrollmentRecord{}, err
	}
	if completed.GetDaemon() == nil || completed.GetDaemonBinding() == nil || completed.GetEdgeLocator() == nil || completed.GetEdgeSelection() == nil {
		return EnrollmentRecord{}, errors.New("pool enrollment response is incomplete")
	}
	if completed.GetEdgeSelection().GetSelectedEdgeId() != completed.GetEdgeLocator().GetEdgeId() {
		return EnrollmentRecord{}, errors.New("pool enrollment selection does not match the selected Edge")
	}
	reportEnrollmentProgress(report, EnrollmentProgress{Stage: EnrollmentProgressSelected, Selection: proto.Clone(completed.GetEdgeSelection()).(*cloudv1.DaemonEdgeSelection), SelectedEdge: proto.Clone(completed.GetEdgeLocator()).(*cloudv1.EdgeLocator)})
	binding, err := proto.MarshalOptions{Deterministic: true}.Marshal(completed.GetDaemonBinding())
	if err != nil {
		return EnrollmentRecord{}, err
	}
	locator, err := proto.MarshalOptions{Deterministic: true}.Marshal(completed.GetEdgeLocator())
	if err != nil {
		return EnrollmentRecord{}, err
	}
	record := EnrollmentRecord{
		Version: recordVersion, DaemonID: completed.GetDaemon().GetDaemonId(), AccountID: completed.GetDaemon().GetAccountId(), DisplayName: completed.GetDaemon().GetDisplayName(),
		DaemonBinding: binding, EdgeLocator: locator, EnrolledAt: time.Now().UTC(),
		DaemonCount: completed.GetDaemonCount(), DaemonLimit: completed.GetDaemonLimit(),
	}
	if err := record.Validate(); err != nil {
		return EnrollmentRecord{}, err
	}
	return record, nil
}

func reportEnrollmentProgress(report EnrollmentProgressFunc, progress EnrollmentProgress) {
	if report != nil {
		report(progress)
	}
}

func cloneEdgeCandidates(values []*cloudv1.DaemonEdgeCandidate) []*cloudv1.DaemonEdgeCandidate {
	result := make([]*cloudv1.DaemonEdgeCandidate, 0, len(values))
	for _, value := range values {
		if value != nil {
			result = append(result, proto.Clone(value).(*cloudv1.DaemonEdgeCandidate))
		}
	}
	return result
}

func cloneEdgeMeasurements(values []*cloudv1.DaemonEdgeMeasurement) []*cloudv1.DaemonEdgeMeasurement {
	result := make([]*cloudv1.DaemonEdgeMeasurement, 0, len(values))
	for _, value := range values {
		if value != nil {
			result = append(result, proto.Clone(value).(*cloudv1.DaemonEdgeMeasurement))
		}
	}
	return result
}

// EnrollLocal 加载 pool 已有 DeviceIdentity、完成注册并原子保存最小 Cloud record。
func EnrollLocal(ctx context.Context, controllerAddress, controllerServerName, code, identityDirectory, recordPath string) (EnrollmentRecord, error) {
	return EnrollLocalWithProgress(ctx, controllerAddress, controllerServerName, code, identityDirectory, recordPath, nil)
}

// EnrollLocalWithProgress enrolls the local identity and reports public routing stages.
func EnrollLocalWithProgress(ctx context.Context, controllerAddress, controllerServerName, code, identityDirectory, recordPath string, report EnrollmentProgressFunc) (EnrollmentRecord, error) {
	identity, err := remoteauth.LoadOrCreateLocalIdentity(identityDirectory)
	if err != nil {
		return EnrollmentRecord{}, err
	}
	record, err := EnrollWithProgress(ctx, controllerAddress, controllerServerName, code, &tls.Config{MinVersion: tls.VersionTLS13, ServerName: controllerServerName}, identity, report)
	if err != nil {
		return EnrollmentRecord{}, err
	}
	if err := SaveRecord(recordPath, record); err != nil {
		return EnrollmentRecord{}, err
	}
	return record, nil
}
