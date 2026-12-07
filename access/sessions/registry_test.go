package sessions

import (
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestCloseGrantClosesOnlyMatchingSessions(t *testing.T) {
	registry := NewRegistry()
	firstClient, firstServer := memory.NewPair()
	secondClient, secondServer := memory.NewPair()
	otherClient, otherServer := memory.NewPair()
	defer firstClient.Close()
	defer secondClient.Close()
	defer otherClient.Close()

	releaseFirst := registry.TrackTransport("grant-a", firstServer, time.Time{})
	releaseSecond := registry.TrackTransport("grant-a", secondServer, time.Time{})
	releaseOther := registry.TrackTransport("grant-b", otherServer, time.Time{})
	defer releaseFirst()
	defer releaseSecond()
	defer releaseOther()

	if registry.ActiveGrant("grant-a") != 2 {
		t.Fatalf("active grant-a = %d", registry.ActiveGrant("grant-a"))
	}
	if closed := registry.CloseGrant("grant-a"); closed != 2 {
		t.Fatalf("closed sessions = %d", closed)
	}
	if _, err := firstClient.Recv(); err == nil {
		t.Fatal("first session survived revoke")
	}
	if _, err := secondClient.Recv(); err == nil {
		t.Fatal("second session survived revoke")
	}
	select {
	case <-otherClient.Done():
		t.Fatal("unrelated session was closed")
	default:
	}
	if registry.ActiveGrant("grant-a") != 0 {
		t.Fatalf("grant-a sessions after revoke = %d", registry.ActiveGrant("grant-a"))
	}
}

func TestTrackAfterRevokeClosesImmediately(t *testing.T) {
	registry := NewRegistry()
	registry.CloseGrant("grant-a")
	client, server := memory.NewPair()
	defer client.Close()
	registry.TrackTransport("grant-a", server, time.Time{})
	if _, err := client.Recv(); err == nil {
		t.Fatal("session registered after revoke stayed open")
	}
}

func TestTrackExpiresSession(t *testing.T) {
	registry := NewRegistry()
	client, server := memory.NewPair()
	defer client.Close()
	release := registry.TrackTransport("grant-expiring", server, time.Now().Add(20*time.Millisecond))
	defer release()
	if _, err := client.Recv(); err == nil {
		t.Fatal("expired session stayed open")
	}
}

func TestTransportControlViewOnlyIsRaceFree(t *testing.T) {
	control := &TransportControl{Level: remoteauth.AccessLevelFull}
	var wait sync.WaitGroup
	for index := 0; index < 32; index++ {
		wait.Add(2)
		go func(viewOnly bool) {
			defer wait.Done()
			_ = control.SetViewOnly(viewOnly)
		}(index%2 == 0)
		go func() {
			defer wait.Done()
			_ = control.EffectiveLevel()
		}()
	}
	wait.Wait()
	if err := control.SetViewOnly(true); err != nil {
		t.Fatal(err)
	}
	if control.EffectiveLevel() != remoteauth.AccessLevelViewOnly {
		t.Fatalf("effective level = %q", control.EffectiveLevel())
	}
}

func TestRevokedEphemeralGrantRetentionIsBounded(t *testing.T) {
	registry := NewRegistry()
	control := &fakeControl{info: RemoteSessionInfo{
		SessionID: "session-ephemeral-revoked", GrantID: "grant-ephemeral-revoked",
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModeEphemeral,
	}}
	release := registry.Track(control, nil)
	registry.CloseGrantWithReason("grant-ephemeral-revoked", CloseReasonAuthRevoked)
	release()
	if len(registry.revoked) != 1 {
		t.Fatalf("revoked entries = %+v", registry.revoked)
	}
	entry := registry.revoked["grant-ephemeral-revoked"]
	if !entry.ephemeral {
		t.Fatalf("ephemeral revocation was not shortened: %+v", entry)
	}
	// Age the entry past the ephemeral retention and prune it through Track.
	registry.mu.Lock()
	entry.at = time.Now().Add(-time.Hour)
	registry.revoked["grant-ephemeral-revoked"] = entry
	registry.mu.Unlock()
	next := &fakeControl{info: RemoteSessionInfo{SessionID: "session-next", GrantID: "grant-next", Level: remoteauth.AccessLevelFull}}
	releaseNext := registry.Track(next, nil)
	defer releaseNext()
	if len(registry.revoked) != 0 {
		t.Fatalf("expired revocation was not pruned: %+v", registry.revoked)
	}
}

func TestRevokedPersistentGrantStillFencesLateSession(t *testing.T) {
	registry := NewRegistry()
	registry.CloseGrantWithReason("grant-persistent", CloseReasonAuthRevoked)
	client, server := memory.NewPair()
	defer client.Close()
	registry.TrackTransport("grant-persistent", server, time.Time{})
	if _, err := client.Recv(); err == nil {
		t.Fatal("revoked persistent grant attached a late session")
	}
}

func TestReleaseStopsExpiryTimer(t *testing.T) {
	registry := NewRegistry()
	client, server := memory.NewPair()
	defer client.Close()
	release := registry.TrackTransport("grant-release", server, time.Now().Add(30*time.Millisecond))
	release()
	time.Sleep(60 * time.Millisecond)
	if registry.ActiveGrant("grant-release") != 0 {
		t.Fatalf("released session still registered: %d", registry.ActiveGrant("grant-release"))
	}
	_ = server.Close()
}
