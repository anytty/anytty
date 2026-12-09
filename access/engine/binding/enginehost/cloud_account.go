package enginehost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	"github.com/anytty/anytty/access/engine/binding"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/proto/access/bindingpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
)

const (
	defaultCloudControllerOrigin = "https://cloud.anytty.com"
	appStateKeyCloudAccount      = "cloud_account_session"
	appStateKeyAccountRefs       = "cloud_account_refs"
	appStateKeySelfRelay         = "self_relay_config"
	cloudLogoutRemoteTimeout     = 5 * time.Second
	maxBackupEdgeLocators        = 8
	selfRelaySchemaVersion       = 1
)

type storedSelfRelayConfig struct {
	Version  int    `json:"version"`
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint,omitempty"`
	Token    string `json:"token,omitempty"`
}

// GetCloudAccountStatus returns the local Cloud account session projection and
// count of synced Cloud endpoints without performing network calls or blocking
// behind an in-flight device sync.
func (host *Host) GetCloudAccountStatus(ctx context.Context, _ *bindingpb.CloudAccountStatusGetRequest) (*bindingpb.CloudAccountStatusResult, error) {
	session, found, malformed, err := host.loadCloudSession(ctx)
	if err != nil {
		return nil, err
	}
	if !found || malformed || session.Expired(host.options.Now().UTC()) {
		return &bindingpb.CloudAccountStatusResult{SignedIn: false}, nil
	}
	return host.buildCloudAccountStatus(ctx, session)
}

// StartCloudAccountLogin begins an explicit browser-approved Device Code login.
func (host *Host) StartCloudAccountLogin(ctx context.Context, request *bindingpb.CloudAccountLoginStartRequest) (*bindingpb.CloudAccountLoginStartResult, error) {
	origin := host.resolveCloudOrigin(request.GetControllerOrigin())
	client, err := account.NewClientWithHTTP(origin, host.options.AccountHTTPClient)
	if err != nil {
		return nil, err
	}
	deviceName := strings.TrimSpace(request.GetDeviceName())
	if deviceName == "" {
		deviceName = host.options.ClientName
	}
	begin, err := client.BeginDeviceLogin(ctx, &cloudv1.BeginDeviceLoginRequest{
		DeviceName:    deviceName,
		ClientVersion: host.options.ClientName,
	})
	if err != nil {
		return nil, err
	}
	verificationURI := strings.TrimSpace(begin.GetVerificationUri())
	if err := validateVerificationURI(verificationURI); err != nil {
		return nil, err
	}
	var expiresAtUnixMs int64
	if begin.GetExpiresAt() != nil {
		expiresAtUnixMs = begin.GetExpiresAt().AsTime().UTC().UnixMilli()
	}
	intervalSeconds := uint32(begin.GetIntervalSeconds())
	if intervalSeconds == 0 {
		intervalSeconds = 5
	}
	return &bindingpb.CloudAccountLoginStartResult{
		DeviceCode:       begin.GetDeviceCode(),
		UserCode:         begin.GetUserCode(),
		VerificationUri:  verificationURI,
		ExpiresAtUnixMs:  expiresAtUnixMs,
		IntervalSeconds:  intervalSeconds,
		ControllerOrigin: origin,
	}, nil
}

// PollCloudAccountLogin checks one Device Code poll result. On approval it
// cleans up any prior different account's Cloud-synced routes/credentials
// before persisting the new session.
func (host *Host) PollCloudAccountLogin(ctx context.Context, request *bindingpb.CloudAccountLoginPollRequest) (*bindingpb.CloudAccountLoginPollResult, error) {
	deviceCode := strings.TrimSpace(request.GetDeviceCode())
	if deviceCode == "" {
		return nil, fmt.Errorf("device_code is required")
	}
	origin := host.resolveCloudOrigin(request.GetControllerOrigin())
	client, err := account.NewClientWithHTTP(origin, host.options.AccountHTTPClient)
	if err != nil {
		return nil, err
	}
	response, err := client.PollDeviceLogin(ctx, deviceCode)
	if err != nil {
		return nil, err
	}
	intervalSeconds := uint32(0)
	if response.GetIntervalSeconds() > 0 {
		intervalSeconds = uint32(response.GetIntervalSeconds())
	}
	switch response.GetStatus() {
	case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_PENDING:
		return &bindingpb.CloudAccountLoginPollResult{
			Status:          "pending",
			IntervalSeconds: intervalSeconds,
		}, nil
	case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_SLOW_DOWN:
		if intervalSeconds == 0 {
			intervalSeconds = 5
		}
		return &bindingpb.CloudAccountLoginPollResult{
			Status:          "slow_down",
			IntervalSeconds: intervalSeconds,
		}, nil
	case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_DENIED:
		return &bindingpb.CloudAccountLoginPollResult{Status: "denied"}, nil
	case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_EXPIRED:
		return &bindingpb.CloudAccountLoginPollResult{Status: "expired"}, nil
	case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_APPROVED:
		session, err := account.SessionFromDevicePoll(origin, response, host.options.Now().UTC())
		if err != nil {
			return nil, err
		}
		status, err := host.commitCloudSession(ctx, session)
		if err != nil {
			return nil, err
		}
		return &bindingpb.CloudAccountLoginPollResult{
			Status:  "approved",
			Account: status,
		}, nil
	default:
		return nil, fmt.Errorf("cloud Controller returned an unknown Device Code status %q", response.GetStatus().String())
	}
}

