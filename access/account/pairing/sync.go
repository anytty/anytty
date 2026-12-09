package accountpairing

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/access/account"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/google/uuid"
)

const (
	defaultSyncPerDeviceTimeout = 5 * time.Second
	defaultSyncMaxConcurrency   = 3
	maxSyncBackupEdgeLocators   = 8
)

// SyncOptions configures a non-blocking background pre-sync of same-account
// online devices. It calls ListDaemons once, pairs online peers idempotently,
// and caches distinct account Edge locators as backup failover targets.
type SyncOptions struct {
	Account            *account.Client
	AccessToken        string
	LocalDaemonID      string   // optional: skips this machine's own daemon
	SkipDaemonIDs      []string // optional: additional daemon IDs to skip (e.g. in-flight interactive pair)
	Product            cloudv1.ClientProduct
	Credentials        *remoteauth.CredentialStore
	CredentialBackend  CredentialBackend
	RegistryPath       string
	Cloud              *cloudclient.Client // Edge-only client
	Now                func() time.Time
	PerDeviceTimeout   time.Duration // defaults to 5s
	MaxConcurrency     int           // defaults to 3
	ListDaemons        ListDaemonsFunc
	RequestAttestation RequestAttestationFunc
	Bootstrap          BootstrapFunc
	LoadRegistry       LoadRegistryFunc
	UpdateRegistry     UpdateRegistryFunc
}

// SyncDeviceError records one online device whose pre-sync attempt failed
// without aborting the rest of the account sync.
type SyncDeviceError struct {
	DaemonID string
	Err      error
}

// SyncReport summarizes one SyncAccountDevices run.
type SyncReport struct {
	TotalDaemons           int
	PairedDaemonIDs        []string
	AlreadySyncedDaemonIDs []string
	SkippedDaemonIDs       []string
	OfflineDaemonIDs       []string
	Failed                 []SyncDeviceError
	BackupEdgeCount        int
	EndpointIDs            map[string]endpoint.EndpointID
}

