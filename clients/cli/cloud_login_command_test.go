package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	cloud "github.com/anytty/anytty/access/cloud"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/access/localstate"
	"github.com/anytty/anytty/proto/access/apipb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestCloudLoginUsesDeviceCodeAndStoresOptionalSession(t *testing.T) {
	now := time.Now().UTC()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/device/code":
			writeCloudTestProto(t, writer, &cloudv1.BeginDeviceLoginResponse{
				DeviceCode: "device-code", UserCode: "ABCD-EFGH", VerificationUri: "https://cloud.example/app/activate?code=ABCD-EFGH",
				ExpiresAt: timestamppb.New(now.Add(10 * time.Minute)), IntervalSeconds: 1,
			})
		case "/api/device/token":
			writeCloudTestProto(t, writer, &cloudv1.PollDeviceLoginResponse{
				Status:  cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_APPROVED,
				Account: &cloudv1.AccountProfile{AccountId: "account-1", Email: "user@example.com"},
				Credential: &cloudv1.AccountTokenCredential{
					RefreshId: "refresh-1", AccessToken: "access-1", RefreshToken: []byte("refresh-token"),
					AccessExpiresAt: timestamppb.New(now.Add(time.Hour)), RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
				},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("ANYTTY_CLOUD_ORIGIN", server.URL)
	var output bytes.Buffer
	command := cloudLoginCommand()
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"--no-browser", "--device-name", "test-laptop"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := command.ExecuteContext(ctx); err != nil {
		t.Fatalf("cloud login: %v\n%s", err, output.String())
	}
	if !strings.Contains(output.String(), "ABCD-EFGH") || !strings.Contains(output.String(), "user@example.com") {
		t.Fatalf("login output = %q", output.String())
	}
	session, err := account.LoadSession(v3CloudAccountSessionPath())
	if err != nil {
		t.Fatal(err)
	}
	if session.Profile.AccountID != "account-1" || string(session.RefreshToken) != "refresh-token" {
		t.Fatalf("stored session = %+v", session)
	}
}

func TestCloudLogoutRemovesLocalSession(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("XDG_STATE_HOME", state)
	now := time.Now().UTC()
	path := v3CloudAccountSessionPath()
	if err := account.SaveSession(path, account.Session{
		SchemaVersion: account.SessionSchemaVersion, ControllerOrigin: "https://cloud.example",
		Profile: account.Profile{AccountID: "account-1"}, AccessToken: "access-1",
		AccessExpiresAt: now.Add(time.Hour), RefreshID: "refresh-1", RefreshToken: []byte("refresh-token"),
		RefreshExpiresAt: now.Add(24 * time.Hour), UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/account/logout" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		writeCloudTestProto(t, writer, &cloudv1.LogoutAccountResponse{})
	}))
	defer server.Close()
	session, err := account.LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	session.ControllerOrigin = server.URL
	if err := account.SaveSession(path, session); err != nil {
		t.Fatal(err)
	}
	command := cloudLogoutCommand()
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := account.LoadSession(path); err == nil {
		t.Fatal("logout retained the local session")
	}
}

func writeCloudTestProto(t *testing.T, writer http.ResponseWriter, message proto.Message) {
	t.Helper()
	payload, err := protojson.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(payload)
}

func TestCloudLoginNeverAcceptsPasswordFlags(t *testing.T) {
	command := cloudLoginCommand()
	for _, name := range []string{"password", "login", "token", "refresh-token"} {
		if command.Flags().Lookup(name) != nil {
			t.Fatalf("cloud login exposes --%s", name)
		}
	}
}