// LoginCloudAccountWithPassword performs native Email + Password login,
// isolating any prior different or malformed account before persisting the
// new session. Passwords are never logged or persisted.
func (host *Host) LoginCloudAccountWithPassword(ctx context.Context, request *bindingpb.CloudAccountPasswordLoginRequest) (*bindingpb.CloudAccountPasswordLoginResult, error) {
	login := strings.TrimSpace(request.GetLogin())
	password := request.GetPassword()
	if login == "" || password == "" {
		return nil, fmt.Errorf("email and password are required")
	}
	origin := host.resolveCloudOrigin(request.GetControllerOrigin())
	client, err := account.NewClientWithHTTP(origin, host.options.AccountHTTPClient)
	if err != nil {
		return nil, err
	}
	response, err := client.LoginWithPassword(ctx, login, password)
	if err != nil {
		return nil, err
	}
	session, err := account.SessionFromLogin(origin, response, host.options.Now().UTC())
	if err != nil {
		return nil, err
	}
	status, err := host.commitCloudSession(ctx, session)
	if err != nil {
		return nil, err
	}
	return &bindingpb.CloudAccountPasswordLoginResult{Account: status}, nil
}

// ApproveCloudDeviceLogin approves or denies a pending CLI/desktop Device Code
// login using the currently signed-in account session (refreshing the access
// token first when expired). accountMu is never held across the approve RPC.
func (host *Host) ApproveCloudDeviceLogin(ctx context.Context, request *bindingpb.CloudAccountDeviceApproveRequest) (*bindingpb.CloudAccountDeviceApproveResult, error) {
	userCode := strings.ToUpper(strings.TrimSpace(request.GetUserCode()))
	if userCode == "" {
		return nil, fmt.Errorf("user_code is required")
	}

	session, acctClient, err := host.activeCloudSession(ctx)
	if err != nil {
		return nil, err
	}

	if err := acctClient.ApproveDeviceLogin(ctx, session.AccessToken, userCode, request.GetAllow()); err != nil {
		return nil, err
	}
	return &bindingpb.CloudAccountDeviceApproveResult{Approved: request.GetAllow()}, nil
}

func (host *Host) activeCloudSession(ctx context.Context) (account.Session, *account.Client, error) {
	host.accountMu.Lock()
	defer host.accountMu.Unlock()

	session, found, malformed, err := host.loadCloudSession(ctx)
	if err != nil {
		return account.Session{}, nil, err
	}
	now := host.options.Now().UTC()
	if !found || malformed || session.Expired(now) {
		return account.Session{}, nil, fmt.Errorf("not signed in to AnyTTY Cloud")
	}
	acctClient, err := account.NewClientWithHTTP(session.ControllerOrigin, host.options.AccountHTTPClient)
	if err != nil {
		return account.Session{}, nil, err
	}
	if session.AccessExpired(now) {
		refreshed, refreshErr := account.RefreshSession(ctx, acctClient, session, now)
		if refreshErr != nil {
			return account.Session{}, nil, fmt.Errorf("refresh Cloud account session: %w", refreshErr)
		}
		if saveErr := host.saveCloudSession(ctx, refreshed); saveErr != nil {
			return account.Session{}, nil, saveErr
		}
		session = refreshed
	}
	return session, acctClient, nil
}

func (host *Host) sessionMatchesLocked(ctx context.Context, accountID, controllerOrigin string) bool {
	session, found, malformed, err := host.loadCloudSession(ctx)
	if err != nil || !found || malformed || session.Expired(host.options.Now().UTC()) {
		return false
	}
	return session.Profile.AccountID == accountID && session.ControllerOrigin == controllerOrigin
}

