package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func TestCloudPeerCredentialRejectionDoesNotRediscoverEdge(t *testing.T) {
	err := &remoteauth.HandshakeError{Code: remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_CAPABILITY_REVOKED, Detail: "grant revoked", Cause: remoteauth.ErrGrantRevoked}
	if shouldRefreshCloudRoute(fmt.Errorf("Cloud Relay-TCP attempt: %w", err)) {
		t.Fatal("peer credential rejection triggered locator refresh")
	}
}

func TestDialCloudRouteRefreshesOnceAfterCachedRouteFailure(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	fresh := testCloudResolution(t, "fresh")
	var resolveCalls atomic.Int32
	var openedSources []cloudRouteSource

	opened, source, selected, err := dialCloudRoute(
		context.Background(),
		cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			resolveCalls.Add(1)
			return fresh, nil
		},
		func(_ context.Context, route *cloudclient.RouteResolution, source cloudRouteSource) (*openedCloudPeer, error) {
			openedSources = append(openedSources, source)
			if route == cached {
				return nil, errors.New("cached ICE exchange failed")
			}
			return &openedCloudPeer{}, nil
		},
		nil,
	)
	if err != nil {
		t.Fatalf("dialCloudRoute() error = %v", err)
	}
	if opened == nil || source != cloudRouteSourceController || selected != fresh {
		t.Fatalf("route result = opened:%p source:%q selected:%p", opened, source, selected)
	}
	if resolveCalls.Load() != 1 {
		t.Fatalf("resolve calls = %d, want 1", resolveCalls.Load())
	}
	if got := fmt.Sprint(openedSources); got != "[cached controller]" {
		t.Fatalf("opened sources = %s, want [cached controller]", got)
	}
}

func TestDialCloudRouteMissingCacheQueriesController(t *testing.T) {
	fresh := testCloudResolution(t, "fresh")
	var calls int
	opened, source, selected, err := dialCloudRoute(context.Background(), nil,
		func(context.Context) (*cloudclient.RouteResolution, error) { calls++; return fresh, nil },
		func(_ context.Context, route *cloudclient.RouteResolution, source cloudRouteSource) (*openedCloudPeer, error) {
			if calls != 1 || route != fresh || source != cloudRouteSourceController {
				t.Fatal("unexpected fallback order")
			}
			return &openedCloudPeer{}, nil
		}, nil)
	if err != nil || opened == nil || selected != fresh || source != cloudRouteSourceController || calls != 1 {
		t.Fatalf("missing cache result: source=%s calls=%d error=%v", source, calls, err)
	}
}

func TestDialCloudRouteRetriesEquivalentLocatorOnlyAfterFailure(t *testing.T) {
	cached := testCloudResolution(t, "edge-a")
	equivalent := testCloudResolution(t, "edge-a")
	var opens, resolves int
	opened, source, _, err := dialCloudRoute(context.Background(), cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			if opens != 1 {
				t.Fatal("resolved before cached attempt finished")
			}
			resolves++
			return equivalent, nil
		},
		func(_ context.Context, route *cloudclient.RouteResolution, source cloudRouteSource) (*openedCloudPeer, error) {
			opens++
			if source == cloudRouteSourceCached {
				return nil, errors.New("cached exchange timed out")
			}
			if resolves != 1 || route != equivalent {
				t.Fatal("invalid fallback")
			}
			return &openedCloudPeer{}, nil
		}, nil)
	if err != nil || opened == nil || source != cloudRouteSourceController || opens != 2 || resolves != 1 {
		t.Fatalf("equivalent fallback: source=%s opens=%d resolves=%d error=%v", source, opens, resolves, err)
	}
}

func TestDialCloudRouteStopsForPermanentControllerFailure(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	wantErr := status.Error(codes.PermissionDenied, "credential rejected")
	opened, source, selected, err := dialCloudRoute(context.Background(), cached,
		func(context.Context) (*cloudclient.RouteResolution, error) { return nil, wantErr },
		func(context.Context, *cloudclient.RouteResolution, cloudRouteSource) (*openedCloudPeer, error) {
			return nil, errors.New("cached route failed")
		}, nil)
	if opened != nil || source != cloudRouteSourceController || selected != nil || !errors.Is(err, wantErr) {
		t.Fatalf("fallback rejection: source=%s error=%v", source, err)
	}
}