func makeTestEnrollmentRecord(t *testing.T, accountID, daemonID string) cloud.EnrollmentRecord {
	t.Helper()
	locator := &cloudv1.EdgeLocator{
		EdgeId: "edge-test", Name: "Test Edge", Region: "test",
		PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("test-ca"),
	}
	locatorBytes, err := proto.MarshalOptions{Deterministic: true}.Marshal(locator)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(locatorBytes)
	claimsBytes, err := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.DaemonBindingClaims{
		DaemonId: daemonID, AccountId: accountID, EdgeId: locator.GetEdgeId(), EdgeLocatorSha256: digest[:],
	})
	if err != nil {
		t.Fatal(err)
	}
	bindingBytes, err := proto.MarshalOptions{Deterministic: true}.Marshal(&cloudv1.SignedEnvelope{
		KeyId: "ctrl-key", Payload: claimsBytes, Signature: []byte("sig"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return cloud.EnrollmentRecord{
		Version:       3,
		DaemonID:      daemonID,
		AccountID:     accountID,
		DisplayName:   "test-host",
		DaemonBinding: bindingBytes,
		EdgeLocator:   locatorBytes,
		EnrolledAt:    time.Now().UTC(),
	}
}

func newTestDeviceLoginServer(t *testing.T, accountID, email, enrollCode string, enrollCalls *atomic.Int32) *httptest.Server {
	t.Helper()
	now := time.Now().UTC()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/device/code":
			writeCloudTestProto(t, writer, &cloudv1.BeginDeviceLoginResponse{
				DeviceCode: "device-code", UserCode: "ABCD-EFGH", VerificationUri: "https://cloud.example/app/activate?code=ABCD-EFGH",
				ExpiresAt: timestamppb.New(now.Add(10 * time.Minute)), IntervalSeconds: 1,
			})
		case "/api/device/token":
			writeCloudTestProto(t, writer, &cloudv1.PollDeviceLoginResponse{
				Status:  cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_APPROVED,
				Account: &cloudv1.AccountProfile{AccountId: accountID, Email: email},
				Credential: &cloudv1.AccountTokenCredential{
					RefreshId: "refresh-" + accountID, AccessToken: "access-" + accountID, RefreshToken: []byte("refresh-token-" + accountID),
					AccessExpiresAt: timestamppb.New(now.Add(time.Hour)), RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
				},
			})
		case "/api/daemons/enroll":
			if enrollCalls != nil {
				enrollCalls.Add(1)
			}
			if enrollCode == "" {
				http.Error(writer, `{"error":"cloud_daemon_limit_exhausted"}`, http.StatusTooManyRequests)
				return
			}
			writeCloudTestProto(t, writer, &cloudv1.CreateDaemonEnrollmentResponse{
				EnrollmentCode: enrollCode,
				ExpiresAt:      timestamppb.New(now.Add(10 * time.Minute)),
			})
		default:
			http.NotFound(writer, request)
		}
	}))
}

func TestCloudLoginAutoEnrollsAndPreSyncs(t *testing.T) {
	var enrollHTTP atomic.Int32
	server := newTestDeviceLoginServer(t, "account-auto", "auto@example.com", "ENROLL-1234", &enrollHTTP)
	defer server.Close()

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("ANYTTY_CLOUD_ORIGIN", server.URL)

	prevEnroll := cloudLoginEnrollLocal
	prevSync := cloudLoginSyncDevices
	t.Cleanup(func() {
		cloudLoginEnrollLocal = prevEnroll
		cloudLoginSyncDevices = prevSync
	})

	var enrolledCode string
	cloudLoginEnrollLocal = func(_ context.Context, _, _, code, _, recordPath string, _ cloud.EnrollmentProgressFunc) (cloud.EnrollmentRecord, error) {
		enrolledCode = code
		rec := makeTestEnrollmentRecord(t, "account-auto", "daemon-auto-1")
		if err := cloud.SaveRecord(recordPath, rec); err != nil {
			return cloud.EnrollmentRecord{}, err
		}
		return rec, nil
	}
	var syncedLocalDaemonID string
	cloudLoginSyncDevices = func(_ context.Context, opts accountpairing.SyncOptions) (accountpairing.SyncReport, error) {
		syncedLocalDaemonID = opts.LocalDaemonID
		return accountpairing.SyncReport{
			TotalDaemons:     3,
			PairedDaemonIDs:  []string{"daemon-peer-1"},
			OfflineDaemonIDs: []string{"daemon-peer-2"},
		}, nil
	}

	var output bytes.Buffer
	command := cloudLoginCommand()
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"--no-browser", "--device-name", "work-laptop"})
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud login: %v\n%s", err, output.String())
	}
	if enrollHTTP.Load() != 1 || enrolledCode != "ENROLL-1234" {
		t.Fatalf("auto-enroll http=%d code=%q", enrollHTTP.Load(), enrolledCode)
	}
	if syncedLocalDaemonID != "daemon-auto-1" {
		t.Fatalf("sync LocalDaemonID = %q, want daemon-auto-1", syncedLocalDaemonID)
	}
	if !strings.Contains(output.String(), "Enrolled this device in AnyTTY Cloud (pool=daemon-auto-1)") {
		t.Fatalf("output missing enrollment confirmation:\n%s", output.String())
	}
	if !strings.Contains(output.String(), "Synced offline credentials for 1 device(s) (1 offline)") {
		t.Fatalf("output missing pre-sync summary:\n%s", output.String())
	}
}