func (host *Host) commitCloudSession(ctx context.Context, session account.Session) (*bindingpb.CloudAccountStatusResult, error) {
	host.accountMu.Lock()
	existing, hasExisting, malformed, loadErr := host.loadCloudSession(ctx)
	if loadErr != nil {
		host.accountMu.Unlock()
		return nil, fmt.Errorf("load existing cloud account session: %w", loadErr)
	}
	if hasExisting && (malformed || existing.Profile.AccountID != session.Profile.AccountID || existing.ControllerOrigin != session.ControllerOrigin) {
		report, cleanupErr := host.cleanupAccountStateLocked(ctx)
		if cleanupErr != nil {
			host.accountMu.Unlock()
			return nil, fmt.Errorf("clean up previous account before switching: %w", cleanupErr)
		}
		host.disconnectAffectedEndpoints(ctx, report)
		_ = host.deleteAppState(ctx, appStateKeyAccountRefs)
	}
	if err := host.saveCloudSession(ctx, session); err != nil {
		host.accountMu.Unlock()
		return nil, err
	}
	host.lastOfflineDevices.Store(0)
	host.accountMu.Unlock()

	return host.buildCloudAccountStatus(ctx, session)
}

// LogoutCloudAccount revokes the remote session (best-effort), cleans up all
// Cloud-account-synced routes and credentials while preserving offline QR/LAN
// pairings, disconnects live pooled sessions for removed/modified Cloud
// endpoints, and then removes the stored account session.
func (host *Host) LogoutCloudAccount(ctx context.Context, request *bindingpb.CloudAccountLogoutRequest) (*bindingpb.CloudAccountLogoutResult, error) {
	host.accountMu.Lock()
	defer host.accountMu.Unlock()

	session, found, malformed, _ := host.loadCloudSession(ctx)
	if found && !malformed && strings.TrimSpace(session.AccessToken) != "" {
		if client, err := account.NewClientWithHTTP(session.ControllerOrigin, host.options.AccountHTTPClient); err == nil {
			revokeCtx, cancel := context.WithTimeout(ctx, cloudLogoutRemoteTimeout)
			_ = client.Logout(revokeCtx, session.AccessToken, request.GetAllSessions())
			cancel()
		}
	}

	report, err := host.cleanupAccountStateLocked(ctx)
	if err != nil {
		return nil, err
	}
	host.disconnectAffectedEndpoints(ctx, report)
	if err := host.deleteAppState(ctx, appStateKeyCloudAccount); err != nil {
		return nil, err
	}
	_ = host.deleteAppState(ctx, appStateKeyAccountRefs)
	host.lastOfflineDevices.Store(0)

	return &bindingpb.CloudAccountLogoutResult{
		RemovedRoutes:      uint32(report.RemovedRoutes),
		RemovedEndpoints:   uint32(len(report.RemovedEndpoints)),
		RemovedCredentials: uint32(len(report.RemovedCredentials)),
	}, nil
}

