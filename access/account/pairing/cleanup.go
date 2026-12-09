package accountpairing

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/shared/filelock"
	"github.com/anytty/anytty/shared/remoteauth"
)

var (
	errCleanupNoChanges = errors.New("no account routes to clean up")
	// ErrAccessStoreLocked indicates the local pool currently holds the
	// AccessStore owner lock, so callers should revoke via local control RPC.
	ErrAccessStoreLocked = errors.New("local access store is locked by a running pool")
)

// CleanupOptions configures CleanupAccountState for logout or account switching.
type CleanupOptions struct {
	Credentials       *remoteauth.CredentialStore
	CredentialBackend CredentialBackend
	RegistryPath      string
	UpdateRegistry    UpdateRegistryFunc
}

// CleanupReport summarizes the Cloud-synced routes, empty endpoints, and
// orphaned account credentials removed by CleanupAccountState.
type CleanupReport struct {
	RemovedRoutes      int
	RemovedEndpoints   []endpoint.EndpointID
	AffectedEndpoints  []endpoint.EndpointID
	RemovedCredentials []string
}

// CleanupAccountState safely removes Cloud-account-synced routes from
// endpoints.yaml under endpoint.UpdateContext locking, deletes an endpoint only
// when no routes remain, and removes orphaned account credentials from
// CredentialStore (even when endpoints.yaml is missing or has no matching routes).
//
// Manual, Share, Bootstrap (offline QR), and Local routes and their credentials
// are never removed.
func CleanupAccountState(ctx context.Context, opts CleanupOptions) (CleanupReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var report CleanupReport
	candidateCredRefs := make(map[string]struct{})
	survivingCredRefs := make(map[string]struct{})

	runRegistryCleanup := true
	updateRegistry := opts.UpdateRegistry
	if updateRegistry == nil {
		checkPath := strings.TrimSpace(opts.RegistryPath)
		if checkPath == "" {
			checkPath = endpoint.DefaultPath()
		}
		if _, err := os.Stat(checkPath); errors.Is(err, os.ErrNotExist) {
			runRegistryCleanup = false
		} else {
			updateRegistry = endpoint.UpdateContext
		}
	}

	if runRegistryCleanup {
		_, err := updateRegistry(ctx, opts.RegistryPath, false, func(registry endpoint.Registry) (endpoint.Registry, error) {
			normalized, normErr := registry.Normalize()
			if normErr != nil {
				return endpoint.Registry{}, normErr
			}
			removedRoutes := 0
			var removedEndpoints []endpoint.EndpointID
			var affectedEndpoints []endpoint.EndpointID
			candidateCredRefs = make(map[string]struct{})
			survivingCredRefs = make(map[string]struct{})

			for epID, ep := range normalized.Endpoints {
				changedEndpoint := false
				for routeID, route := range ep.Routes {
					if shouldRemoveAccountRoute(route) {
						delete(ep.Routes, routeID)
						removedRoutes++
						changedEndpoint = true
						if ref := strings.TrimSpace(route.CredentialRef); ref != "" {
							candidateCredRefs[ref] = struct{}{}
						}
						continue
					}
					if ref := strings.TrimSpace(route.CredentialRef); ref != "" {
						survivingCredRefs[ref] = struct{}{}
					}
				}
				if !changedEndpoint {
					continue
				}
				affectedEndpoints = append(affectedEndpoints, epID)
				if len(ep.Routes) == 0 {
					delete(normalized.Endpoints, epID)
					removedEndpoints = append(removedEndpoints, epID)
					if normalized.Default == epID {
						normalized.Default = ""
					}
				} else {
					normalized.Endpoints[epID] = ep
				}
			}

			if removedRoutes == 0 {
				return endpoint.Registry{}, errCleanupNoChanges
			}

			if normalized.Default == "" && len(normalized.Endpoints) > 0 {
				if _, hasLocal := normalized.Endpoints[endpoint.DefaultEndpointID]; hasLocal {
					normalized.Default = endpoint.DefaultEndpointID
				} else {
					remaining := normalized.List()
					if len(remaining) > 0 {
						normalized.Default = remaining[0].ID
					}
				}
			}

			report.RemovedRoutes = removedRoutes
			report.RemovedEndpoints = removedEndpoints
			report.AffectedEndpoints = affectedEndpoints
			return normalized, nil
		})
		if err != nil && !errors.Is(err, errCleanupNoChanges) && !errors.Is(err, os.ErrNotExist) {
			return CleanupReport{}, err
		}
	}

	if credentials := resolveCredentialBackend(opts.CredentialBackend, opts.Credentials); credentials != nil {
		// Scan CredentialStore for any orphaned account-* credentials or legacy
		// account-paired credentials (len(AccountRoute) > 0) not referenced by
		// surviving non-cloud routes. This runs even when endpoints.yaml is
		// missing or had no matching routes.
		toDelete := make(map[string]struct{})
		for ref := range candidateCredRefs {
			if _, stillUsed := survivingCredRefs[ref]; stillUsed {
				continue
			}
			if isAccountCredentialRef(ref) || isStoredAccountCredential(ctx, credentials, ref) {
				toDelete[ref] = struct{}{}
			}
		}
		if listedRefs, listErr := credentials.ListRefs(ctx); listErr == nil {
			for _, ref := range listedRefs {
				if _, stillUsed := survivingCredRefs[ref]; stillUsed {
					continue
				}
				if isAccountCredentialRef(ref) || isStoredAccountCredential(ctx, credentials, ref) {
					toDelete[ref] = struct{}{}
				}
			}
		}

		var deleteErr error
		for ref := range toDelete {
			if err := credentials.Delete(ctx, ref); err != nil {
				deleteErr = errors.Join(deleteErr, err)
				continue
			}
			report.RemovedCredentials = append(report.RemovedCredentials, ref)
		}
		if deleteErr != nil {
			sort.Slice(report.RemovedEndpoints, func(i, j int) bool { return report.RemovedEndpoints[i] < report.RemovedEndpoints[j] })
			sort.Slice(report.AffectedEndpoints, func(i, j int) bool { return report.AffectedEndpoints[i] < report.AffectedEndpoints[j] })
			sort.Strings(report.RemovedCredentials)
			return report, deleteErr
		}
	}

	sort.Slice(report.RemovedEndpoints, func(i, j int) bool { return report.RemovedEndpoints[i] < report.RemovedEndpoints[j] })
	sort.Slice(report.AffectedEndpoints, func(i, j int) bool { return report.AffectedEndpoints[i] < report.AffectedEndpoints[j] })
	sort.Strings(report.RemovedCredentials)
	return report, nil
}