func TestCloudLoginClientOnlySkipsAutoEnroll(t *testing.T) {
	var enrollHTTP atomic.Int32
	server := newTestDeviceLoginServer(t, "account-client", "client@example.com", "SHOULD-NOT-USE", &enrollHTTP)
	defer server.Close()

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("ANYTTY_CLOUD_ORIGIN", server.URL)

	prevEnroll := cloudLoginEnrollLocal
	prevSync := cloudLoginSyncDevices
	t.Cleanup(func() {
		cloudLoginEnrollLocal = prevEnroll
		cloudLoginSyncDevices = prevSync
	})

	var enrollLocalCalls atomic.Int32
	cloudLoginEnrollLocal = func(context.Context, string, string, string, string, string, cloud.EnrollmentProgressFunc) (cloud.EnrollmentRecord, error) {
		enrollLocalCalls.Add(1)
		return cloud.EnrollmentRecord{}, nil
	}
	var syncCalls atomic.Int32
	cloudLoginSyncDevices = func(_ context.Context, _ accountpairing.SyncOptions) (accountpairing.SyncReport, error) {
		syncCalls.Add(1)
		return accountpairing.SyncReport{PairedDaemonIDs: []string{"daemon-1"}}, nil
	}

	var output bytes.Buffer
	command := cloudLoginCommand()
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"--no-browser", "--client-only"})
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud login --client-only: %v\n%s", err, output.String())
	}
	if enrollHTTP.Load() != 0 || enrollLocalCalls.Load() != 0 {
		t.Fatalf("--client-only unexpectedly enrolled: http=%d local=%d", enrollHTTP.Load(), enrollLocalCalls.Load())
	}
	if syncCalls.Load() != 1 {
		t.Fatalf("pre-sync calls = %d, want 1", syncCalls.Load())
	}
}

func TestCloudLoginGracefulDegradationWhenAutoEnrollFails(t *testing.T) {
	var enrollHTTP atomic.Int32
	server := newTestDeviceLoginServer(t, "account-limit", "limit@example.com", "CODE-LIMIT", &enrollHTTP)
	defer server.Close()

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("ANYTTY_CLOUD_ORIGIN", server.URL)

	prevEnroll := cloudLoginEnrollLocal
	prevSync := cloudLoginSyncDevices
	t.Cleanup(func() {
		cloudLoginEnrollLocal = prevEnroll
		cloudLoginSyncDevices = prevSync
	})

	cloudLoginEnrollLocal = func(context.Context, string, string, string, string, string, cloud.EnrollmentProgressFunc) (cloud.EnrollmentRecord, error) {
		return cloud.EnrollmentRecord{}, status.Error(codes.ResourceExhausted, "cloud_daemon_limit_exhausted")
	}
	cloudLoginSyncDevices = func(context.Context, accountpairing.SyncOptions) (accountpairing.SyncReport, error) {
		return accountpairing.SyncReport{}, nil
	}

	var stdout, stderr bytes.Buffer
	command := cloudLoginCommand()
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{"--no-browser"})
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud login must succeed despite auto-enroll failure: %v", err)
	}
	if _, err := account.LoadSession(v3CloudAccountSessionPath()); err != nil {
		t.Fatalf("session was not saved after auto-enroll degradation: %v", err)
	}
	if !strings.Contains(stderr.String(), "client-only mode") || !strings.Contains(stderr.String(), "anytty cloud enroll") {
		t.Fatalf("stderr missing graceful degradation hint:\n%s", stderr.String())
	}
}