// SyncCloudAccountDevices performs idempotent pre-sync of all online devices
// in the signed-in Cloud account, storing permanent offline credentials and
// backup Edge locators in the platform secure store and endpoint registry.
//
// syncMu serializes overlapping sync operations without holding accountMu
// across network I/O, so short account operations (such as ApproveCloudDeviceLogin)
// are never blocked by slow device syncs.
func (host *Host) SyncCloudAccountDevices(ctx context.Context, _ *bindingpb.CloudAccountDevicesSyncRequest) (*bindingpb.CloudAccountDevicesSyncResult, error) {
	host.syncMu.Lock()
	defer host.syncMu.Unlock()

	session, acctClient, err := host.activeCloudSession(ctx)
	if err != nil {
		return nil, err
	}
	expectedAccountID := session.Profile.AccountID
	expectedOrigin := session.ControllerOrigin

	edgeClient := host.options.AccountSyncCloud
	if edgeClient == nil {
		edgeClient, err = cloudclient.NewEdgeClient(cloudclient.Config{
			BootID:          host.cloudBootID,
			SoftwareVersion: host.options.ClientName,
			TransportPool:   host.cloudTransports,
		})
		if err != nil {
			return nil, err
		}
	}

	displayNames := make(map[string]string)
	listDaemons := func(callCtx context.Context, accessToken string) (*cloudv1.ListDaemonsResponse, error) {
		resp, listErr := acctClient.ListDaemons(callCtx, accessToken)
		if listErr != nil {
			return nil, listErr
		}
		for _, managed := range resp.GetDaemons() {
			if managed == nil || managed.GetDaemon() == nil {
				continue
			}
			id := strings.TrimSpace(managed.GetDaemon().GetDaemonId())
			if id == "" {
				continue
			}
			name := strings.TrimSpace(managed.GetDaemon().GetDisplayName())
			if name == "" {
				name = id
			}
			displayNames[id] = name
		}
		return resp, nil
	}

	backend := &platformAccountCredentialBackend{
		host:              host,
		expectedAccountID: expectedAccountID,
		expectedOrigin:    expectedOrigin,
	}
	report, err := accountpairing.SyncAccountDevices(ctx, accountpairing.SyncOptions{
		Account:           acctClient,
		AccessToken:       session.AccessToken,
		Product:           host.accountSyncProduct(),
		CredentialBackend: backend,
		Cloud:             edgeClient,
		Now:               host.options.Now,
		ListDaemons:       listDaemons,
		Bootstrap:         host.options.AccountSyncBootstrap,
		LoadRegistry:      host.accountLoadRegistry(ctx),
		UpdateRegistry:    host.accountUpdateRegistryForAccount(expectedAccountID, expectedOrigin),
	})
	if err != nil {
		return nil, err
	}

	host.accountMu.Lock()
	stillSameAccount := host.sessionMatchesLocked(ctx, expectedAccountID, expectedOrigin)
	if stillSameAccount {
		host.lastOfflineDevices.Store(uint32(len(report.OfflineDaemonIDs)))
	}
	host.accountMu.Unlock()
	if !stillSameAccount {
		return nil, fmt.Errorf("cloud account session changed during device sync")
	}

	alreadySynced := make(map[string]struct{}, len(report.AlreadySyncedDaemonIDs))
	for _, id := range report.AlreadySyncedDaemonIDs {
		alreadySynced[id] = struct{}{}
	}

	result := &bindingpb.CloudAccountDevicesSyncResult{
		OfflineCount: uint32(len(report.OfflineDaemonIDs)),
		FailedCount:  uint32(len(report.Failed)),
	}
	for _, daemonID := range report.PairedDaemonIDs {
		status := "paired"
		if _, existing := alreadySynced[daemonID]; existing {
			status = "already_synced"
			result.AlreadySyncedCount++
		} else {
			result.PairedCount++
		}
		result.Devices = append(result.Devices, &bindingpb.CloudAccountSyncedDevice{
			DaemonId:    daemonID,
			EndpointId:  string(report.EndpointIDs[daemonID]),
			DisplayName: displayNames[daemonID],
			Status:      status,
		})
	}
	for _, daemonID := range report.OfflineDaemonIDs {
		result.Devices = append(result.Devices, &bindingpb.CloudAccountSyncedDevice{
			DaemonId:    daemonID,
			DisplayName: displayNames[daemonID],
			Status:      "offline",
		})
	}
	for _, failure := range report.Failed {
		errMsg := ""
		if failure.Err != nil {
			errMsg = failure.Err.Error()
		}
		result.Devices = append(result.Devices, &bindingpb.CloudAccountSyncedDevice{
			DaemonId:     failure.DaemonID,
			DisplayName:  displayNames[failure.DaemonID],
			Status:       "failed",
			ErrorMessage: errMsg,
		})
	}
	return result, nil
}

// GetSelfRelayConfig returns the single optional self-hosted relay config.
func (host *Host) GetSelfRelayConfig(ctx context.Context, _ *bindingpb.SelfRelayConfigGetRequest) (*bindingpb.SelfRelayConfigResult, error) {
	payload, found, err := host.loadAppState(ctx, appStateKeySelfRelay)
	if err != nil {
		return nil, err
	}
	if !found || len(bytes.TrimSpace(payload)) == 0 {
		return &bindingpb.SelfRelayConfigResult{Config: &bindingpb.SelfRelayConfig{}}, nil
	}
	var stored storedSelfRelayConfig
	if err := json.Unmarshal(payload, &stored); err != nil {
		return &bindingpb.SelfRelayConfigResult{Config: &bindingpb.SelfRelayConfig{}}, nil
	}
	return &bindingpb.SelfRelayConfigResult{
		Config: &bindingpb.SelfRelayConfig{
			Enabled:  stored.Enabled,
			Endpoint: strings.TrimSpace(stored.Endpoint),
			Token:    strings.TrimSpace(stored.Token),
		},
	}, nil
}

// SetSelfRelayConfig validates and persists a single optional self-hosted relay endpoint.
func (host *Host) SetSelfRelayConfig(ctx context.Context, request *bindingpb.SelfRelayConfigSetRequest) (*bindingpb.SelfRelayConfigResult, error) {
	cfg := request.GetConfig()
	if cfg == nil {
		return nil, fmt.Errorf("self-hosted relay config is required")
	}
	enabled := cfg.GetEnabled()
	ep := strings.TrimSpace(cfg.GetEndpoint())
	token := strings.TrimSpace(cfg.GetToken())

	if ep != "" {
		if err := validateSelfRelayEndpoint(ep); err != nil {
			return nil, err
		}
	}
	if enabled && ep == "" {
		return nil, fmt.Errorf("self-hosted relay endpoint is required when enabled")
	}

	if !enabled && ep == "" && token == "" {
		if err := host.deleteAppState(ctx, appStateKeySelfRelay); err != nil {
			return nil, err
		}
		return &bindingpb.SelfRelayConfigResult{
			Config: &bindingpb.SelfRelayConfig{},
		}, nil
	}

	payload, err := json.Marshal(storedSelfRelayConfig{
		Version:  selfRelaySchemaVersion,
		Enabled:  enabled,
		Endpoint: ep,
		Token:    token,
	})
	if err != nil {
		return nil, fmt.Errorf("encode self-hosted relay config: %w", err)
	}
	if err := host.storeAppState(ctx, appStateKeySelfRelay, payload); err != nil {
		return nil, err
	}
	return &bindingpb.SelfRelayConfigResult{
		Config: &bindingpb.SelfRelayConfig{
			Enabled:  enabled,
			Endpoint: ep,
			Token:    token,
		},
	}, nil
}

