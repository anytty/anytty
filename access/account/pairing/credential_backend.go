package accountpairing

import (
	"context"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
)

// CredentialBackend abstracts client credential persistence and signing so both
// desktop file-backed CredentialStore and mobile platform-broker stores can
// share Pair, SyncAccountDevices, and CleanupAccountState.
type CredentialBackend interface {
	LoadOrCreateIdentity(ctx context.Context, ref, endpointID string) (remoteauth.ClientAccessCredential, error)
	Signer(ctx context.Context, ref string, identity remoteauth.ClientAccessIdentity) (remoteauth.ClientAccessSigner, error)
	Resolve(ctx context.Context, ref, endpointID string) (remoteauth.ClientAccessCredential, error)
	BindAccountGrant(ctx context.Context, ref, endpointID, grant, deviceFingerprint string, cloudRouteGrant, cloudEdgeLocator, accountRoute []byte, now time.Time) (remoteauth.ClientAccessCredential, error)
	UpdateBackupCloudEdgeLocators(ctx context.Context, ref, endpointID string, locators [][]byte) error
	ListRefs(ctx context.Context) ([]string, error)
	Delete(ctx context.Context, ref string) error
}

type fileCredentialBackend struct {
	store *remoteauth.CredentialStore
}

func resolveCredentialBackend(backend CredentialBackend, store *remoteauth.CredentialStore) CredentialBackend {
	if backend != nil {
		return backend
	}
	if store != nil {
		return fileCredentialBackend{store: store}
	}
	return nil
}

func (b fileCredentialBackend) LoadOrCreateIdentity(_ context.Context, ref, endpointID string) (remoteauth.ClientAccessCredential, error) {
	return b.store.LoadOrCreateIdentity(ref, endpointID, nil)
}

func (b fileCredentialBackend) Signer(_ context.Context, _ string, identity remoteauth.ClientAccessIdentity) (remoteauth.ClientAccessSigner, error) {
	return remoteauth.NewPrivateClientAccessSigner(identity)
}

func (b fileCredentialBackend) Resolve(ctx context.Context, ref, _ string) (remoteauth.ClientAccessCredential, error) {
	return b.store.ResolveContext(ctx, ref)
}

func (b fileCredentialBackend) BindAccountGrant(_ context.Context, ref, _, grant, deviceFingerprint string, cloudRouteGrant, cloudEdgeLocator, accountRoute []byte, now time.Time) (remoteauth.ClientAccessCredential, error) {
	return b.store.BindAccountGrant(ref, grant, deviceFingerprint, cloudRouteGrant, cloudEdgeLocator, accountRoute, now, remoteauth.BindGrantOptions{})
}

func (b fileCredentialBackend) UpdateBackupCloudEdgeLocators(ctx context.Context, ref, endpointID string, locators [][]byte) error {
	return b.store.UpdateBackupCloudEdgeLocators(ctx, ref, endpointID, locators)
}

func (b fileCredentialBackend) ListRefs(_ context.Context) ([]string, error) {
	return b.store.ListRefs()
}

func (b fileCredentialBackend) Delete(_ context.Context, ref string) error {
	return b.store.Delete(ref)
}