func TestCloudLoginAccountSwitchIsolatesSyncedRoutesAndRevokesOldAccountHostGrants(t *testing.T) {
	var enrollHTTP atomic.Int32
	server := newTestDeviceLoginServer(t, "account-B", "b@example.com", "ENROLL-B", &enrollHTTP)
	defer server.Close()

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("ANYTTY_CLOUD_ORIGIN", server.URL)

	now := time.Now().UTC()
	// 1. Seed Account A session.
	if err := account.SaveSession(v3CloudAccountSessionPath(), account.Session{
		SchemaVersion: account.SessionSchemaVersion, ControllerOrigin: server.URL,
		Profile: account.Profile{AccountID: "account-A", Email: "a@example.com"},
		AccessToken: "access-A", AccessExpiresAt: now.Add(time.Hour),
		RefreshID: "ref-A", RefreshToken: []byte("refresh-A"), RefreshExpiresAt: now.Add(24 * time.Hour),
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	// 2. Seed Account A host enrollment record + AccessStore with 1 account-attested grant and 1 QR grant.
	if err := cloud.SaveRecord(v3CloudEnrollmentRecordPath(), makeTestEnrollmentRecord(t, "account-A", "daemon-A")); err != nil {
		t.Fatal(err)
	}
	localIdentity, err := remoteauth.LoadOrCreateLocalIdentity(v3RemoteIdentityDir())
	if err != nil {
		t.Fatal(err)
	}
	accessStore, err := remoteauth.LoadAccessStore(localstate.RemoteAccessDir(), localIdentity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	clientPubA, _, _ := ed25519.GenerateKey(rand.Reader)
	acctGrant, err := accessStore.IssuePersistentGrant(clientPubA, "acct-a-client", remoteauth.AccessPolicy{
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginAccountAttested,
	}, 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	clientPubQR, _, _ := ed25519.GenerateKey(rand.Reader)
	qrGrant, err := accessStore.IssuePersistentGrant(clientPubQR, "qr-offline-client", remoteauth.AccessPolicy{
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginQRClaim,
	}, 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := accessStore.Close(); err != nil {
		t.Fatal(err)
	}

	// 3. Seed endpoints.yaml with Account A cloud-only endpoint + hybrid endpoint (offline direct + Account A cloud).
	credStore := remoteauth.NewCredentialStore(v3RemoteCredentialDir())
	seedCred := func(ref, epID string) {
		t.Helper()
		cred, loadErr := credStore.LoadOrCreateIdentity(ref, epID, rand.Reader)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		grant, issueErr := remoteauth.Issue(localIdentity.PrivateKey, remoteauth.Claims{
			GrantID: "g-" + ref, IssuerDeviceID: localIdentity.DeviceID, IssuerDeviceFingerprint: localIdentity.Fingerprint,
			SubjectKeyFingerprint: cred.Identity.Fingerprint, Policy: remoteauth.DefaultPersistentPolicy(),
			IssuedAt: now, NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour), RevocationID: "r-" + ref, Nonce: "n-" + ref,
		})
		if issueErr != nil {
			t.Fatal(issueErr)
		}
		if _, bindErr := credStore.BindGrant(ref, grant, localIdentity.Fingerprint, now, remoteauth.BindGrantOptions{}); bindErr != nil {
			t.Fatal(bindErr)
		}
	}
	seedCred("account-acct-a-only", "acct-a-box")
	seedCred("pair-offline-direct", "hybrid-box")
	seedCred("account-acct-a-hybrid", "hybrid-box")

	idA := clientendpoint.DaemonIdentity{DeviceID: "dev-a", DeviceFingerprint: "ed25519-sha256:deva"}
	idHybrid := clientendpoint.DaemonIdentity{DeviceID: "dev-h", DeviceFingerprint: "ed25519-sha256:devh"}
	if err := clientendpoint.Save(clientendpoint.DefaultPath(), clientendpoint.Registry{
		Version: clientendpoint.RegistryVersion,
		Default: "local",
		Endpoints: map[clientendpoint.EndpointID]clientendpoint.Endpoint{
			"local":      clientendpoint.NewLocalEndpoint("local", "Local", "auto", clientendpoint.ConnectAuto),
			"acct-a-box": clientendpoint.NewManagedEndpoint("acct-a-box", "Account A Box", idA, idA.DeviceID, "account-acct-a-only", clientendpoint.RelayAuto, clientendpoint.ConnectOnDemand),
			"hybrid-box": {
				ID: "hybrid-box", Label: "Hybrid", LabelSource: clientendpoint.SourceUser, DaemonIdentity: idHybrid,
				ConnectMode: clientendpoint.ConnectOnDemand, Enabled: true,
				Routes: map[clientendpoint.RouteID]clientendpoint.AccessRoute{
					"direct": {
						ID: "direct", Kind: clientendpoint.RouteDirectQUIC, Enabled: true,
						Source: clientendpoint.SourceManual, PolicySource: clientendpoint.SourceManual,
						CredentialRef: "pair-offline-direct", SignalingAddresses: []string{"192.0.2.5:41120"}, ICETCPAddresses: []string{"192.0.2.5:41121"},
					},
					"cloud": {
						ID: "cloud", Kind: clientendpoint.RouteCloudQUIC, Enabled: true,
						Source: clientendpoint.SourceCloud, PolicySource: clientendpoint.SourceLocal,
						TargetDeviceID: idHybrid.DeviceID, CredentialRef: "account-acct-a-hybrid",
						RelayMode: clientendpoint.RelayAuto, RelayTransport: clientendpoint.RelayTransportTCP,
					},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	prevEnroll := cloudLoginEnrollLocal
	prevSync := cloudLoginSyncDevices
	t.Cleanup(func() {
		cloudLoginEnrollLocal = prevEnroll
		cloudLoginSyncDevices = prevSync
	})
	cloudLoginEnrollLocal = func(_ context.Context, _, _, _, _, recordPath string, _ cloud.EnrollmentProgressFunc) (cloud.EnrollmentRecord, error) {
		rec := makeTestEnrollmentRecord(t, "account-B", "daemon-B")
		if err := cloud.SaveRecord(recordPath, rec); err != nil {
			return cloud.EnrollmentRecord{}, err
		}
		return rec, nil
	}
	cloudLoginSyncDevices = func(context.Context, accountpairing.SyncOptions) (accountpairing.SyncReport, error) {
		return accountpairing.SyncReport{}, nil
	}

	var stdout, stderr bytes.Buffer
	command := cloudLoginCommand()
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{"--no-browser"})
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud login switch account: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}

	// Verify Account A synced routes & credentials were purged while offline direct-quic survived.
	reg, err := clientendpoint.Load(clientendpoint.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := reg.Endpoints["acct-a-box"]; exists {
		t.Fatal("Account A cloud-only endpoint survived account switch")
	}
	hybrid, exists := reg.Endpoints["hybrid-box"]
	if !exists {
		t.Fatal("hybrid endpoint with offline direct-quic was removed")
	}
	if _, hasCloud := hybrid.Routes["cloud"]; hasCloud {
		t.Fatal("Account A cloud-quic route survived account switch")
	}
	if _, hasDirect := hybrid.Routes["direct"]; !hasDirect {
		t.Fatal("offline direct-quic route was removed")
	}
	if _, err := credStore.Resolve("account-acct-a-only"); err == nil {
		t.Fatal("Account A credential survived account switch")
	}
	if _, err := credStore.Resolve("pair-offline-direct"); err != nil {
		t.Fatalf("offline direct credential was lost: %v", err)
	}

	// Verify enrollment switched to Account B.
	rec, err := cloud.LoadRecord(v3CloudEnrollmentRecordPath())
	if err != nil {
		t.Fatalf("LoadRecord after switch: %v", err)
	}
	if rec.AccountID != "account-B" || rec.DaemonID != "daemon-B" {
		t.Fatalf("enrollment record = %+v, want account-B / daemon-B", rec)
	}

	// Verify Account A host grant was revoked while QR grant survived active!
	reloadedStore, err := remoteauth.LoadAccessStore(localstate.RemoteAccessDir(), localIdentity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reloadedStore.Close() }()
	if !reloadedStore.Revoked(acctGrant.GrantID) {
		t.Fatal("Account A account-attested grant was NOT revoked on account switch")
	}
	if reloadedStore.Revoked(qrGrant.GrantID) {
		t.Fatal("manual QR pairing grant was unexpectedly revoked on account switch")
	}
}

func TestCloudLogoutCleansSyncedRoutesAndOptionalUnenroll(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	now := time.Now().UTC()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/account/logout" && request.Method == http.MethodPost {
			writeCloudTestProto(t, writer, &cloudv1.LogoutAccountResponse{})
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	// Seed session, enrollment, AccessStore grants, and endpoints.yaml.
	if err := account.SaveSession(v3CloudAccountSessionPath(), account.Session{
		SchemaVersion: account.SessionSchemaVersion, ControllerOrigin: server.URL,
		Profile: account.Profile{AccountID: "account-1"}, AccessToken: "access-1",
		AccessExpiresAt: now.Add(time.Hour), RefreshID: "ref-1", RefreshToken: []byte("refresh-1"),
		RefreshExpiresAt: now.Add(24 * time.Hour), UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := cloud.SaveRecord(v3CloudEnrollmentRecordPath(), makeTestEnrollmentRecord(t, "account-1", "daemon-1")); err != nil {
		t.Fatal(err)
	}
	localIdentity, err := remoteauth.LoadOrCreateLocalIdentity(v3RemoteIdentityDir())
	if err != nil {
		t.Fatal(err)
	}
	accessStore, err := remoteauth.LoadAccessStore(localstate.RemoteAccessDir(), localIdentity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pubAcct, _, _ := ed25519.GenerateKey(rand.Reader)
	acctGrant, err := accessStore.IssuePersistentGrant(pubAcct, "acct-client", remoteauth.AccessPolicy{
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginAccountAttested,
	}, 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	pubQR, _, _ := ed25519.GenerateKey(rand.Reader)
	qrGrant, err := accessStore.IssuePersistentGrant(pubQR, "qr-client", remoteauth.AccessPolicy{
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginQRClaim,
	}, 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	_ = accessStore.Close()

	idCloud := clientendpoint.DaemonIdentity{DeviceID: "dev-c", DeviceFingerprint: "ed25519-sha256:devc"}
	if err := clientendpoint.Save(clientendpoint.DefaultPath(), clientendpoint.Registry{
		Version: clientendpoint.RegistryVersion,
		Default: "local",
		Endpoints: map[clientendpoint.EndpointID]clientendpoint.Endpoint{
			"local":     clientendpoint.NewLocalEndpoint("local", "Local", "auto", clientendpoint.ConnectAuto),
			"cloud-box": clientendpoint.NewManagedEndpoint("cloud-box", "Cloud Box", idCloud, idCloud.DeviceID, "managed-cloud-1", clientendpoint.RelayAuto, clientendpoint.ConnectOnDemand),
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Default logout cleans synced routes but preserves local host enrollment.
	var out bytes.Buffer
	cmd := cloudLogoutCommand()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud logout: %v", err)
	}
	reg, err := clientendpoint.Load(clientendpoint.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := reg.Endpoints["cloud-box"]; exists {
		t.Fatal("cloud logout left synced cloud-box endpoint behind")
	}
	if _, exists := reg.Endpoints["local"]; !exists {
		t.Fatal("cloud logout removed local endpoint")
	}
	if _, err := cloud.LoadRecord(v3CloudEnrollmentRecordPath()); err != nil {
		t.Fatalf("default cloud logout removed local host enrollment: %v", err)
	}

	// `cloud logout --unenroll` removes host enrollment and revokes account-attested grants while preserving QR grants.
	var unenrollOut bytes.Buffer
	unenrollCmd := cloudLogoutCommand()
	unenrollCmd.SetOut(&unenrollOut)
	unenrollCmd.SetErr(&unenrollOut)
	unenrollCmd.SetArgs([]string{"--unenroll"})
	if err := unenrollCmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud logout --unenroll: %v", err)
	}
	if _, err := os.Stat(v3CloudEnrollmentRecordPath()); !os.IsNotExist(err) {
		t.Fatalf("cloud logout --unenroll left enrollment record behind: %v", err)
	}
	reloadedStore, err := remoteauth.LoadAccessStore(localstate.RemoteAccessDir(), localIdentity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reloadedStore.Close() }()
	if !reloadedStore.Revoked(acctGrant.GrantID) {
		t.Fatal("cloud logout --unenroll did not revoke account-attested grant")
	}
	if reloadedStore.Revoked(qrGrant.GrantID) {
		t.Fatal("cloud logout --unenroll revoked manual QR grant")
	}
}

type fakeLocalCloudSession struct {
	disables atomic.Int32
	enables  atomic.Int32
}

func (f *fakeLocalCloudSession) RemoteCloudStatus(context.Context, *apipb.RemoteCloudStatusCommand) (*apipb.RemoteCloudStatusResult, error) {
	return &apipb.RemoteCloudStatusResult{}, nil
}
func (f *fakeLocalCloudSession) RemoteCloudEnable(context.Context, *apipb.RemoteCloudEnableCommand) (*apipb.RemoteCloudStatusResult, error) {
	f.enables.Add(1)
	return &apipb.RemoteCloudStatusResult{Ready: true}, nil
}
func (f *fakeLocalCloudSession) RemoteCloudDisable(context.Context, *apipb.RemoteCloudDisableCommand) (*apipb.RemoteCloudStatusResult, error) {
	f.disables.Add(1)
	return &apipb.RemoteCloudStatusResult{}, nil
}
func (f *fakeLocalCloudSession) RemoteCloudEdges(context.Context, *apipb.RemoteCloudEdgesCommand) (*apipb.RemoteCloudEdgesResult, error) {
	return &apipb.RemoteCloudEdgesResult{}, nil
}
func (f *fakeLocalCloudSession) RemoteCloudPreferEdge(context.Context, *apipb.RemoteCloudPreferEdgeCommand) (*apipb.RemoteCloudEdgesResult, error) {
	return &apipb.RemoteCloudEdgesResult{}, nil
}
func (f *fakeLocalCloudSession) RemoteCloudReselectEdge(context.Context, *apipb.RemoteCloudReselectEdgeCommand) (*apipb.RemoteCloudEdgesResult, error) {
	return &apipb.RemoteCloudEdgesResult{}, nil
}

func TestCloudLogoutUnenrollFailsClosedWhenRevocationFails(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	if err := cloud.SaveRecord(v3CloudEnrollmentRecordPath(), makeTestEnrollmentRecord(t, "account-1", "daemon-1")); err != nil {
		t.Fatal(err)
	}

	prevRevoke := cloudLoginRevokeHostGrants
	t.Cleanup(func() { cloudLoginRevokeHostGrants = prevRevoke })
	cloudLoginRevokeHostGrants = func(context.Context, *string, *string) (int, error) {
		return 0, status.Error(codes.Internal, "simulated access store lock failure")
	}

	var out bytes.Buffer
	cmd := cloudLogoutCommand()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--unenroll"})
	if err := cmd.ExecuteContext(context.Background()); err == nil {
		t.Fatal("cloud logout --unenroll succeeded despite grant revocation failure")
	}
	// Fail-closed: enrollment record MUST still exist!
	if _, err := cloud.LoadRecord(v3CloudEnrollmentRecordPath()); err != nil {
		t.Fatalf("enrollment record was deleted despite revocation failure: %v", err)
	}
}

func TestCloudLogoutCleansSyncedRoutesEvenWhenSessionMissingOrMalformedAndStopsLivePool(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	// Write a malformed session file.
	sessionPath := v3CloudAccountSessionPath()
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, []byte("{corrupt-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cloud.SaveRecord(v3CloudEnrollmentRecordPath(), makeTestEnrollmentRecord(t, "account-1", "daemon-1")); err != nil {
		t.Fatal(err)
	}
	// Orphaned account-* credential with missing endpoints.yaml.
	credStore := remoteauth.NewCredentialStore(v3RemoteCredentialDir())
	if _, err := credStore.LoadOrCreateIdentity("account-orphan-logout", "ep-orphan", rand.Reader); err != nil {
		t.Fatal(err)
	}

	fakePool := &fakeLocalCloudSession{}
	prevControl := cloudLoginControlPool
	t.Cleanup(func() { cloudLoginControlPool = prevControl })
	cloudLoginControlPool = func(cmd *cobra.Command, _, _, _ *string, call func(context.Context, localApplicationSession) (*apipb.RemoteCloudStatusResult, error)) (cloudStatusView, error) {
		_, err := call(cmd.Context(), fakePool)
		return cloudStatusView{}, err
	}

	var out bytes.Buffer
	cmd := cloudLogoutCommand()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--unenroll"})
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud logout --unenroll with malformed session: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(sessionPath); !os.IsNotExist(err) {
		t.Fatalf("malformed session file was not deleted: %v", err)
	}
	if _, err := credStore.Resolve("account-orphan-logout"); err == nil {
		t.Fatal("orphaned account-* credential was not cleaned up")
	}
	if fakePool.disables.Load() != 1 {
		t.Fatalf("RemoteCloudDisable calls = %d, want 1", fakePool.disables.Load())
	}
}

func TestCloudLoginAccountSwitchStopsLivePoolAndKeepsDisabledIfNewEnrollFails(t *testing.T) {
	var enrollHTTP atomic.Int32
	server := newTestDeviceLoginServer(t, "account-B", "b@example.com", "CODE-B", &enrollHTTP)
	defer server.Close()

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("ANYTTY_CLOUD_ORIGIN", server.URL)

	// Malformed previous session + Account A enrollment + orphaned account-* credential.
	sessionPath := v3CloudAccountSessionPath()
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, []byte("{corrupt-session"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cloud.SaveRecord(v3CloudEnrollmentRecordPath(), makeTestEnrollmentRecord(t, "account-A", "daemon-A")); err != nil {
		t.Fatal(err)
	}
	credStore := remoteauth.NewCredentialStore(v3RemoteCredentialDir())
	if _, err := credStore.LoadOrCreateIdentity("account-prev-malformed", "ep-prev", rand.Reader); err != nil {
		t.Fatal(err)
	}

	fakePool := &fakeLocalCloudSession{}
	prevControl := cloudLoginControlPool
	prevEnroll := cloudLoginEnrollLocal
	prevSync := cloudLoginSyncDevices
	t.Cleanup(func() {
		cloudLoginControlPool = prevControl
		cloudLoginEnrollLocal = prevEnroll
		cloudLoginSyncDevices = prevSync
	})
	cloudLoginControlPool = func(cmd *cobra.Command, _, _, _ *string, call func(context.Context, localApplicationSession) (*apipb.RemoteCloudStatusResult, error)) (cloudStatusView, error) {
		_, err := call(cmd.Context(), fakePool)
		return cloudStatusView{}, err
	}
	cloudLoginEnrollLocal = func(context.Context, string, string, string, string, string, cloud.EnrollmentProgressFunc) (cloud.EnrollmentRecord, error) {
		return cloud.EnrollmentRecord{}, status.Error(codes.ResourceExhausted, "cloud_daemon_limit_exhausted")
	}
	cloudLoginSyncDevices = func(context.Context, accountpairing.SyncOptions) (accountpairing.SyncReport, error) {
		return accountpairing.SyncReport{}, nil
	}

	var stdout, stderr bytes.Buffer
	cmd := cloudLoginCommand()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--no-browser"})
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cloud login should gracefully degrade: %v", err)
	}
	// Malformed previous session triggered cleanup.
	if _, err := credStore.Resolve("account-prev-malformed"); err == nil {
		t.Fatal("malformed previous session did not trigger CleanupAccountState")
	}
	// Live pool was stopped for Account A and NOT re-enabled because Account B enrollment failed!
	if fakePool.disables.Load() != 1 {
		t.Fatalf("RemoteCloudDisable calls = %d, want 1", fakePool.disables.Load())
	}
	if fakePool.enables.Load() != 0 {
		t.Fatalf("RemoteCloudEnable calls = %d, want 0 after failed Account B enroll", fakePool.enables.Load())
	}
}

func TestRenderCloudLoginQRProducesSquareQRAndRespectsTerminalBounds(t *testing.T) {
	const activateURI = "https://cloud.anytty.com/app/activate?code=ABCD-EFGH"

	rendered, modules, rows, err := renderCloudLoginQR(activateURI)
	if err != nil {
		t.Fatalf("renderCloudLoginQR: %v", err)
	}
	if modules < 23 || rows != (modules+1)/2 {
		t.Fatalf("unexpected QR geometry: modules=%d rows=%d", modules, rows)
	}
	if rows+6 > 24 {
		t.Fatalf("QR with prompt overhead (%d rows) must fit on a standard 80x24 terminal", rows+6)
	}
	lines := strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	if len(lines) != rows {
		t.Fatalf("rendered line count = %d, want %d", len(lines), rows)
	}
	// First column of every row must start with a white quiet-zone cell (top & bottom light -> "\x1b[47m ").
	for i, line := range lines {
		if !strings.HasPrefix(line, "\x1b[47m ") {
			t.Fatalf("line %d missing 1-module white quiet zone on left edge: %q", i, line)
		}
		if !strings.HasSuffix(line, "\x1b[0m") {
			t.Fatalf("line %d missing ANSI reset: %q", i, line)
		}
	}

	// Non-TTY buffer falls back to text-only without error.
	var nonTTY bytes.Buffer
	if writeCloudLoginQRIfFits(&nonTTY, activateURI) {
		t.Fatal("writeCloudLoginQRIfFits should return false for non-TTY buffer")
	}
	if nonTTY.Len() != 0 {
		t.Fatalf("expected empty non-TTY buffer, got %q", nonTTY.String())
	}

	// Interactive terminal: too small -> returns false; standard 80x24 -> writes QR.
	prevIsTerm := v3PairOutputIsTerminal
	prevSize := v3PairTerminalSize
	t.Cleanup(func() {
		v3PairOutputIsTerminal = prevIsTerm
		v3PairTerminalSize = prevSize
	})
	v3PairOutputIsTerminal = func(io.Writer) bool { return true }

	v3PairTerminalSize = func(io.Writer) (int, int, bool) { return 20, 10, true }
	var smallTerm bytes.Buffer
	if writeCloudLoginQRIfFits(&smallTerm, activateURI) {
		t.Fatal("writeCloudLoginQRIfFits should fall back on small terminal")
	}

	v3PairTerminalSize = func(io.Writer) (int, int, bool) { return 80, 24, true }
	var standardTerm bytes.Buffer
	if !writeCloudLoginQRIfFits(&standardTerm, activateURI) {
		t.Fatal("writeCloudLoginQRIfFits should render QR on standard 80x24 terminal")
	}
	if !strings.Contains(standardTerm.String(), "AnyTTY mobile app") || !strings.Contains(standardTerm.String(), "\x1b[40m") {
		t.Fatalf("unexpected terminal QR output: %q", standardTerm.String())
	}
}