func validateSelfRelayEndpoint(raw string) error {
	if strings.ContainsAny(raw, ",;\t\r\n ") {
		return fmt.Errorf("self-hosted relay supports only a single endpoint")
	}
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.User != nil || strings.TrimSpace(parsed.Hostname()) == "" ||
			parsed.Path != "" || parsed.RawPath != "" ||
			parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("self-hosted relay endpoint must be host:port or http(s)://host:port")
		}
		if strings.HasSuffix(parsed.Host, ":") {
			return fmt.Errorf("self-hosted relay port is missing")
		}
		if port := parsed.Port(); port != "" {
			if err := validatePortString(port); err != nil {
				return err
			}
		}
		return nil
	}
	if strings.ContainsAny(raw, "/?#@") {
		return fmt.Errorf("self-hosted relay endpoint must be host:port or http(s)://host:port")
	}
	hostPart, portPart, err := net.SplitHostPort(raw)
	if err != nil || strings.TrimSpace(hostPart) == "" {
		return fmt.Errorf("self-hosted relay endpoint must be host:port or http(s)://host:port")
	}
	return validatePortString(portPart)
}

func validateVerificationURI(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || strings.TrimSpace(parsed.Hostname()) == "" {
		return fmt.Errorf("cloud verification URI is invalid")
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "https":
		return nil
	case "http":
		hostname := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
		if hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1" {
			return nil
		}
		return fmt.Errorf("cloud verification URI must use https outside loopback")
	default:
		return fmt.Errorf("cloud verification URI must use https")
	}
}

func validatePortString(port string) error {
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return fmt.Errorf("self-hosted relay port must be between 1 and 65535")
	}
	return nil
}

func (host *Host) resolveCloudOrigin(requested string) string {
	if trimmed := strings.TrimSpace(requested); trimmed != "" {
		return strings.TrimRight(trimmed, "/")
	}
	if trimmed := strings.TrimSpace(host.options.DefaultCloudOrigin); trimmed != "" {
		return strings.TrimRight(trimmed, "/")
	}
	return defaultCloudControllerOrigin
}

func (host *Host) accountSyncProduct() cloudv1.ClientProduct {
	if validCloudProduct(host.options.CloudProduct) {
		return host.options.CloudProduct
	}
	return cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID
}

func (host *Host) buildCloudAccountStatus(ctx context.Context, session account.Session) (*bindingpb.CloudAccountStatusResult, error) {
	syncedCount, err := host.countSyncedCloudEndpoints(ctx)
	if err != nil {
		return nil, err
	}
	return &bindingpb.CloudAccountStatusResult{
		SignedIn:           true,
		AccountId:          session.Profile.AccountID,
		Email:              session.Profile.Email,
		DisplayName:        session.Profile.DisplayName,
		ControllerOrigin:   session.ControllerOrigin,
		SyncedDeviceCount:  syncedCount,
		OfflineDeviceCount: host.lastOfflineDevices.Load(),
	}, nil
}

func (host *Host) disconnectAffectedEndpoints(ctx context.Context, report accountpairing.CleanupReport) {
	seen := make(map[endpoint.EndpointID]struct{}, len(report.RemovedEndpoints)+len(report.AffectedEndpoints))
	disconnectFn := host.disconnectEndpointFn
	if disconnectFn == nil {
		disconnectFn = host.DisconnectEndpoint
	}
	for _, list := range [][]endpoint.EndpointID{report.RemovedEndpoints, report.AffectedEndpoints} {
		for _, epID := range list {
			if epID == "" {
				continue
			}
			if _, dup := seen[epID]; dup {
				continue
			}
			seen[epID] = struct{}{}
			disconnectCtx, cancel := context.WithTimeout(ctx, cloudLogoutRemoteTimeout)
			_ = disconnectFn(disconnectCtx, epID)
			cancel()
		}
	}
}

func (host *Host) countSyncedCloudEndpoints(ctx context.Context) (uint32, error) {
	host.registryMu.Lock()
	defer host.registryMu.Unlock()
	registry, err := host.loadRegistryLocked(ctx)
	if err != nil {
		return 0, err
	}
	var count uint32
	for _, ep := range registry.Endpoints {
		for _, route := range ep.Routes {
			if route.Source == endpoint.SourceCloud || strings.HasPrefix(strings.TrimSpace(route.CredentialRef), "account-") {
				count++
				break
			}
		}
	}
	return count, nil
}

