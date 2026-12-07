package accessruntime

import (
	"context"

	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/access/sessions"
	"github.com/anytty/anytty/shared/remoteauth"
)

// ActiveSessions is the active-session control service mounted on access/server.
type ActiveSessions struct {
	Registry *sessions.Registry
	Store    *remoteauth.AccessStore
}

// ListActive implements contract.ActiveSessionService.
func (service ActiveSessions) ListActive(context.Context) ([]accesscontract.ActiveSessionRecord, error) {
	if service.Registry == nil {
		return nil, nil
	}
	views := service.Registry.ListActive()
	result := make([]accesscontract.ActiveSessionRecord, 0, len(views))
	for _, view := range views {
		result = append(result, activeSessionRecord(view))
	}
	return result, nil
}

// SetViewOnly implements contract.ActiveSessionService.
func (service ActiveSessions) SetViewOnly(_ context.Context, sessionID string, viewOnly bool) (accesscontract.ActiveSessionRecord, error) {
	if service.Registry == nil {
		return accesscontract.ActiveSessionRecord{}, sessions.ErrSessionNotFound
	}
	view, err := service.Registry.SetViewOnly(sessionID, viewOnly)
	if err != nil {
		return accesscontract.ActiveSessionRecord{}, err
	}
	return activeSessionRecord(view), nil
}

// Kick implements contract.ActiveSessionService.
func (service ActiveSessions) Kick(_ context.Context, sessionID string, revokeGrant bool) (bool, error) {
	if service.Registry == nil {
		return false, sessions.ErrSessionNotFound
	}
	grantID, ok := service.Registry.KickSession(sessionID, sessions.CloseReasonAuthRevoked)
	if !ok {
		return false, sessions.ErrSessionNotFound
	}
	revoked := false
	if service.Store != nil && grantID != "" {
		if revokeGrant {
			if _, err := service.Store.RevokeGrant(grantID); err == nil {
				revoked = true
			} else if service.Store.RevokeEphemeralGrant(grantID) {
				revoked = true
			}
		} else if service.Store.RevokeEphemeralGrant(grantID) {
			revoked = true
		}
	}
	return revoked, nil
}

func activeSessionRecord(view sessions.ActiveSessionView) accesscontract.ActiveSessionRecord {
	return accesscontract.ActiveSessionRecord{
		SessionID: view.SessionID, GrantID: view.GrantID, ClientLabel: view.ClientLabel, AccessLabel: view.AccessLabel,
		Level: view.Level, Mode: view.Mode, Origin: view.Origin, ConnectedAt: view.ConnectedAt,
		ExpiresAt: view.ExpiresAt, DesktopActive: view.DesktopActive,
	}
}