func shouldRemoveAccountRoute(route endpoint.AccessRoute) bool {
	if route.Source == endpoint.SourceCloud {
		return true
	}
	switch route.Source {
	case endpoint.SourceManual, endpoint.SourceShare, endpoint.SourceBootstrap, endpoint.SourceLocal, endpoint.SourceUser:
		return false
	}
	return isAccountCredentialRef(route.CredentialRef)
}

func isAccountCredentialRef(ref string) bool {
	return strings.HasPrefix(strings.TrimSpace(ref), "account-")
}

func isStoredAccountCredential(ctx context.Context, store CredentialBackend, ref string) bool {
	cred, err := store.Resolve(ctx, ref, "")
	return err == nil && len(cred.AccountRoute) > 0
}

// RevokeOfflineAccountAttestedGrants revokes all account-attested grants in the
// local AccessStore when no pool holds the owner lock, preserving manual, QR,
// and assist grants. If a running pool holds the lock, it returns an error
// wrapping ErrAccessStoreLocked.
func RevokeOfflineAccountAttestedGrants(identityDir, accessDir string) (int, error) {
	if _, err := os.Stat(identityDir); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if _, err := os.Stat(accessDir); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	identity, err := remoteauth.LoadOrCreateLocalIdentity(identityDir)
	if err != nil {
		return 0, err
	}
	store, err := remoteauth.LoadAccessStore(accessDir, identity, remoteauth.AccessStoreOptions{})
	if err != nil {
		if errors.Is(err, filelock.ErrHeld) {
			return 0, fmt.Errorf("%w: %v", ErrAccessStoreLocked, err)
		}
		return 0, err
	}
	defer func() { _ = store.Close() }()
	revoked, revokeErr := store.RevokeAllByOrigin(remoteauth.GrantOriginAccountAttested)
	return len(revoked), revokeErr
}