func (host *Host) cleanupAccountStateLocked(ctx context.Context) (accountpairing.CleanupReport, error) {
	backend := &platformAccountCredentialBackend{host: host}
	return accountpairing.CleanupAccountState(ctx, accountpairing.CleanupOptions{
		CredentialBackend: backend,
		UpdateRegistry:    host.accountUpdateRegistry(),
	})
}

func (host *Host) accountLoadRegistry(ctx context.Context) accountpairing.LoadRegistryFunc {
	return func(_ string) (endpoint.Registry, error) {
		host.registryMu.Lock()
		defer host.registryMu.Unlock()
		current, err := host.loadRegistryLocked(ctx)
		if err != nil {
			return endpoint.Registry{}, err
		}
		return cloneRegistry(current)
	}
}

func (host *Host) accountUpdateRegistry() accountpairing.UpdateRegistryFunc {
	return func(ctx context.Context, _ string, _ bool, mutate func(endpoint.Registry) (endpoint.Registry, error)) (endpoint.Registry, error) {
		host.registryMu.Lock()
		defer host.registryMu.Unlock()
		current, err := host.loadRegistryLocked(ctx)
		if err != nil {
			return endpoint.Registry{}, err
		}
		working, err := cloneRegistry(current)
		if err != nil {
			return endpoint.Registry{}, err
		}
		next, err := mutate(working)
		if err != nil {
			return endpoint.Registry{}, err
		}
		next, err = next.Normalize()
		if err != nil {
			return endpoint.Registry{}, err
		}
		if _, err := host.storeRegistryLocked(ctx, next, nil); err != nil {
			return endpoint.Registry{}, err
		}
		return cloneRegistry(next)
	}
}

func (host *Host) accountUpdateRegistryForAccount(expectedAccountID, expectedOrigin string) accountpairing.UpdateRegistryFunc {
	base := host.accountUpdateRegistry()
	return func(ctx context.Context, path string, create bool, mutate func(endpoint.Registry) (endpoint.Registry, error)) (endpoint.Registry, error) {
		host.accountMu.Lock()
		defer host.accountMu.Unlock()
		if !host.sessionMatchesLocked(ctx, expectedAccountID, expectedOrigin) {
			return endpoint.Registry{}, fmt.Errorf("cloud account session changed during device sync")
		}
		return base(ctx, path, create, mutate)
	}
}

func (host *Host) loadCloudSession(ctx context.Context) (account.Session, bool, bool, error) {
	payload, found, err := host.loadAppState(ctx, appStateKeyCloudAccount)
	if err != nil {
		return account.Session{}, false, false, err
	}
	if !found || len(bytes.TrimSpace(payload)) == 0 {
		return account.Session{}, false, false, nil
	}
	var session account.Session
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&session); err != nil {
		return account.Session{}, true, true, nil
	}
	if err := session.Validate(); err != nil {
		return account.Session{}, true, true, nil
	}
	return session, true, false, nil
}

func (host *Host) saveCloudSession(ctx context.Context, session account.Session) error {
	if err := session.Validate(); err != nil {
		return err
	}
	payload, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode cloud account session: %w", err)
	}
	return host.storeAppState(ctx, appStateKeyCloudAccount, payload)
}

func (host *Host) loadAppState(ctx context.Context, key string) ([]byte, bool, error) {
	response, err := host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_AppStateLoad{
			AppStateLoad: &bindingpb.AppStateLoadRequest{Key: key},
		},
	})
	if err != nil {
		return nil, false, err
	}
	if err := platformResponseError(response); err != nil {
		return nil, false, err
	}
	loaded := response.GetAppState()
	if loaded == nil || !loaded.GetFound() {
		return nil, false, nil
	}
	return append([]byte(nil), loaded.GetPayload()...), true, nil
}

func (host *Host) storeAppState(ctx context.Context, key string, payload []byte) error {
	response, err := host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_AppStateStore{
			AppStateStore: &bindingpb.AppStateStoreRequest{
				Key:     key,
				Payload: append([]byte(nil), payload...),
				Delete:  false,
			},
		},
	})
	if err != nil {
		return err
	}
	return platformResponseError(response)
}

func (host *Host) deleteAppState(ctx context.Context, key string) error {
	response, err := host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_AppStateStore{
			AppStateStore: &bindingpb.AppStateStoreRequest{
				Key:    key,
				Delete: true,
			},
		},
	})
	if err != nil {
		return err
	}
	return platformResponseError(response)
}