func TestDialCloudRouteDoesNotResolveWhenCachedRouteSucceeds(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	var resolveCalls atomic.Int32
	opened, source, selected, err := dialCloudRoute(
		context.Background(),
		cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			resolveCalls.Add(1)
			return nil, errors.New("resolver must not be called")
		},
		func(_ context.Context, route *cloudclient.RouteResolution, source cloudRouteSource) (*openedCloudPeer, error) {
			if source != cloudRouteSourceCached || route != cached {
				t.Fatalf("cached callback received route %p source %q", route, source)
			}
			return &openedCloudPeer{}, nil
		},
		nil,
	)
	if err != nil || opened == nil || source != cloudRouteSourceCached || selected != cached {
		t.Fatalf("route result = opened:%p source:%q selected:%p err:%v", opened, source, selected, err)
	}
	if resolveCalls.Load() != 0 {
		t.Fatalf("resolve calls = %d, want 0", resolveCalls.Load())
	}
}

func TestDialCloudRouteSlowCachedSuccessNeverQueriesController(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	var calls atomic.Int32
	opened, source, _, err := dialCloudRoute(context.Background(), cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			calls.Add(1)
			return nil, status.Error(codes.Unavailable, "controller offline")
		},
		func(context.Context, *cloudclient.RouteResolution, cloudRouteSource) (*openedCloudPeer, error) {
			time.Sleep(time.Second)
			return &openedCloudPeer{}, nil
		}, nil)
	if err != nil || opened == nil || source != cloudRouteSourceCached {
		t.Fatalf("cached connection failed: source=%s error=%v", source, err)
	}
	if calls.Load() != 0 {
		t.Fatalf("healthy slow cache triggered %d Controller calls", calls.Load())
	}
}

func TestDialCloudRouteDoesNotResolvePermanentCachedFailure(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	var resolveCalls atomic.Int32
	wantErr := status.Error(codes.PermissionDenied, "credential rejected")
	_, source, selected, err := dialCloudRoute(
		context.Background(),
		cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			resolveCalls.Add(1)
			return nil, nil
		},
		func(context.Context, *cloudclient.RouteResolution, cloudRouteSource) (*openedCloudPeer, error) {
			return nil, wantErr
		},
		nil,
	)
	if !errors.Is(err, wantErr) || source != cloudRouteSourceCached || selected != cached {
		t.Fatalf("route result = source:%q selected:%p err:%v", source, selected, err)
	}
	if resolveCalls.Load() != 0 {
		t.Fatalf("resolve calls = %d, want 0", resolveCalls.Load())
	}
}

func TestShouldRefreshCloudRouteDoesNotRefreshAuthenticatedSignalRejection(t *testing.T) {
	if shouldRefreshCloudRoute(&cloudclient.SignalRejectedError{Code: "CLIENT_REVOKED"}) {
		t.Fatal("authenticated Cloud rejection must not trigger locator refresh")
	}
}

func TestDialCloudRouteStopsOnCancellationAfterCachedFailure(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var resolveCalls atomic.Int32
	wantErr := errors.New("cached route failed")
	_, source, selected, err := dialCloudRoute(
		ctx,
		cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			resolveCalls.Add(1)
			return nil, nil
		},
		func(context.Context, *cloudclient.RouteResolution, cloudRouteSource) (*openedCloudPeer, error) {
			cancel()
			return nil, wantErr
		},
		nil,
	)
	if !errors.Is(err, wantErr) || source != cloudRouteSourceCached || selected != cached {
		t.Fatalf("route result = source:%q selected:%p err:%v", source, selected, err)
	}
	if resolveCalls.Load() != 0 {
		t.Fatalf("resolve calls = %d, want 0", resolveCalls.Load())
	}
}