// SyncAccountDevices lists all daemons in the signed-in account once, collects
// distinct valid Edge locators across the account as Controller-outage backup
// locators, and idempotently pairs every other active online daemon.
//
// Offline, inactive, and self daemons are recorded in the report without
// failing the sync. Already-paired devices reuse their existing credentials
// without requesting a new attestation, while still refreshing cached backup
// Edge locators.
func SyncAccountDevices(ctx context.Context, opts SyncOptions) (SyncReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	credentials := resolveCredentialBackend(opts.CredentialBackend, opts.Credentials)
	if credentials == nil {
		return SyncReport{}, errors.New("account sync requires a client credential store")
	}
	if opts.Product < cloudv1.ClientProduct_CLIENT_PRODUCT_TUI || opts.Product > cloudv1.ClientProduct_CLIENT_PRODUCT_DESKTOP_GUI {
		return SyncReport{}, errors.New("account sync requires an official client product")
	}
	listDaemons := opts.ListDaemons
	if listDaemons == nil {
		if opts.Account == nil {
			return SyncReport{}, errors.New("account sync requires an account client")
		}
		listDaemons = opts.Account.ListDaemons
	}
	perDeviceTimeout := opts.PerDeviceTimeout
	if perDeviceTimeout <= 0 {
		perDeviceTimeout = defaultSyncPerDeviceTimeout
	}
	maxConcurrency := opts.MaxConcurrency
	if maxConcurrency <= 0 {
		maxConcurrency = defaultSyncMaxConcurrency
	}

	response, err := listDaemons(ctx, strings.TrimSpace(opts.AccessToken))
	if err != nil {
		return SyncReport{}, fmt.Errorf("list Cloud daemons: %w", err)
	}
	daemons := response.GetDaemons()
	backupLocators := collectBackupEdgeLocators(daemons)
	report := SyncReport{
		TotalDaemons:    len(daemons),
		BackupEdgeCount: len(backupLocators),
		EndpointIDs:     make(map[string]endpoint.EndpointID),
	}

	localDaemonID := strings.TrimSpace(opts.LocalDaemonID)
	skipSet := make(map[string]struct{}, len(opts.SkipDaemonIDs)+1)
	if localDaemonID != "" {
		skipSet[localDaemonID] = struct{}{}
	}
	for _, id := range opts.SkipDaemonIDs {
		if id = strings.TrimSpace(id); id != "" {
			skipSet[id] = struct{}{}
		}
	}
	onlineTargets := make([]*cloudv1.ManagedDaemon, 0, len(daemons))
	seenDaemonIDs := make(map[string]struct{}, len(daemons))
	for _, managed := range daemons {
		if managed == nil || managed.GetDaemon() == nil {
			continue
		}
		daemonID := strings.TrimSpace(managed.GetDaemon().GetDaemonId())
		if daemonID == "" {
			continue
		}
		if _, dup := seenDaemonIDs[daemonID]; dup {
			continue
		}
		seenDaemonIDs[daemonID] = struct{}{}
		if _, skipped := skipSet[daemonID]; skipped {
			report.SkippedDaemonIDs = append(report.SkippedDaemonIDs, daemonID)
			continue
		}
		if managed.GetDaemon().GetState() != cloudv1.DaemonState_DAEMON_STATE_ACTIVE {
			report.SkippedDaemonIDs = append(report.SkippedDaemonIDs, daemonID)
			continue
		}
		if managed.GetRuntime() == nil || !managed.GetRuntime().GetOnline() || managed.GetEdgeLocator() == nil {
			report.OfflineDaemonIDs = append(report.OfflineDaemonIDs, daemonID)
			continue
		}
		onlineTargets = append(onlineTargets, managed)
	}

	cachedListDaemons := func(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
		return response, nil
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxConcurrency)

	for _, target := range onlineTargets {
		daemonID := strings.TrimSpace(target.GetDaemon().GetDaemonId())
		if err := ctx.Err(); err != nil {
			mu.Lock()
			report.Failed = append(report.Failed, SyncDeviceError{DaemonID: daemonID, Err: err})
			mu.Unlock()
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			mu.Lock()
			report.Failed = append(report.Failed, SyncDeviceError{DaemonID: daemonID, Err: ctx.Err()})
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(daemonID string) {
			defer wg.Done()
			defer func() { <-sem }()

			deviceCtx, cancel := context.WithTimeout(ctx, perDeviceTimeout)
			defer cancel()

			result, pairErr := Pair(deviceCtx, Options{
				Account:            opts.Account,
				AccessToken:        opts.AccessToken,
				DaemonID:           daemonID,
				Product:            opts.Product,
				Credentials:        opts.Credentials,
				CredentialBackend:  credentials,
				RegistryPath:       opts.RegistryPath,
				Cloud:              opts.Cloud,
				Now:                opts.Now,
				ListDaemons:        cachedListDaemons,
				RequestAttestation: opts.RequestAttestation,
				Bootstrap:          opts.Bootstrap,
				LoadRegistry:       opts.LoadRegistry,
				UpdateRegistry:     opts.UpdateRegistry,
			})
			if pairErr != nil {
				mu.Lock()
				report.Failed = append(report.Failed, SyncDeviceError{DaemonID: daemonID, Err: pairErr})
				mu.Unlock()
				return
			}

			if len(result.Credential.CloudRouteGrant) > 0 && len(backupLocators) > 0 {
				grantRef := cloudCredentialRefForEndpoint(result.Endpoint)
				if grantRef == "" {
					grantRef = accountGrantRef(result.Endpoint.ID, result.Endpoint.DaemonIdentity.DeviceID)
				}
				_ = credentials.UpdateBackupCloudEdgeLocators(deviceCtx, grantRef, string(result.Endpoint.ID), backupLocators)
			}

			mu.Lock()
			report.PairedDaemonIDs = append(report.PairedDaemonIDs, daemonID)
			if result.AlreadySynced {
				report.AlreadySyncedDaemonIDs = append(report.AlreadySyncedDaemonIDs, daemonID)
			}
			report.EndpointIDs[daemonID] = result.Endpoint.ID
			mu.Unlock()
		}(daemonID)
	}
	wg.Wait()

	sort.Strings(report.PairedDaemonIDs)
	sort.Strings(report.AlreadySyncedDaemonIDs)
	sort.Strings(report.SkippedDaemonIDs)
	sort.Strings(report.OfflineDaemonIDs)
	sort.Slice(report.Failed, func(i, j int) bool {
		return report.Failed[i].DaemonID < report.Failed[j].DaemonID
	})
	return report, nil
}

func collectBackupEdgeLocators(daemons []*cloudv1.ManagedDaemon) [][]byte {
	seen := make(map[string]struct{}, len(daemons))
	locators := make([][]byte, 0, min(len(daemons), maxSyncBackupEdgeLocators))
	for _, managed := range daemons {
		if managed == nil || managed.GetEdgeLocator() == nil {
			continue
		}
		edge := managed.GetEdgeLocator()
		encoded, err := cloudclient.EncodeEdgeLocator(edge)
		if err != nil {
			continue
		}
		edgeID := strings.TrimSpace(edge.GetEdgeId())
		if edgeID != "" {
			if _, duplicate := seen[edgeID]; duplicate {
				continue
			}
			seen[edgeID] = struct{}{}
		}
		locators = append(locators, encoded)
		if len(locators) >= maxSyncBackupEdgeLocators {
			break
		}
	}
	return locators
}

func cloudCredentialRefForEndpoint(ep endpoint.Endpoint) string {
	for _, route := range ep.RouteList() {
		if route.Kind == endpoint.RouteCloudQUIC && strings.TrimSpace(route.CredentialRef) != "" {
			return strings.TrimSpace(route.CredentialRef)
		}
	}
	return ""
}

// SessionSyncOptions builds SyncOptions from an existing account.Session and
// optional already-fetched daemon list, refreshing the session when expired.
type SessionSyncOptions struct {
	Session         account.Session
	SessionPath     string
	LocalDaemonID   string
	SkipDaemonIDs   []string
	Product         cloudv1.ClientProduct
	SoftwareVersion string
	CredentialDir   string
	RegistryPath    string
	Daemons         []*cloudv1.ManagedDaemon
	Now             func() time.Time
	SyncFunc        func(context.Context, SyncOptions) (SyncReport, error)
}

// SyncFromSession constructs the account and Edge-only clients for a session,
// refreshes an expired access token if SessionPath is set, and runs SyncAccountDevices.
func SyncFromSession(ctx context.Context, opts SessionSyncOptions) (SyncReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	acctClient, err := account.NewClient(opts.Session.ControllerOrigin)
	if err != nil {
		return SyncReport{}, err
	}
	session := opts.Session
	if at := now().UTC(); session.AccessExpired(at) {
		refreshed, refreshErr := account.RefreshSession(ctx, acctClient, session, at)
		if refreshErr != nil {
			return SyncReport{}, refreshErr
		}
		if strings.TrimSpace(opts.SessionPath) != "" {
			_ = account.SaveSession(opts.SessionPath, refreshed)
		}
		session = refreshed
	}
	swVersion := strings.TrimSpace(opts.SoftwareVersion)
	if swVersion == "" {
		swVersion = "anytty"
	}
	transportPool := cloudclient.NewTransportPool()
	defer func() { _ = transportPool.Close() }()
	edgeClient, err := cloudclient.NewEdgeClient(cloudclient.Config{
		BootID:          uuid.NewString(),
		SoftwareVersion: swVersion,
		TransportPool:   transportPool,
	})
	if err != nil {
		return SyncReport{}, err
	}
	syncOpts := SyncOptions{
		Account: acctClient, AccessToken: session.AccessToken, LocalDaemonID: opts.LocalDaemonID, SkipDaemonIDs: opts.SkipDaemonIDs,
		Product: opts.Product, Credentials: NewCredentialStore(opts.CredentialDir),
		RegistryPath: opts.RegistryPath, Cloud: edgeClient, Now: now,
		PerDeviceTimeout: defaultSyncPerDeviceTimeout, MaxConcurrency: defaultSyncMaxConcurrency,
	}
	if len(opts.Daemons) > 0 {
		daemons := opts.Daemons
		syncOpts.ListDaemons = func(context.Context, string) (*cloudv1.ListDaemonsResponse, error) {
			return &cloudv1.ListDaemonsResponse{Daemons: daemons}, nil
		}
	}
	syncFn := opts.SyncFunc
	if syncFn == nil {
		syncFn = SyncAccountDevices
	}
	return syncFn(ctx, syncOpts)
}