func (host *Host) loadTrackedAccountRefs(ctx context.Context) ([]string, error) {
	payload, found, err := host.loadAppState(ctx, appStateKeyAccountRefs)
	if err != nil || !found || len(bytes.TrimSpace(payload)) == 0 {
		return nil, err
	}
	var refs []string
	if err := json.Unmarshal(payload, &refs); err != nil {
		return nil, nil
	}
	return refs, nil
}

func (host *Host) trackAccountCredentialRef(ctx context.Context, ref string) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return
	}
	host.refsMu.Lock()
	defer host.refsMu.Unlock()
	refs, err := host.loadTrackedAccountRefs(ctx)
	if err != nil {
		return
	}
	for _, existing := range refs {
		if existing == ref {
			return
		}
	}
	refs = append(refs, ref)
	sort.Strings(refs)
	if payload, err := json.Marshal(refs); err == nil {
		_ = host.storeAppState(ctx, appStateKeyAccountRefs, payload)
	}
}

func (host *Host) untrackAccountCredentialRef(ctx context.Context, ref string) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return
	}
	host.refsMu.Lock()
	defer host.refsMu.Unlock()
	refs, err := host.loadTrackedAccountRefs(ctx)
	if err != nil || len(refs) == 0 {
		return
	}
	filtered := make([]string, 0, len(refs))
	for _, existing := range refs {
		if existing != ref {
			filtered = append(filtered, existing)
		}
	}
	if len(filtered) == 0 {
		_ = host.deleteAppState(ctx, appStateKeyAccountRefs)
		return
	}
	if payload, err := json.Marshal(filtered); err == nil {
		_ = host.storeAppState(ctx, appStateKeyAccountRefs, payload)
	}
}

// platformAccountCredentialBackend adapts the mobile PlatformBroker secure
// credential store to accountpairing.CredentialBackend without ever exporting
// private keys across the platform boundary.
type platformAccountCredentialBackend struct {
	host              *Host
	expectedAccountID string
	expectedOrigin    string
}

func (backend *platformAccountCredentialBackend) LoadOrCreateIdentity(ctx context.Context, ref, endpointID string) (remoteauth.ClientAccessCredential, error) {
	if backend.expectedAccountID != "" {
		backend.host.accountMu.Lock()
		defer backend.host.accountMu.Unlock()
		if !backend.host.sessionMatchesLocked(ctx, backend.expectedAccountID, backend.expectedOrigin) {
			return remoteauth.ClientAccessCredential{}, fmt.Errorf("cloud account session changed during device sync")
		}
	}
	backend.host.trackAccountCredentialRef(ctx, ref)
	response, err := backend.host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_CredentialPrepare{
			CredentialPrepare: &bindingpb.CredentialPrepareRequest{
				EndpointId:    endpointID,
				CredentialRef: ref,
			},
		},
	})
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	record, err := platformCredential(response)
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	return credentialFromPlatformRecord(record)
}

func (backend *platformAccountCredentialBackend) Signer(_ context.Context, ref string, identity remoteauth.ClientAccessIdentity) (remoteauth.ClientAccessSigner, error) {
	if err := identity.ValidatePublic(); err != nil {
		return nil, err
	}
	return platformSigner{
		broker:        backend.host.options.Broker,
		credentialRef: ref,
		identity:      identity,
	}, nil
}

func (backend *platformAccountCredentialBackend) Resolve(ctx context.Context, ref, endpointID string) (remoteauth.ClientAccessCredential, error) {
	if strings.TrimSpace(endpointID) == "" {
		return remoteauth.ClientAccessCredential{}, errors.New("platform credential resolve requires endpoint_id")
	}
	response, err := backend.host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_CredentialResolve{
			CredentialResolve: &bindingpb.CredentialResolveRequest{
				EndpointId:    endpointID,
				CredentialRef: ref,
			},
		},
	})
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	record, err := platformCredential(response)
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	return credentialFromPlatformRecord(record)
}

func (backend *platformAccountCredentialBackend) BindAccountGrant(ctx context.Context, ref, endpointID, grant, deviceFingerprint string, cloudRouteGrant, cloudEdgeLocator, accountRoute []byte, now time.Time) (remoteauth.ClientAccessCredential, error) {
	if backend.expectedAccountID != "" {
		backend.host.accountMu.Lock()
		defer backend.host.accountMu.Unlock()
		if !backend.host.sessionMatchesLocked(ctx, backend.expectedAccountID, backend.expectedOrigin) {
			return remoteauth.ClientAccessCredential{}, fmt.Errorf("cloud account session changed during device sync")
		}
	}
	if _, err := remoteauth.Verify(grant, deviceFingerprint, now, nil); err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	var existingBackups [][]byte
	if existing, err := backend.Resolve(ctx, ref, endpointID); err == nil {
		existingBackups = existing.BackupCloudEdgeLocators
	}
	response, err := backend.host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_CredentialBind{
			CredentialBind: &bindingpb.CredentialBindRequest{
				EndpointId:              endpointID,
				CredentialRef:           ref,
				CapabilityGrant:         grant,
				CloudRouteGrant:         append([]byte(nil), cloudRouteGrant...),
				CloudEdgeLocator:        append([]byte(nil), cloudEdgeLocator...),
				BackupCloudEdgeLocators: cloneByteSlices(existingBackups),
				AccountRoute:            append([]byte(nil), accountRoute...),
			},
		},
	})
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	record, err := platformCredential(response)
	if err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	return credentialFromPlatformRecord(record)
}