func TestDialCloudRouteReturnsFreshRouteFailureWithoutLooping(t *testing.T) {
	cached := testCloudResolution(t, "cached")
	fresh := testCloudResolution(t, "fresh")
	var resolveCalls atomic.Int32
	var openCalls atomic.Int32
	wantErr := errors.New("fresh ICE exchange failed")
	_, source, selected, err := dialCloudRoute(
		context.Background(),
		cached,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			resolveCalls.Add(1)
			return fresh, nil
		},
		func(_ context.Context, route *cloudclient.RouteResolution, _ cloudRouteSource) (*openedCloudPeer, error) {
			openCalls.Add(1)
			if route == cached {
				return nil, errors.New("cached route failed")
			}
			return nil, wantErr
		},
		nil,
	)
	if !errors.Is(err, wantErr) || source != cloudRouteSourceController || selected != fresh {
		t.Fatalf("route result = source:%q selected:%p err:%v", source, selected, err)
	}
	if resolveCalls.Load() != 1 || openCalls.Load() != 2 {
		t.Fatalf("resolve calls = %d, open calls = %d, want 1 and 2", resolveCalls.Load(), openCalls.Load())
	}
	var runtimeErr *clientruntime.Error
	if !errors.As(err, &runtimeErr) || runtimeErr.Code != clientruntime.ErrorUnavailable || !runtimeErr.Retryable ||
		!strings.Contains(runtimeErr.Message, "cached Cloud route failed") || !strings.Contains(runtimeErr.Message, "Controller Cloud route failed") {
		t.Fatalf("combined route failure = %#v", err)
	}
}

func TestShouldRefreshCloudRouteBoundaries(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want bool
	}{
		{name: "ice failure", err: errors.New("ICE failed"), want: true},
		{name: "edge unavailable", err: status.Error(codes.Unavailable, "edge unavailable"), want: true},
		{name: "permission denied", err: status.Error(codes.PermissionDenied, "grant rejected"), want: false},
		{name: "unauthenticated", err: status.Error(codes.Unauthenticated, "grant rejected"), want: false},
		{name: "canceled", err: context.Canceled, want: false},
		{name: "deadline", err: context.DeadlineExceeded, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := shouldRefreshCloudRoute(test.err); got != test.want {
				t.Fatalf("shouldRefreshCloudRoute(%v) = %v, want %v", test.err, got, test.want)
			}
		})
	}
}

func testCloudResolution(t *testing.T, edgeID string) *cloudclient.RouteResolution {
	t.Helper()
	resolution, err := cloudclient.NewCachedRoute(
		&cloudv1.EdgeLocator{EdgeId: edgeID, PublicEndpoint: "edge.example:443", ServerName: "edge.example", CaCertificatePem: []byte("ca")},
		&cloudv1.SignedEnvelope{KeyId: "daemon-key", Payload: []byte("grant"), Signature: []byte("signature")},
	)
	if err != nil {
		t.Fatal(err)
	}
	return resolution
}

type recordingLocatorStore struct {
	stored chan []byte
}

func (store *recordingLocatorStore) StoreCloudEdgeLocator(_ context.Context, locator []byte) error {
	store.stored <- append([]byte(nil), locator...)
	return nil
}

