package sessions

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"

	"github.com/anytty/anytty/shared/transport"
)

// TransportControl adapts a legacy transport.Transport to SessionControl.
// It is kept only for existing tests and in-process transports that do not yet
// expose a richer session projection.
type TransportControl struct {
	Transport transport.Transport
	Session   RemoteSessionInfo
	Level     remoteauth.AccessLevel
	viewOnly  atomic.Bool
}

func (control *TransportControl) Info() RemoteSessionInfo { return control.Session }

func (control *TransportControl) EffectiveLevel() remoteauth.AccessLevel {
	if control == nil {
		return ""
	}
	if control.viewOnly.Load() {
		return remoteauth.AccessLevelViewOnly
	}
	return control.Level
}

func (control *TransportControl) SetViewOnly(viewOnly bool) error {
	control.viewOnly.Store(viewOnly)
	return nil
}

func (control *TransportControl) CloseWithReason(CloseReason) error {
	if control == nil || control.Transport == nil {
		return nil
	}
	return control.Transport.Close()
}

// TrackTransport is the legacy helper for callers that only hold a transport.
// New code should use Registry.Track with an explicit SessionControl.
func (registry *Registry) TrackTransport(grantID string, connection transport.Transport, expiresAt time.Time) func() {
	if connection == nil {
		return func() {}
	}
	return registry.Track(&TransportControl{
		Transport: connection,
		Session:   RemoteSessionInfo{SessionID: fmt.Sprintf("transport-%p", connection), GrantID: grantID, ExpiresAt: expiresAt},
		Level:     remoteauth.AccessLevelFull,
	}, nil)
}

// CloseGrant is the legacy revocation helper; it closes matching sessions with auth_revoked.
func (registry *Registry) CloseGrant(grantID string) int {
	return registry.CloseGrantWithReason(grantID, CloseReasonAuthRevoked)
}