func (backend *platformAccountCredentialBackend) UpdateBackupCloudEdgeLocators(ctx context.Context, ref, endpointID string, locators [][]byte) error {
	existing, err := backend.Resolve(ctx, ref, endpointID)
	if err != nil {
		return err
	}
	sanitized := sanitizeBackupLocators(locators)
	response, err := backend.host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_CredentialBind{
			CredentialBind: &bindingpb.CredentialBindRequest{
				EndpointId:              endpointID,
				CredentialRef:           ref,
				CapabilityGrant:         existing.CapabilityGrant,
				CloudRouteGrant:         append([]byte(nil), existing.CloudRouteGrant...),
				CloudEdgeLocator:        append([]byte(nil), existing.CloudEdgeLocator...),
				BackupCloudEdgeLocators: sanitized,
				AccountRoute:            append([]byte(nil), existing.AccountRoute...),
			},
		},
	})
	if err != nil {
		return err
	}
	_, err = platformCredential(response)
	return err
}

func (backend *platformAccountCredentialBackend) ListRefs(ctx context.Context) ([]string, error) {
	return backend.host.loadTrackedAccountRefs(ctx)
}

func (backend *platformAccountCredentialBackend) Delete(ctx context.Context, ref string) error {
	response, err := backend.host.options.Broker.Exchange(ctx, &bindingpb.PlatformRequest{
		Request: &bindingpb.PlatformRequest_CredentialDelete{
			CredentialDelete: &bindingpb.CredentialDeleteRequest{CredentialRef: ref},
		},
	})
	if err != nil {
		return err
	}
	if err := platformResponseError(response); err != nil {
		return err
	}
	backend.host.untrackAccountCredentialRef(ctx, ref)
	return nil
}

func credentialFromPlatformRecord(record *bindingpb.CredentialRecord) (remoteauth.ClientAccessCredential, error) {
	identity := remoteauth.ClientAccessIdentity{
		EndpointID:  record.GetEndpointId(),
		Fingerprint: record.GetKeyFingerprint(),
		PublicKey:   append(ed25519.PublicKey(nil), record.GetPublicKey()...),
	}
	if err := identity.ValidatePublic(); err != nil {
		return remoteauth.ClientAccessCredential{}, err
	}
	return remoteauth.ClientAccessCredential{
		Version:                 3,
		EndpointID:              record.GetEndpointId(),
		Identity:                identity,
		CapabilityGrant:         record.GetCapabilityGrant(),
		CloudRouteGrant:         append([]byte(nil), record.GetCloudRouteGrant()...),
		CloudEdgeLocator:        append([]byte(nil), record.GetCloudEdgeLocator()...),
		BackupCloudEdgeLocators: cloneByteSlices(record.GetBackupCloudEdgeLocators()),
		AccountRoute:            append([]byte(nil), record.GetAccountRoute()...),
		UpdatedAt:               time.Now().UTC(),
	}, nil
}

func cloneByteSlices(input [][]byte) [][]byte {
	if len(input) == 0 {
		return nil
	}
	out := make([][]byte, 0, len(input))
	for _, item := range input {
		if len(item) == 0 {
			continue
		}
		out = append(out, append([]byte(nil), item...))
	}
	return out
}

func sanitizeBackupLocators(locators [][]byte) [][]byte {
	if len(locators) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(locators))
	out := make([][]byte, 0, min(len(locators), maxBackupEdgeLocators))
	for _, raw := range locators {
		if len(raw) == 0 {
			continue
		}
		key := string(raw)
		if edge, err := cloudclient.DecodeEdgeLocator(raw); err == nil && strings.TrimSpace(edge.GetEdgeId()) != "" {
			key = "edge:" + strings.TrimSpace(edge.GetEdgeId())
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, append([]byte(nil), raw...))
		if len(out) >= maxBackupEdgeLocators {
			break
		}
	}
	return out
}

var _ binding.CloudAccountHost = (*Host)(nil)
var _ binding.SelfRelayConfigHost = (*Host)(nil)
var _ accountpairing.CredentialBackend = (*platformAccountCredentialBackend)(nil)