func TestDialCloudRouteBackupFailoverDuringControllerOutageAndPromotesPrimary(t *testing.T) {
	mustEncodeLocator := func(edgeID, endpoint string) []byte {
		payload, err := cloudclient.EncodeEdgeLocator(&cloudv1.EdgeLocator{
			EdgeId: edgeID, PublicEndpoint: endpoint, ServerName: edgeID + ".example", CaCertificatePem: []byte("ca-" + edgeID),
		})
		if err != nil {
			t.Fatal(err)
		}
		return payload
	}
	grantPayload, err := proto.Marshal(&cloudv1.SignedEnvelope{KeyId: "daemon-key", Payload: []byte("grant"), Signature: []byte("signature")})
	if err != nil {
		t.Fatal(err)
	}
	primaryBytes := mustEncodeLocator("edge-primary", "primary.example:443")
	backupDeadBytes := mustEncodeLocator("edge-backup-1", "b1.example:443")
	backupLiveBytes := mustEncodeLocator("edge-backup-2", "b2.example:443")

	primary, err := cloudclient.NewCachedCapabilityRoute(primaryBytes, grantPayload)
	if err != nil {
		t.Fatal(err)
	}
	// Include invalid bytes, duplicate of primary, dead backup, and healthy backup.
	backups := buildBackupCloudRoutes(primary, [][]byte{
		[]byte("not-a-valid-locator"),
		primaryBytes, // same EdgeId as primary -> skipped
		backupDeadBytes,
		backupLiveBytes,
	}, grantPayload)
	if len(backups) != 2 {
		t.Fatalf("buildBackupCloudRoutes len = %d, want 2", len(backups))
	}

	var resolveCalls atomic.Int32
	var triedEdges []string
	var triedSources []cloudRouteSource
	opened, source, selected, err := dialCloudRouteWithBackups(
		context.Background(),
		primary,
		backups,
		func(context.Context) (*cloudclient.RouteResolution, error) {
			resolveCalls.Add(1)
			return nil, status.Error(codes.Unavailable, "controller outage")
		},
		func(_ context.Context, route *cloudclient.RouteResolution, src cloudRouteSource) (*openedCloudPeer, error) {
			edgeID := route.Locator().GetEdgeId()
			triedEdges = append(triedEdges, edgeID)
			triedSources = append(triedSources, src)
			if edgeID == "edge-backup-2" {
				return &openedCloudPeer{}, nil
			}
			return nil, status.Error(codes.Unavailable, "edge unreachable: "+edgeID)
		},
		nil,
	)
	if err != nil {
		t.Fatalf("dialCloudRouteWithBackups() error = %v", err)
	}
	if opened == nil || source != cloudRouteSourceBackup || selected == nil || selected.Locator().GetEdgeId() != "edge-backup-2" {
		t.Fatalf("unexpected failover result: opened=%p source=%q selected=%v", opened, source, selected)
	}
	if resolveCalls.Load() != 1 {
		t.Fatalf("resolve calls = %d, want 1", resolveCalls.Load())
	}
	if got := fmt.Sprint(triedEdges); got != "[edge-primary edge-backup-1 edge-backup-2]" {
		t.Fatalf("tried edges = %s, want [edge-primary edge-backup-1 edge-backup-2]", got)
	}
	if got := fmt.Sprint(triedSources); got != "[cached backup backup]" {
		t.Fatalf("tried sources = %s, want [cached backup backup]", got)
	}

	// Promote the winning backup Edge asynchronously and verify it is stored as primary.
	store := &recordingLocatorStore{stored: make(chan []byte, 1)}
	promoteBackupCloudEdgeLocator(context.Background(), clientruntime.SessionGeneration(7), store, selected)
	select {
	case promotedBytes := <-store.stored:
		promoted, decodeErr := cloudclient.DecodeEdgeLocator(promotedBytes)
		if decodeErr != nil {
			t.Fatalf("DecodeEdgeLocator(promoted): %v", decodeErr)
		}
		if promoted.GetEdgeId() != "edge-backup-2" || promoted.GetPublicEndpoint() != "b2.example:443" {
			t.Fatalf("promoted locator = %+v, want edge-backup-2", promoted)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("backup failover did not promote winning Edge locator to primary")
	}
}

func TestDialCloudRouteDoesNotUseBackupOnPermanentControllerRejection(t *testing.T) {
	primary := testCloudResolution(t, "edge-primary")
	backup := testCloudResolution(t, "edge-backup")
	wantErr := status.Error(codes.PermissionDenied, "credential rejected")
	var backupTried atomic.Int32
	opened, source, selected, err := dialCloudRouteWithBackups(
		context.Background(),
		primary,
		[]*cloudclient.RouteResolution{backup},
		func(context.Context) (*cloudclient.RouteResolution, error) { return nil, wantErr },
		func(_ context.Context, _ *cloudclient.RouteResolution, src cloudRouteSource) (*openedCloudPeer, error) {
			if src == cloudRouteSourceBackup {
				backupTried.Add(1)
				return &openedCloudPeer{}, nil
			}
			return nil, status.Error(codes.Unavailable, "primary down")
		},
		nil,
	)
	if opened != nil || source != cloudRouteSourceController || selected != nil || !errors.Is(err, wantErr) {
		t.Fatalf("unexpected result on permanent rejection: opened=%p source=%q err=%v", opened, source, err)
	}
	if backupTried.Load() != 0 {
		t.Fatalf("backup edge was tried %d times after permanent Controller rejection", backupTried.Load())
	}
}

func TestShouldTryBackupCloudEdgesStrictAllowlist(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{name: "nil err", ctx: context.Background(), err: nil, want: false},
		{name: "canceled outer ctx", ctx: canceledCtx, err: status.Error(codes.Unavailable, "down"), want: false},
		{name: "unavailable", ctx: context.Background(), err: status.Error(codes.Unavailable, "controller outage"), want: true},
		{name: "grpc deadline exceeded", ctx: context.Background(), err: status.Error(codes.DeadlineExceeded, "rpc timeout"), want: true},
		{name: "context deadline with live outer ctx", ctx: context.Background(), err: context.DeadlineExceeded, want: true},
		{name: "net error", ctx: context.Background(), err: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}, want: true},
		{name: "io EOF", ctx: context.Background(), err: io.EOF, want: true},
		{name: "syscall errno", ctx: context.Background(), err: syscall.ECONNRESET, want: true},
		{name: "failed precondition", ctx: context.Background(), err: status.Error(codes.FailedPrecondition, "daemon offline"), want: false},
		{name: "resource exhausted", ctx: context.Background(), err: status.Error(codes.ResourceExhausted, "quota reached"), want: false},
		{name: "permission denied", ctx: context.Background(), err: status.Error(codes.PermissionDenied, "denied"), want: false},
		{name: "unauthenticated", ctx: context.Background(), err: status.Error(codes.Unauthenticated, "unauth"), want: false},
		{name: "invalid argument", ctx: context.Background(), err: status.Error(codes.InvalidArgument, "bad request"), want: false},
		{name: "not found", ctx: context.Background(), err: status.Error(codes.NotFound, "daemon not found"), want: false},
		{name: "unimplemented", ctx: context.Background(), err: status.Error(codes.Unimplemented, "unsupported"), want: false},
		{name: "canceled rpc", ctx: context.Background(), err: status.Error(codes.Canceled, "canceled"), want: false},
		{name: "arbitrary non-network error", ctx: context.Background(), err: errors.New("unexpected controller rejection"), want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldTryBackupCloudEdges(tc.ctx, tc.err); got != tc.want {
				t.Fatalf("shouldTryBackupCloudEdges(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestDialCloudRouteBackupTimeoutFailsOverToNextBackup(t *testing.T) {
	prevTimeout := backupEdgeAttemptTimeout
	backupEdgeAttemptTimeout = 60 * time.Millisecond
	t.Cleanup(func() { backupEdgeAttemptTimeout = prevTimeout })

	primary := testCloudResolution(t, "edge-primary")
	backupSlow := testCloudResolution(t, "edge-backup-slow")
	backupFast := testCloudResolution(t, "edge-backup-fast")

	var tried []string
	opened, source, selected, err := dialCloudRouteWithBackups(
		context.Background(),
		primary,
		[]*cloudclient.RouteResolution{backupSlow, backupFast},
		func(context.Context) (*cloudclient.RouteResolution, error) {
			return nil, status.Error(codes.Unavailable, "controller outage")
		},
		func(attemptCtx context.Context, route *cloudclient.RouteResolution, _ cloudRouteSource) (*openedCloudPeer, error) {
			edgeID := route.Locator().GetEdgeId()
			tried = append(tried, edgeID)
			switch edgeID {
			case "edge-primary":
				return nil, status.Error(codes.Unavailable, "primary down")
			case "edge-backup-slow":
				// Block until the per-Edge timeout cancels attemptCtx.
				<-attemptCtx.Done()
				return nil, attemptCtx.Err()
			case "edge-backup-fast":
				return &openedCloudPeer{}, nil
			default:
				return nil, errors.New("unexpected edge")
			}
		},
		nil,
	)
	if err != nil {
		t.Fatalf("dialCloudRouteWithBackups() error = %v", err)
	}
	if opened == nil || source != cloudRouteSourceBackup || selected != backupFast {
		t.Fatalf("failover result = opened:%p source:%q selected:%v", opened, source, selected)
	}
	if got := fmt.Sprint(tried); got != "[edge-primary edge-backup-slow edge-backup-fast]" {
		t.Fatalf("tried = %s, want [edge-primary edge-backup-slow edge-backup-fast]", got)
	}
}
