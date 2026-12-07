package sessions

import (
	"sync"
	"testing"

	"github.com/anytty/anytty/shared/remoteauth"
)

type fakeControl struct {
	mu       sync.Mutex
	info     RemoteSessionInfo
	viewOnly bool
	closed   CloseReason
}

func (control *fakeControl) Info() RemoteSessionInfo { return control.info }

func (control *fakeControl) EffectiveLevel() remoteauth.AccessLevel {
	control.mu.Lock()
	defer control.mu.Unlock()
	if control.viewOnly {
		return remoteauth.AccessLevelViewOnly
	}
	return control.info.Level
}

func (control *fakeControl) SetViewOnly(viewOnly bool) error {
	control.mu.Lock()
	control.viewOnly = viewOnly
	control.mu.Unlock()
	return nil
}

func (control *fakeControl) CloseWithReason(reason CloseReason) error {
	control.mu.Lock()
	control.closed = reason
	control.mu.Unlock()
	return nil
}

func TestRegistryViewOnlyAndEphemeralLifecycle(t *testing.T) {
	registry := NewRegistry()
	control := &fakeControl{info: RemoteSessionInfo{
		SessionID: "session-1", GrantID: "grant-1", PrincipalID: "subject-1",
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModeEphemeral, Origin: remoteauth.GrantOriginAssistCode,
	}}
	ended := ""
	release := registry.Track(control, func(grantID string) { ended = grantID })
	defer release()
	active := registry.ListActive()
	if len(active) != 1 || active[0].SessionID != "session-1" {
		t.Fatalf("active = %#v", active)
	}
	if _, err := registry.SetViewOnly("session-1", true); err != nil {
		t.Fatal(err)
	}
	if control.EffectiveLevel() != remoteauth.AccessLevelViewOnly {
		t.Fatal("view-only was not applied")
	}
	grantID, ok := registry.KickSession("session-1", CloseReasonAuthRevoked)
	if !ok || grantID != "grant-1" {
		t.Fatalf("kick = %q %v", grantID, ok)
	}
	if control.closed != CloseReasonAuthRevoked {
		t.Fatalf("close reason = %v", control.closed)
	}
	if ended != "grant-1" {
		t.Fatalf("ephemeral end callback = %q", ended)
	}
	if len(registry.ListActive()) != 0 {
		t.Fatal("session remained active after kick")
	}
}

func TestRegistryClosesSubjectAndGrant(t *testing.T) {
	registry := NewRegistry()
	first := &fakeControl{info: RemoteSessionInfo{SessionID: "s1", GrantID: "g1", PrincipalID: "p1", Level: remoteauth.AccessLevelFull}}
	second := &fakeControl{info: RemoteSessionInfo{SessionID: "s2", GrantID: "g2", PrincipalID: "p1", Level: remoteauth.AccessLevelFull}}
	registry.Track(first, nil)
	registry.Track(second, nil)
	if closed := registry.CloseSubjectWithReason("p1", CloseReasonAuthRevoked); closed != 2 {
		t.Fatalf("subject closed = %d", closed)
	}
	if first.closed != CloseReasonAuthRevoked || second.closed != CloseReasonAuthRevoked {
		t.Fatal("subject sessions did not receive close reason")
	}
	third := &fakeControl{info: RemoteSessionInfo{SessionID: "s3", GrantID: "g3", PrincipalID: "p2", Level: remoteauth.AccessLevelFull}}
	registry.Track(third, nil)
	if closed := registry.CloseGrantWithReason("g3", CloseReasonAuthExpired); closed != 1 {
		t.Fatalf("grant closed = %d", closed)
	}
	if third.closed != CloseReasonAuthExpired {
		t.Fatal("grant session did not receive close reason")
	}
}
