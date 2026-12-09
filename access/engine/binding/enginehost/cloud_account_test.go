package enginehost

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cloudadapter "github.com/anytty/anytty/access/engine/adapter/cloud"
	"github.com/anytty/anytty/access/engine/binding"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/access/transport/ticket"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/bindingpb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type memoryMobilePlatform struct {
	mu               sync.Mutex
	registryBlob     []byte
	appState         map[string][]byte
	credentials      map[string]*memoryPlatformCred
	failAppStateLoad bool
}

type memoryPlatformCred struct {
	endpointID              string
	priv                    ed25519.PrivateKey
	pub                     ed25519.PublicKey
	fingerprint             string
	capabilityGrant         string
	cloudRouteGrant         []byte
	cloudEdgeLocator        []byte
	backupCloudEdgeLocators [][]byte
	accountRoute            []byte
}

func newMemoryMobilePlatform() *memoryMobilePlatform {
	return &memoryMobilePlatform{
		appState:    make(map[string][]byte),
		credentials: make(map[string]*memoryPlatformCred),
	}
}

func (p *memoryMobilePlatform) serve(ctx context.Context, broker *binding.PlatformBroker) {
	for {
		raw, err := broker.NextRequest(ctx)
		if err != nil {
			return
		}
		req := &bindingpb.PlatformRequest{}
		if err := proto.Unmarshal(raw, req); err != nil {
			continue
		}
		resp := p.handle(req)
		encoded, err := proto.Marshal(resp)
		if err != nil {
			continue
		}
		_ = broker.Complete(encoded)
	}
}

func (p *memoryMobilePlatform) handle(req *bindingpb.PlatformRequest) *bindingpb.PlatformResponse {
	p.mu.Lock()
	defer p.mu.Unlock()
	resp := &bindingpb.PlatformResponse{RequestId: req.GetRequestId()}
	switch value := req.GetRequest().(type) {
	case *bindingpb.PlatformRequest_EndpointRegistryLoad:
		resp.Response = &bindingpb.PlatformResponse_EndpointRegistry{
			EndpointRegistry: &bindingpb.EndpointRegistryLoaded{
				RegistryProto: append([]byte(nil), p.registryBlob...),
			},
		}
	case *bindingpb.PlatformRequest_EndpointRegistryStore:
		p.registryBlob = append([]byte(nil), value.EndpointRegistryStore.GetRegistryProto()...)
		for _, ref := range value.EndpointRegistryStore.GetDeleteCredentialRefs() {
			delete(p.credentials, ref)
		}
	case *bindingpb.PlatformRequest_AppStateLoad:
		if p.failAppStateLoad {
			resp.Error = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE, Message: "secure storage unavailable"}
			return resp
		}
		data, ok := p.appState[value.AppStateLoad.GetKey()]
		resp.Response = &bindingpb.PlatformResponse_AppState{
			AppState: &bindingpb.AppStateLoaded{
				Payload: append([]byte(nil), data...),
				Found:   ok,
			},
		}
	case *bindingpb.PlatformRequest_AppStateStore:
		if value.AppStateStore.GetDelete() {
			delete(p.appState, value.AppStateStore.GetKey())
		} else {
			p.appState[value.AppStateStore.GetKey()] = append([]byte(nil), value.AppStateStore.GetPayload()...)
		}
	case *bindingpb.PlatformRequest_CredentialPrepare:
		ref := value.CredentialPrepare.GetCredentialRef()
		epID := value.CredentialPrepare.GetEndpointId()
		cred, ok := p.credentials[ref]
		newlyCreated := false
		if !ok {
			pub, priv, _ := ed25519.GenerateKey(rand.Reader)
			cred = &memoryPlatformCred{
				endpointID:  epID,
				priv:        priv,
				pub:         pub,
				fingerprint: remoteauth.Fingerprint(pub),
			}
			p.credentials[ref] = cred
			newlyCreated = true
		}
		resp.Response = &bindingpb.PlatformResponse_Credential{
			Credential: cred.toProto(ref, newlyCreated),
		}
	case *bindingpb.PlatformRequest_CredentialResolve:
		ref := value.CredentialResolve.GetCredentialRef()
		cred, ok := p.credentials[ref]
		if !ok || cred.capabilityGrant == "" {
			resp.Error = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_UNAUTHORIZED, Message: "credential missing"}
			return resp
		}
		resp.Response = &bindingpb.PlatformResponse_Credential{
			Credential: cred.toProto(ref, false),
		}
	case *bindingpb.PlatformRequest_CredentialBind:
		ref := value.CredentialBind.GetCredentialRef()
		cred, ok := p.credentials[ref]
		if !ok {
			resp.Error = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_UNAUTHORIZED, Message: "identity missing"}
			return resp
		}
		cred.capabilityGrant = value.CredentialBind.GetCapabilityGrant()
		cred.cloudRouteGrant = append([]byte(nil), value.CredentialBind.GetCloudRouteGrant()...)
		cred.cloudEdgeLocator = append([]byte(nil), value.CredentialBind.GetCloudEdgeLocator()...)
		cred.backupCloudEdgeLocators = cloneByteSlices(value.CredentialBind.GetBackupCloudEdgeLocators())
		cred.accountRoute = append([]byte(nil), value.CredentialBind.GetAccountRoute()...)
		resp.Response = &bindingpb.PlatformResponse_Credential{
			Credential: cred.toProto(ref, false),
		}
	case *bindingpb.PlatformRequest_CredentialSign:
		ref := value.CredentialSign.GetCredentialRef()
		cred, ok := p.credentials[ref]
		if !ok {
			resp.Error = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_UNAUTHORIZED, Message: "credential missing"}
			return resp
		}
		sig := ed25519.Sign(cred.priv, value.CredentialSign.GetPayload())
		resp.Response = &bindingpb.PlatformResponse_CredentialSign{
			CredentialSign: &bindingpb.CredentialSignResponse{Signature: sig},
		}
	case *bindingpb.PlatformRequest_CredentialDelete:
		delete(p.credentials, value.CredentialDelete.GetCredentialRef())
	default:
		resp.Error = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_INVALID_REQUEST, Message: "unsupported request"}
	}
	return resp
}

func (c *memoryPlatformCred) toProto(ref string, newlyCreated bool) *bindingpb.CredentialRecord {
	return &bindingpb.CredentialRecord{
		EndpointId:              c.endpointID,
		CredentialRef:           ref,
		PublicKey:               append([]byte(nil), c.pub...),
		KeyFingerprint:          c.fingerprint,
		CapabilityGrant:         c.capabilityGrant,
		NewlyCreated:            newlyCreated,
		CloudRouteGrant:         append([]byte(nil), c.cloudRouteGrant...),
		CloudEdgeLocator:        append([]byte(nil), c.cloudEdgeLocator...),
		BackupCloudEdgeLocators: cloneByteSlices(c.backupCloudEdgeLocators),
		AccountRoute:            append([]byte(nil), c.accountRoute...),
	}
}

func TestCloudAccountLoginSyncLogoutAndAccountSwitch(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	devicePub, devicePriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	deviceFingerprint := remoteauth.Fingerprint(devicePub)

	edge1 := &cloudv1.EdgeLocator{
		EdgeId: "edge-us", Name: "US Edge", Region: "us",
		PublicEndpoint: "us.edge.example:41102", ServerName: "us.edge.example", CaCertificatePem: []byte("ca-us"),
	}
	edge2 := &cloudv1.EdgeLocator{
		EdgeId: "edge-eu", Name: "EU Edge", Region: "eu",
		PublicEndpoint: "eu.edge.example:41102", ServerName: "eu.edge.example", CaCertificatePem: []byte("ca-eu"),
	}

	var pollCount atomic.Int32
	var activeAccountID atomic.Value
	activeAccountID.Store("acct-alpha")
	var attestationCalls atomic.Int32
	var logoutCalls atomic.Int32

	writeProtoJSON := func(w http.ResponseWriter, msg proto.Message) {
		payload, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(msg)
		if err != nil {
			t.Fatalf("marshal protojson: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/device/code":
			writeProtoJSON(w, &cloudv1.BeginDeviceLoginResponse{
				DeviceCode:      "dev-code-123",
				UserCode:        "ABCD-EFGH",
				VerificationUri: "https://cloud.anytty.com/device",
				ExpiresAt:       timestamppb.New(now.Add(10 * time.Minute)),
				IntervalSeconds: 5,
			})
		case "/api/device/token":
			n := pollCount.Add(1)
			if n == 1 {
				writeProtoJSON(w, &cloudv1.PollDeviceLoginResponse{
					Status:          cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_PENDING,
					IntervalSeconds: 5,
				})
				return
			}
			acctID := activeAccountID.Load().(string)
			writeProtoJSON(w, &cloudv1.PollDeviceLoginResponse{
				Status: cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_APPROVED,
				Account: &cloudv1.AccountProfile{
					AccountId:   acctID,
					Email:       acctID + "@example.com",
					DisplayName: "User " + acctID,
				},
				Credential: &cloudv1.AccountTokenCredential{
					AccessToken:      "access-" + acctID,
					AccessExpiresAt:  timestamppb.New(now.Add(1 * time.Hour)),
					RefreshId:        "refresh-id-" + acctID,
					RefreshToken:     []byte("refresh-secret-" + acctID),
					RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
				},
			})
		case "/api/daemons":
			acctID := activeAccountID.Load().(string)
			writeProtoJSON(w, &cloudv1.ListMyDaemonsResponse{
				Daemons: []*cloudv1.ManagedDaemon{
					{
						Daemon: &cloudv1.DaemonRecord{
							DaemonId:          "daemon-online",
							AccountId:         acctID,
							DisplayName:       "Work Mac",
							DeviceId:          "device-online",
							DeviceFingerprint: deviceFingerprint,
							State:             cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
						},
						Runtime:     &cloudv1.DaemonRuntimeProjection{Online: true, EdgeId: "edge-us"},
						EdgeLocator: edge1,
					},
					{
						Daemon: &cloudv1.DaemonRecord{
							DaemonId:          "daemon-offline",
							AccountId:         acctID,
							DisplayName:       "Home Server",
							DeviceId:          "device-offline",
							DeviceFingerprint: "ed25519-sha256:offline",
							State:             cloudv1.DaemonState_DAEMON_STATE_ACTIVE,
						},
						Runtime:     &cloudv1.DaemonRuntimeProjection{Online: false},
						EdgeLocator: edge2,
					},
				},
			})
		case "/api/account/device-attestation":
			attestationCalls.Add(1)
			var req cloudv1.IssueAccountDeviceAttestationRequest
			var raw map[string]any
			_ = json.NewDecoder(r.Body).Decode(&raw)
			bodyBytes, _ := json.Marshal(raw)
			_ = (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(bodyBytes, &req)
			acctID := activeAccountID.Load().(string)
			writeProtoJSON(w, &cloudv1.IssueAccountDeviceAttestationResponse{
				Attestation: &cloudv1.AccountDeviceAttestation{
					AccountId:       acctID,
					DaemonId:        req.GetDaemonId(),
					ClientPublicKey: req.GetClientPublicKey(),
					KeyId:           "key-1",
					IssuedAt:        timestamppb.New(now),
					ExpiresAt:       timestamppb.New(now.Add(4 * time.Minute)),
				},
			})
		case "/api/account/logout":
			logoutCalls.Add(1)
			writeProtoJSON(w, &cloudv1.LogoutAccountResponse{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var bootstrapCalls atomic.Int32
	bootstrap := func(_ context.Context, _ *cloudclient.Client, req cloudadapter.AccountBootstrapRequest) (remoteauth.ClientAccountResult, error) {
		bootstrapCalls.Add(1)
		claims := remoteauth.Claims{
			Version:                 3,
			GrantID:                 "grant-mobile-sync",
			IssuerDeviceID:          "daemon-online",
			IssuerDeviceFingerprint: deviceFingerprint,
			SubjectKeyFingerprint:   req.Identity.Fingerprint,
			Policy: remoteauth.AccessPolicy{
				Level:  remoteauth.AccessLevelFull,
				Mode:   remoteauth.GrantModePersistent,
				Origin: remoteauth.GrantOriginAccountAttested,
			},
			IssuedAt:     now,
			NotBefore:    now.Add(-time.Minute),
			ExpiresAt:    now.Add(90 * 24 * time.Hour),
			RevocationID: "grant-mobile-sync",
			Nonce:        "nonce-mobile-sync",
		}
		grant, err := remoteauth.Issue(devicePriv, claims)
		if err != nil {
			t.Fatalf("remoteauth.Issue: %v", err)
		}
		signerIdentity, err := remoteauth.NewIdentity("device-online", devicePriv)
		if err != nil {
			t.Fatalf("remoteauth.NewIdentity: %v", err)
		}
		cloudRouteGrantEnv, err := ticket.SignCloudRouteGrant(signerIdentity, &cloudv1.CloudRouteGrantClaims{
			GrantId:         "cloud-route-mobile-sync",
			DaemonId:        "daemon-online",
			ClientPublicKey: append([]byte(nil), req.Identity.PublicKey...),
			Product:         req.AttestationProduct,
			IssuedAt:        timestamppb.New(now.Add(-time.Minute)),
			ExpiresAt:       timestamppb.New(now.Add(time.Hour)),
		})
		if err != nil {
			t.Fatalf("SignCloudRouteGrant: %v", err)
		}
		cloudRouteGrantBytes, _ := proto.Marshal(cloudRouteGrantEnv)
		edgeBytes, _ := cloudclient.EncodeEdgeLocator(edge1)
		return remoteauth.ClientAccountResult{
			Grant:                 grant,
			GrantID:               claims.GrantID,
			SubjectKeyFingerprint: claims.SubjectKeyFingerprint,
			Policy:                claims.Policy,
			ExpiresAt:             claims.ExpiresAt,
			DevicePublicKey:       devicePub,
			CloudRouteGrant:       cloudRouteGrantBytes,
			CloudEdgeLocator:      edgeBytes,
			AccountRoute: &remoteauthpb.AccountRouteProjection{
				Identity: &remoteauthpb.EndpointDaemonIdentity{
					DeviceId:          "device-online",
					DeviceFingerprint: deviceFingerprint,
					DevicePublicKey:   devicePub,
				},
				Routes: []*remoteauthpb.EndpointRouteConfigV1{
					{
						SchemaVersion: 1,
						RouteId:       "cloud",
						Enabled:       true,
						Source:        remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD,
						Route: &remoteauthpb.EndpointRouteConfigV1_CloudQuic{
							CloudQuic: &remoteauthpb.CloudQUICRouteConfig{
								TargetDeviceId: "device-online",
								RelayMode:      remoteauthpb.CloudRelayMode_CLOUD_RELAY_MODE_AUTO,
							},
						},
					},
				},
			},
		}, nil
	}

	platform := newMemoryMobilePlatform()
	broker := binding.NewPlatformBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go platform.serve(ctx, broker)

	host, err := New(Options{
		Broker:               broker,
		ClientName:           "anytty-android",
		CredentialPrefix:     "android-access-",
		CloudProduct:         cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID,
		DefaultCloudOrigin:   srv.URL,
		AccountHTTPClient:    srv.Client(),
		AccountSyncBootstrap: bootstrap,
		AccountSyncCloud:     &cloudclient.Client{},
		CloudProfileResolve: func(_ context.Context, reference string) (*bindingpb.CloudProfileRecord, error) {
			if reference != "default" {
				return nil, context.DeadlineExceeded
			}
			return &bindingpb.CloudProfileRecord{
				AccountProfileRef:    "default",
				ControllerAddress:    "cloud.anytty.com:443",
				ControllerServerName: "cloud.anytty.com",
			}, nil
		},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	var disconnectedMu sync.Mutex
	var disconnectedEndpoints []endpoint.EndpointID
	host.disconnectEndpointFn = func(_ context.Context, epID endpoint.EndpointID) error {
		disconnectedMu.Lock()
		disconnectedEndpoints = append(disconnectedEndpoints, epID)
		disconnectedMu.Unlock()
		return nil
	}

	// Seed an offline LAN/QR-paired endpoint BEFORE login — must NEVER be deleted on logout!
	lanPub, _, _ := ed25519.GenerateKey(rand.Reader)
	_, err = host.UpsertEndpoint(ctx, &bindingpb.EndpointUpsertRequest{
		RequestId: "seed-lan",
		Endpoint: &remoteauthpb.EndpointConfigV1{
			SchemaVersion: 1,
			EndpointId:    "lan-box",
			Label:         "LAN Box",
			ConnectMode:   remoteauthpb.EndpointConnectMode_ENDPOINT_CONNECT_MODE_ON_DEMAND,
			Enabled:       true,
			Identity: &remoteauthpb.EndpointDaemonIdentity{
				DeviceId:          "device-lan",
				DeviceFingerprint: remoteauth.Fingerprint(lanPub),
			},
			Routes: []*remoteauthpb.EndpointRouteConfigV1{
				{
					SchemaVersion: 1,
					RouteId:       "direct",
					Enabled:       true,
					Source:        remoteauthpb.EndpointSource_ENDPOINT_SOURCE_BOOTSTRAP,
					CredentialRef: "android-access-lan",
					Route: &remoteauthpb.EndpointRouteConfigV1_DirectQuic{
						DirectQuic: &remoteauthpb.DirectQUICRouteConfig{
							SignalingAddresses: []string{"192.168.1.50:41120"},
							IceTcpAddresses:    []string{"192.168.1.50:41121"},
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("seed LAN endpoint: %v", err)
	}

	// 1. Initially signed out.
	initialStatus, err := host.GetCloudAccountStatus(ctx, &bindingpb.CloudAccountStatusGetRequest{RequestId: "st-0"})
	if err != nil {
		t.Fatalf("GetCloudAccountStatus: %v", err)
	}
	if initialStatus.GetSignedIn() {
		t.Fatal("expected signed_in=false before login")
	}

	// 2. Start Device Code login.
	loginStart, err := host.StartCloudAccountLogin(ctx, &bindingpb.CloudAccountLoginStartRequest{
		RequestId:  "login-start-1",
		DeviceName: "Pixel 9",
	})
	if err != nil {
		t.Fatalf("StartCloudAccountLogin: %v", err)
	}
	if loginStart.GetUserCode() != "ABCD-EFGH" || loginStart.GetDeviceCode() != "dev-code-123" {
		t.Fatalf("unexpected login start: %+v", loginStart)
	}

	// 3. Poll once -> pending, poll twice -> approved.
	poll1, err := host.PollCloudAccountLogin(ctx, &bindingpb.CloudAccountLoginPollRequest{
		RequestId:  "poll-1",
		DeviceCode: loginStart.GetDeviceCode(),
	})
	if err != nil || poll1.GetStatus() != "pending" {
		t.Fatalf("poll1 = %+v, err = %v; want pending", poll1, err)
	}
	poll2, err := host.PollCloudAccountLogin(ctx, &bindingpb.CloudAccountLoginPollRequest{
		RequestId:  "poll-2",
		DeviceCode: loginStart.GetDeviceCode(),
	})
	if err != nil || poll2.GetStatus() != "approved" || poll2.GetAccount().GetAccountId() != "acct-alpha" {
		t.Fatalf("poll2 = %+v, err = %v; want approved acct-alpha", poll2, err)
	}

	// 4. Sync account devices -> pairs online device with backup Edge locators, reports offline device.
	sync1, err := host.SyncCloudAccountDevices(ctx, &bindingpb.CloudAccountDevicesSyncRequest{RequestId: "sync-1"})
	if err != nil {
		t.Fatalf("SyncCloudAccountDevices: %v", err)
	}
	if sync1.GetPairedCount() != 1 || sync1.GetAlreadySyncedCount() != 0 || sync1.GetOfflineCount() != 1 || sync1.GetFailedCount() != 0 {
		t.Fatalf("sync1 counts = paired:%d already:%d offline:%d failed:%d",
			sync1.GetPairedCount(), sync1.GetAlreadySyncedCount(), sync1.GetOfflineCount(), sync1.GetFailedCount())
	}

	// Verify synced endpoint is in registry AND backup Edge locators are stored on its platform credential!
	regResp, err := host.GetEndpointRegistry(ctx, &bindingpb.EndpointRegistryGetRequest{RequestId: "reg-1"})
	if err != nil {
		t.Fatalf("GetEndpointRegistry: %v", err)
	}
	if len(regResp.GetRegistry().GetEndpoints()) != 2 {
		t.Fatalf("expected 2 endpoints (lan-box + daemon-online), got %d", len(regResp.GetRegistry().GetEndpoints()))
	}
	var syncedCredRef string
	var syncedProfileRef string
	for _, ep := range regResp.GetRegistry().GetEndpoints() {
		if ep.GetEndpointId() == "daemon-online" {
			syncedCredRef = ep.GetRoutes()[0].GetCredentialRef()
			syncedProfileRef = ep.GetRoutes()[0].GetCloudQuic().GetAccountProfileRef()
		}
	}
	if syncedCredRef == "" {
		t.Fatal("daemon-online endpoint or credential_ref missing")
	}
	if syncedProfileRef != "default" {
		t.Fatalf("synced cloud-quic route AccountProfileRef = %q, want %q", syncedProfileRef, "default")
	}
	// Regression [P0]: GetConnectionPolicy must report the synced Cloud route as AVAILABLE (not cloud_unavailable).
	policyResp, err := host.GetConnectionPolicy(ctx, &bindingpb.ConnectionPolicyGetRequest{
		RequestId:  "policy-1",
		EndpointId: "daemon-online",
	})
	if err != nil {
		t.Fatalf("GetConnectionPolicy(daemon-online): %v", err)
	}
	cloudAvailable := false
	for _, routeAvail := range policyResp.GetState().GetRoutes() {
		if routeAvail.GetRouteKind() == bindingpb.ConnectionRouteKind_CONNECTION_ROUTE_KIND_CLOUD {
			if !routeAvail.GetAvailable() || routeAvail.GetReason() != bindingpb.ConnectionPolicyAvailabilityReason_CONNECTION_POLICY_AVAILABILITY_REASON_AVAILABLE {
				t.Fatalf("synced Cloud route availability = available:%t reason:%s, want AVAILABLE", routeAvail.GetAvailable(), routeAvail.GetReason())
			}
			cloudAvailable = true
		}
	}
	if !cloudAvailable {
		t.Fatalf("GetConnectionPolicy missing Cloud route availability: %+v", policyResp.GetState().GetRoutes())
	}
	platform.mu.Lock()
	storedCred := platform.credentials[syncedCredRef]
	platform.mu.Unlock()
	if storedCred == nil || len(storedCred.backupCloudEdgeLocators) != 2 || len(storedCred.accountRoute) == 0 {
		t.Fatalf("stored credential missing backup Edge locators or account route: %+v", storedCred)
	}

	// 5. Idempotent second sync -> already_synced_count=1, no new attestation/bootstrap.
	sync2, err := host.SyncCloudAccountDevices(ctx, &bindingpb.CloudAccountDevicesSyncRequest{RequestId: "sync-2"})
	if err != nil {
		t.Fatalf("second SyncCloudAccountDevices: %v", err)
	}
	if sync2.GetPairedCount() != 0 || sync2.GetAlreadySyncedCount() != 1 || sync2.GetOfflineCount() != 1 {
		t.Fatalf("sync2 counts = paired:%d already:%d offline:%d",
			sync2.GetPairedCount(), sync2.GetAlreadySyncedCount(), sync2.GetOfflineCount())
	}
	if attestationCalls.Load() != 1 || bootstrapCalls.Load() != 1 {
		t.Fatalf("expected 1 attestation & 1 bootstrap, got %d / %d", attestationCalls.Load(), bootstrapCalls.Load())
	}

	// Status reports 1 synced + 1 offline device.
	signedInStatus, err := host.GetCloudAccountStatus(ctx, &bindingpb.CloudAccountStatusGetRequest{RequestId: "st-1"})
	if err != nil {
		t.Fatalf("GetCloudAccountStatus: %v", err)
	}
	if !signedInStatus.GetSignedIn() || signedInStatus.GetSyncedDeviceCount() != 1 || signedInStatus.GetOfflineDeviceCount() != 1 {
		t.Fatalf("unexpected signed-in status: %+v", signedInStatus)
	}

	// 6. Account switch (Account A -> Account B): cleans up Account A's synced routes & credentials before saving Account B!
	activeAccountID.Store("acct-beta")
	pollSwitch, err := host.PollCloudAccountLogin(ctx, &bindingpb.CloudAccountLoginPollRequest{
		RequestId:  "poll-switch",
		DeviceCode: "dev-code-beta",
	})
	if err != nil || pollSwitch.GetStatus() != "approved" || pollSwitch.GetAccount().GetAccountId() != "acct-beta" {
		t.Fatalf("account switch failed: %+v, err=%v", pollSwitch, err)
	}
	if pollSwitch.GetAccount().GetSyncedDeviceCount() != 0 {
		t.Fatalf("expected 0 synced devices after account switch cleanup, got %d", pollSwitch.GetAccount().GetSyncedDeviceCount())
	}
	platform.mu.Lock()
	_, oldCredStillPresent := platform.credentials[syncedCredRef]
	platform.mu.Unlock()
	if oldCredStillPresent {
		t.Fatalf("Account A credential %q leaked into Account B", syncedCredRef)
	}
	disconnectedMu.Lock()
	switchDisconnected := append([]endpoint.EndpointID(nil), disconnectedEndpoints...)
	disconnectedEndpoints = nil
	disconnectedMu.Unlock()
	if len(switchDisconnected) != 1 || switchDisconnected[0] != "daemon-online" {
		t.Fatalf("expected daemon-online to be disconnected on account switch, got %v", switchDisconnected)
	}

	// Re-sync under Account B, then Logout -> preserves LAN box, removes Cloud synced device & credentials, and disconnects live session!
	if _, err := host.SyncCloudAccountDevices(ctx, &bindingpb.CloudAccountDevicesSyncRequest{RequestId: "sync-beta"}); err != nil {
		t.Fatalf("sync beta: %v", err)
	}
	logoutRes, err := host.LogoutCloudAccount(ctx, &bindingpb.CloudAccountLogoutRequest{RequestId: "logout-1"})
	if err != nil {
		t.Fatalf("LogoutCloudAccount: %v", err)
	}
	if logoutRes.GetRemovedRoutes() != 1 || logoutRes.GetRemovedEndpoints() != 1 || logoutRes.GetRemovedCredentials() != 1 {
		t.Fatalf("unexpected logout cleanup counts: %+v", logoutRes)
	}
	if logoutCalls.Load() != 1 {
		t.Fatalf("expected 1 remote logout call, got %d", logoutCalls.Load())
	}
	disconnectedMu.Lock()
	logoutDisconnected := append([]endpoint.EndpointID(nil), disconnectedEndpoints...)
	disconnectedMu.Unlock()
	if len(logoutDisconnected) != 1 || logoutDisconnected[0] != "daemon-online" {
		t.Fatalf("expected daemon-online to be disconnected on logout, got %v", logoutDisconnected)
	}

	// Regression [P1]: PollCloudAccountLogin must NOT ignore AppState storage errors before overwriting session.
	platform.mu.Lock()
	platform.failAppStateLoad = true
	platform.mu.Unlock()
	if _, err := host.PollCloudAccountLogin(ctx, &bindingpb.CloudAccountLoginPollRequest{
		RequestId:  "poll-storage-err",
		DeviceCode: "dev-code-err",
	}); err == nil {
		t.Fatal("expected PollCloudAccountLogin to fail when loading existing session fails")
	}
	platform.mu.Lock()
	platform.failAppStateLoad = false
	platform.mu.Unlock()

	// Offline LAN/QR endpoint MUST still exist!
	afterLogoutReg, err := host.GetEndpointRegistry(ctx, &bindingpb.EndpointRegistryGetRequest{RequestId: "reg-after"})
	if err != nil {
		t.Fatalf("GetEndpointRegistry after logout: %v", err)
	}
	if len(afterLogoutReg.GetRegistry().GetEndpoints()) != 1 || afterLogoutReg.GetRegistry().GetEndpoints()[0].GetEndpointId() != "lan-box" {
		t.Fatalf("offline LAN/QR endpoint was not preserved: %+v", afterLogoutReg.GetRegistry().GetEndpoints())
	}
	afterStatus, err := host.GetCloudAccountStatus(ctx, &bindingpb.CloudAccountStatusGetRequest{RequestId: "st-after"})
	if err != nil || afterStatus.GetSignedIn() {
		t.Fatalf("expected signed_in=false after logout, got %+v err=%v", afterStatus, err)
	}
}

func TestSelfRelayConfigSingleEndpointValidationAndPersistence(t *testing.T) {
	platform := newMemoryMobilePlatform()
	broker := binding.NewPlatformBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go platform.serve(ctx, broker)

	host, err := New(Options{
		Broker:           broker,
		ClientName:       "anytty-android",
		CredentialPrefix: "android-access-",
		CloudProduct:     cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	// Default disabled config.
	got, err := host.GetSelfRelayConfig(ctx, &bindingpb.SelfRelayConfigGetRequest{RequestId: "r-0"})
	if err != nil {
		t.Fatalf("GetSelfRelayConfig: %v", err)
	}
	if got.GetConfig().GetEnabled() || got.GetConfig().GetEndpoint() != "" || got.GetConfig().GetToken() != "" {
		t.Fatalf("unexpected default relay config: %+v", got.GetConfig())
	}

	// Reject enabled with empty endpoint.
	if _, err := host.SetSelfRelayConfig(ctx, &bindingpb.SelfRelayConfigSetRequest{
		RequestId: "r-bad-1",
		Config:    &bindingpb.SelfRelayConfig{Enabled: true},
	}); err == nil {
		t.Fatal("expected error when enabled with empty endpoint")
	}

	// Reject multi-relay list (comma or whitespace) and malformed URLs.
	for _, bad := range []string{
		"relay1.example:41102,relay2.example:41102",
		"relay1.example:41102 relay2.example:41102",
		"https://user:pass@relay.example:41102",
		"https://relay.example:41102/extra",
		"https://:41102",
		"https://relay.example:",
		"relay.example:99999",
		"ftp://relay.example:41102",
	} {
		if _, err := host.SetSelfRelayConfig(ctx, &bindingpb.SelfRelayConfigSetRequest{
			RequestId: "r-bad",
			Config:    &bindingpb.SelfRelayConfig{Enabled: true, Endpoint: bad},
		}); err == nil {
			t.Fatalf("expected error for invalid self-relay endpoint %q", bad)
		}
	}

	// Verify verification_uri validation rejects non-https outside loopback and userinfo.
	for _, badURI := range []string{
		"http://evil.example/device",
		"javascript:alert(1)",
		"https://user:pass@cloud.anytty.com/device",
		"https://",
	} {
		if err := validateVerificationURI(badURI); err == nil {
			t.Fatalf("expected validateVerificationURI(%q) to fail", badURI)
		}
	}
	for _, goodURI := range []string{
		"https://cloud.anytty.com/device",
		"http://localhost:8080/device",
		"http://127.0.0.1:8080/device",
	} {
		if err := validateVerificationURI(goodURI); err != nil {
			t.Fatalf("expected validateVerificationURI(%q) to pass: %v", goodURI, err)
		}
	}

	// Save valid single endpoint + token.
	saved, err := host.SetSelfRelayConfig(ctx, &bindingpb.SelfRelayConfigSetRequest{
		RequestId: "r-save",
		Config:    &bindingpb.SelfRelayConfig{Enabled: true, Endpoint: " relay.example.com:41102 ", Token: " secret-tok "},
	})
	if err != nil {
		t.Fatalf("SetSelfRelayConfig: %v", err)
	}
	if !saved.GetConfig().GetEnabled() || saved.GetConfig().GetEndpoint() != "relay.example.com:41102" || saved.GetConfig().GetToken() != "secret-tok" {
		t.Fatalf("unexpected saved relay config: %+v", saved.GetConfig())
	}

	// Reload persisted config.
	reloaded, err := host.GetSelfRelayConfig(ctx, &bindingpb.SelfRelayConfigGetRequest{RequestId: "r-reload"})
	if err != nil {
		t.Fatalf("GetSelfRelayConfig reload: %v", err)
	}
	if !reloaded.GetConfig().GetEnabled() || reloaded.GetConfig().GetEndpoint() != "relay.example.com:41102" || reloaded.GetConfig().GetToken() != "secret-tok" {
		t.Fatalf("unexpected reloaded relay config: %+v", reloaded.GetConfig())
	}

	// Clear config.
	cleared, err := host.SetSelfRelayConfig(ctx, &bindingpb.SelfRelayConfigSetRequest{
		RequestId: "r-clear",
		Config:    &bindingpb.SelfRelayConfig{Enabled: false},
	})
	if err != nil {
		t.Fatalf("clear self relay config: %v", err)
	}
	if cleared.GetConfig().GetEnabled() || cleared.GetConfig().GetEndpoint() != "" {
		t.Fatalf("expected cleared config, got %+v", cleared.GetConfig())
	}
}

func TestBindingEngineDispatchesCloudAccountAndSelfRelayCommands(t *testing.T) {
	platform := newMemoryMobilePlatform()
	broker := binding.NewPlatformBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go platform.serve(ctx, broker)

	host, err := New(Options{
		Broker:           broker,
		ClientName:       "anytty-ios",
		CredentialPrefix: "ios-access-",
		CloudProduct:     cloudv1.ClientProduct_CLIENT_PRODUCT_IOS,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	engine, err := binding.NewEngine(host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = engine.Close() }()

	sendCommand := func(cmd *bindingpb.EngineCommand) *bindingpb.EventEnvelope {
		raw, err := proto.Marshal(cmd)
		if err != nil {
			t.Fatal(err)
		}
		opHandle, err := engine.EngineCommand(raw)
		if err != nil {
			t.Fatalf("EngineCommand: %v", err)
		}
		evRaw, err := engine.NextEvent(ctx)
		if err != nil {
			t.Fatalf("NextEvent: %v", err)
		}
		ev := &bindingpb.EventEnvelope{}
		if err := proto.Unmarshal(evRaw, ev); err != nil {
			t.Fatal(err)
		}
		_ = engine.Release(opHandle)
		return ev
	}

	statusEv := sendCommand(&bindingpb.EngineCommand{
		Command: &bindingpb.EngineCommand_CloudAccountStatusGet{
			CloudAccountStatusGet: &bindingpb.CloudAccountStatusGetRequest{RequestId: "ev-1"},
		},
	})
	if statusEv.GetCloudAccountStatusGet() == nil || statusEv.GetCloudAccountStatusGet().GetError() != nil || statusEv.GetCloudAccountStatusGet().GetSignedIn() {
		t.Fatalf("unexpected status event: %+v", statusEv)
	}

	relayEv := sendCommand(&bindingpb.EngineCommand{
		Command: &bindingpb.EngineCommand_SelfRelayConfigSet{
			SelfRelayConfigSet: &bindingpb.SelfRelayConfigSetRequest{
				RequestId: "ev-2",
				Config:    &bindingpb.SelfRelayConfig{Enabled: true, Endpoint: "198.51.100.10:41102", Token: "t1"},
			},
		},
	})
	if relayEv.GetSelfRelayConfigSet() == nil || relayEv.GetSelfRelayConfigSet().GetError() != nil || relayEv.GetSelfRelayConfigSet().GetConfig().GetEndpoint() != "198.51.100.10:41102" {
		t.Fatalf("unexpected relay set event: %+v", relayEv)
	}
}

func TestCloudAccountPasswordLoginAndDeviceApprove(t *testing.T) {
	var currentNowMu sync.Mutex
	currentNow := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		currentNowMu.Lock()
		defer currentNowMu.Unlock()
		return currentNow
	}
	setNow := func(next time.Time) {
		currentNowMu.Lock()
		currentNow = next
		currentNowMu.Unlock()
	}

	var refreshCalls atomic.Int32
	var approveCalls atomic.Int32
	var lastApproveMu sync.Mutex
	var lastApproveAuth string
	var lastApproveCode string
	var lastApproveAllow bool

	writeProtoJSON := func(w http.ResponseWriter, msg proto.Message) {
		payload, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(msg)
		if err != nil {
			t.Fatalf("marshal protojson: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		now := getNow()
		switch r.URL.Path {
		case "/api/account/native-login":
			req := &cloudv1.LoginAccountRequest{}
			if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, req); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			switch {
			case req.GetLogin() == "alice@example.com" && req.GetPassword() == "alice-pass-1":
				writeProtoJSON(w, &cloudv1.LoginAccountResponse{
					Account: &cloudv1.AccountProfile{
						AccountId:   "acct-alice",
						Email:       "alice@example.com",
						DisplayName: "Alice",
					},
					Credential: &cloudv1.AccountTokenCredential{
						RefreshId:        "ref-alice-1",
						AccessToken:      "access-alice-1",
						RefreshToken:     []byte("refresh-alice-1"),
						AccessExpiresAt:  timestamppb.New(now.Add(15 * time.Minute)),
						RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
					},
				})
			case req.GetLogin() == "bob@example.com" && req.GetPassword() == "bob-pass-1":
				writeProtoJSON(w, &cloudv1.LoginAccountResponse{
					Account: &cloudv1.AccountProfile{
						AccountId:   "acct-bob",
						Email:       "bob@example.com",
						DisplayName: "Bob",
					},
					Credential: &cloudv1.AccountTokenCredential{
						RefreshId:        "ref-bob-1",
						AccessToken:      "access-bob-1",
						RefreshToken:     []byte("refresh-bob-1"),
						AccessExpiresAt:  timestamppb.New(now.Add(15 * time.Minute)),
						RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
					},
				})
			default:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":"unauthenticated","message":"invalid email or password"}`))
			}
		case "/api/account/native-refresh":
			refreshCalls.Add(1)
			req := &cloudv1.RefreshAccountTokenRequest{}
			if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, req); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if string(req.GetRefreshToken()) != "refresh-alice-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeProtoJSON(w, &cloudv1.RefreshAccountTokenResponse{
				Account: &cloudv1.AccountProfile{
					AccountId:   "acct-alice",
					Email:       "alice@example.com",
					DisplayName: "Alice",
				},
				Credential: &cloudv1.AccountTokenCredential{
					RefreshId:        "ref-alice-2",
					AccessToken:      "access-alice-2",
					RefreshToken:     []byte("refresh-alice-2"),
					AccessExpiresAt:  timestamppb.New(now.Add(1 * time.Hour)),
					RefreshExpiresAt: timestamppb.New(now.Add(48 * time.Hour)),
				},
			})
		case "/api/device/approve":
			approveCalls.Add(1)
			req := &cloudv1.ApproveDeviceLoginRequest{}
			if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, req); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			lastApproveMu.Lock()
			lastApproveAuth = r.Header.Get("Authorization")
			lastApproveCode = req.GetUserCode()
			lastApproveAllow = req.GetAllow()
			lastApproveMu.Unlock()
			writeProtoJSON(w, &cloudv1.ApproveDeviceLoginResponse{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	platform := newMemoryMobilePlatform()
	broker := binding.NewPlatformBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go platform.serve(ctx, broker)

	host, err := New(Options{
		Broker:             broker,
		ClientName:         "anytty-android",
		CredentialPrefix:   "android-access-",
		CloudProduct:       cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID,
		DefaultCloudOrigin: srv.URL,
		AccountHTTPClient:  srv.Client(),
		Now:                getNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	var disconnectedMu sync.Mutex
	var disconnectedEndpoints []endpoint.EndpointID
	host.disconnectEndpointFn = func(_ context.Context, epID endpoint.EndpointID) error {
		disconnectedMu.Lock()
		disconnectedEndpoints = append(disconnectedEndpoints, epID)
		disconnectedMu.Unlock()
		return nil
	}

	engine, err := binding.NewEngine(host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = engine.Close() }()

	sendCommand := func(cmd *bindingpb.EngineCommand) *bindingpb.EventEnvelope {
		raw, err := proto.Marshal(cmd)
		if err != nil {
			t.Fatal(err)
		}
		opHandle, err := engine.EngineCommand(raw)
		if err != nil {
			t.Fatalf("EngineCommand: %v", err)
		}
		evRaw, err := engine.NextEvent(ctx)
		if err != nil {
			t.Fatalf("NextEvent: %v", err)
		}
		ev := &bindingpb.EventEnvelope{}
		if err := proto.Unmarshal(evRaw, ev); err != nil {
			t.Fatal(err)
		}
		_ = engine.Release(opHandle)
		return ev
	}

	// 1. Not-signed-in rejection on device approve.
	notSignedInEv := sendCommand(&bindingpb.EngineCommand{
		Command: &bindingpb.EngineCommand_CloudAccountDeviceApprove{
			CloudAccountDeviceApprove: &bindingpb.CloudAccountDeviceApproveRequest{
				RequestId: "app-0",
				UserCode:  "ABCD-EFGH",
				Allow:     true,
			},
		},
	})
	if notSignedInEv.GetCloudAccountDeviceApprove().GetError() == nil {
		t.Fatal("expected ApproveCloudDeviceLogin to fail when not signed in")
	}

	// 2. Wrong password returns error and NEVER leaks password.
	wrongPassEv := sendCommand(&bindingpb.EngineCommand{
		Command: &bindingpb.EngineCommand_CloudAccountPasswordLogin{
			CloudAccountPasswordLogin: &bindingpb.CloudAccountPasswordLoginRequest{
				RequestId: "pw-bad",
				Login:     "alice@example.com",
				Password:  "secret-wrong-pw-999",
			},
		},
	})
	if wrongErr := wrongPassEv.GetCloudAccountPasswordLogin().GetError(); wrongErr == nil {
		t.Fatal("expected wrong password login to fail")
	} else if strings.Contains(wrongErr.GetMessage(), "secret-wrong-pw-999") {
		t.Fatalf("password leaked in error message: %q", wrongErr.GetMessage())
	}

	// 3. Password login success (via EngineCommand dispatch).
	loginEv := sendCommand(&bindingpb.EngineCommand{
		Command: &bindingpb.EngineCommand_CloudAccountPasswordLogin{
			CloudAccountPasswordLogin: &bindingpb.CloudAccountPasswordLoginRequest{
				RequestId: "pw-alice",
				Login:     " alice@example.com ",
				Password:  "alice-pass-1",
			},
		},
	})
	loginRes := loginEv.GetCloudAccountPasswordLogin()
	if loginRes == nil || loginRes.GetError() != nil || !loginRes.GetAccount().GetSignedIn() || loginRes.GetAccount().GetAccountId() != "acct-alice" {
		t.Fatalf("unexpected password login result: %+v", loginRes)
	}

	// 4. Device approve (allow=true) normalizes lowercase code & trims whitespace.
	allowEv := sendCommand(&bindingpb.EngineCommand{
		Command: &bindingpb.EngineCommand_CloudAccountDeviceApprove{
			CloudAccountDeviceApprove: &bindingpb.CloudAccountDeviceApproveRequest{
				RequestId: "app-allow",
				UserCode:  " abcd-efgh ",
				Allow:     true,
			},
		},
	})
	allowRes := allowEv.GetCloudAccountDeviceApprove()
	if allowRes == nil || allowRes.GetError() != nil || !allowRes.GetApproved() {
		t.Fatalf("unexpected device approve allow result: %+v", allowRes)
	}
	lastApproveMu.Lock()
	if lastApproveAuth != "Bearer access-alice-1" || lastApproveCode != "ABCD-EFGH" || !lastApproveAllow {
		t.Fatalf("unexpected approve call: auth=%q code=%q allow=%v", lastApproveAuth, lastApproveCode, lastApproveAllow)
	}
	lastApproveMu.Unlock()

	// 5. Device deny (allow=false) after access token expires -> auto-refreshes and saves rotated session.
	setNow(getNow().Add(20 * time.Minute))
	denyRes, err := host.ApproveCloudDeviceLogin(ctx, &bindingpb.CloudAccountDeviceApproveRequest{
		RequestId: "app-deny",
		UserCode:  "wxyz-5678",
		Allow:     false,
	})
	if err != nil || denyRes.GetApproved() {
		t.Fatalf("unexpected device deny result: %+v, err=%v", denyRes, err)
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("expected 1 auto-refresh call, got %d", refreshCalls.Load())
	}
	lastApproveMu.Lock()
	if lastApproveAuth != "Bearer access-alice-2" || lastApproveCode != "WXYZ-5678" || lastApproveAllow {
		t.Fatalf("unexpected deny call after refresh: auth=%q code=%q allow=%v", lastApproveAuth, lastApproveCode, lastApproveAllow)
	}
	lastApproveMu.Unlock()
	reloadedSession, found, malformed, err := host.loadCloudSession(ctx)
	if err != nil || !found || malformed || reloadedSession.AccessToken != "access-alice-2" || string(reloadedSession.RefreshToken) != "refresh-alice-2" {
		t.Fatalf("rotated session was not persisted: %+v found=%v malformed=%v err=%v", reloadedSession, found, malformed, err)
	}

	// 6. Seed an Account Alice Cloud endpoint + an offline LAN endpoint, then switch to Bob via password login.
	lanPub, _, _ := ed25519.GenerateKey(rand.Reader)
	cloudPub, _, _ := ed25519.GenerateKey(rand.Reader)
	_, err = host.UpsertEndpoint(ctx, &bindingpb.EndpointUpsertRequest{
		RequestId: "seed-lan-pw",
		Endpoint: &remoteauthpb.EndpointConfigV1{
			SchemaVersion: 1,
			EndpointId:    "lan-keep",
			Label:         "LAN Keep",
			ConnectMode:   remoteauthpb.EndpointConnectMode_ENDPOINT_CONNECT_MODE_ON_DEMAND,
			Enabled:       true,
			Identity: &remoteauthpb.EndpointDaemonIdentity{
				DeviceId:          "device-lan-keep",
				DeviceFingerprint: remoteauth.Fingerprint(lanPub),
			},
			Routes: []*remoteauthpb.EndpointRouteConfigV1{
				{
					SchemaVersion: 1,
					RouteId:       "direct",
					Enabled:       true,
					Source:        remoteauthpb.EndpointSource_ENDPOINT_SOURCE_BOOTSTRAP,
					CredentialRef: "android-access-lan-keep",
					Route: &remoteauthpb.EndpointRouteConfigV1_DirectQuic{
						DirectQuic: &remoteauthpb.DirectQUICRouteConfig{
							SignalingAddresses: []string{"192.168.1.99:41120"},
							IceTcpAddresses:    []string{"192.168.1.99:41121"},
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("seed LAN endpoint: %v", err)
	}
	_, err = host.UpsertEndpoint(ctx, &bindingpb.EndpointUpsertRequest{
		RequestId: "seed-cloud-alice",
		Endpoint: &remoteauthpb.EndpointConfigV1{
			SchemaVersion: 1,
			EndpointId:    "alice-cloud-box",
			Label:         "Alice Cloud Box",
			ConnectMode:   remoteauthpb.EndpointConnectMode_ENDPOINT_CONNECT_MODE_ON_DEMAND,
			Enabled:       true,
			Identity: &remoteauthpb.EndpointDaemonIdentity{
				DeviceId:          "device-alice-cloud",
				DeviceFingerprint: remoteauth.Fingerprint(cloudPub),
			},
			Routes: []*remoteauthpb.EndpointRouteConfigV1{
				{
					SchemaVersion: 1,
					RouteId:       "cloud",
					Enabled:       true,
					Source:        remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD,
					CredentialRef: "account-alice-cred",
					Route: &remoteauthpb.EndpointRouteConfigV1_CloudQuic{
						CloudQuic: &remoteauthpb.CloudQUICRouteConfig{
							TargetDeviceId: "device-alice-cloud",
							RelayMode:      remoteauthpb.CloudRelayMode_CLOUD_RELAY_MODE_AUTO,
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("seed Alice cloud endpoint: %v", err)
	}
	platform.mu.Lock()
	platform.credentials["account-alice-cred"] = &memoryPlatformCred{endpointID: "alice-cloud-box"}
	platform.mu.Unlock()

	bobRes, err := host.LoginCloudAccountWithPassword(ctx, &bindingpb.CloudAccountPasswordLoginRequest{
		RequestId: "pw-bob",
		Login:     "bob@example.com",
		Password:  "bob-pass-1",
	})
	if err != nil || !bobRes.GetAccount().GetSignedIn() || bobRes.GetAccount().GetAccountId() != "acct-bob" {
		t.Fatalf("Bob password login failed: %+v, err=%v", bobRes, err)
	}
	if bobRes.GetAccount().GetSyncedDeviceCount() != 0 {
		t.Fatalf("expected 0 synced devices after account switch, got %d", bobRes.GetAccount().GetSyncedDeviceCount())
	}
	platform.mu.Lock()
	_, aliceCredExists := platform.credentials["account-alice-cred"]
	platform.mu.Unlock()
	if aliceCredExists {
		t.Fatal("Alice credential leaked into Bob account on password login switch")
	}
	regAfter, err := host.GetEndpointRegistry(ctx, &bindingpb.EndpointRegistryGetRequest{RequestId: "reg-bob"})
	if err != nil {
		t.Fatalf("GetEndpointRegistry: %v", err)
	}
	if len(regAfter.GetRegistry().GetEndpoints()) != 1 || regAfter.GetRegistry().GetEndpoints()[0].GetEndpointId() != "lan-keep" {
		t.Fatalf("expected only lan-keep after switch, got %+v", regAfter.GetRegistry().GetEndpoints())
	}
	disconnectedMu.Lock()
	gotDisconnected := append([]endpoint.EndpointID(nil), disconnectedEndpoints...)
	disconnectedMu.Unlock()
	if len(gotDisconnected) != 1 || gotDisconnected[0] != "alice-cloud-box" {
		t.Fatalf("expected alice-cloud-box to be disconnected on password account switch, got %v", gotDisconnected)
	}
	if approveCalls.Load() != 2 {
		t.Fatalf("expected 2 approve calls, got %d", approveCalls.Load())
	}
}

func TestApproveCloudDeviceLoginDoesNotBlockBehindSlowDeviceSync(t *testing.T) {
	now := time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC)
	syncStarted := make(chan struct{})
	releaseSync := make(chan struct{})

	writeProtoJSON := func(w http.ResponseWriter, msg proto.Message) {
		payload, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(msg)
		if err != nil {
			t.Fatalf("marshal protojson: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/account/native-login":
			writeProtoJSON(w, &cloudv1.LoginAccountResponse{
				Account: &cloudv1.AccountProfile{AccountId: "acct-1", Email: "alice@example.com"},
				Credential: &cloudv1.AccountTokenCredential{
					RefreshId:        "ref-1",
					AccessToken:      "access-1",
					RefreshToken:     []byte("refresh-1"),
					AccessExpiresAt:  timestamppb.New(now.Add(time.Hour)),
					RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
				},
			})
		case "/api/daemons":
			close(syncStarted)
			<-releaseSync
			writeProtoJSON(w, &cloudv1.ListMyDaemonsResponse{})
		case "/api/device/approve":
			writeProtoJSON(w, &cloudv1.ApproveDeviceLoginResponse{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	platform := newMemoryMobilePlatform()
	broker := binding.NewPlatformBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go platform.serve(ctx, broker)

	host, err := New(Options{
		Broker:             broker,
		ClientName:         "anytty-android",
		CredentialPrefix:   "android-access-",
		CloudProduct:       cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID,
		DefaultCloudOrigin: srv.URL,
		AccountHTTPClient:  srv.Client(),
		AccountSyncCloud:   &cloudclient.Client{},
		Now:                func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	if _, err := host.LoginCloudAccountWithPassword(ctx, &bindingpb.CloudAccountPasswordLoginRequest{
		RequestId: "login-1",
		Login:     "alice@example.com",
		Password:  "pw-1",
	}); err != nil {
		t.Fatalf("LoginCloudAccountWithPassword: %v", err)
	}

	syncDone := make(chan error, 1)
	go func() {
		_, syncErr := host.SyncCloudAccountDevices(ctx, &bindingpb.CloudAccountDevicesSyncRequest{RequestId: "sync-slow"})
		syncDone <- syncErr
	}()

	// Wait until SyncCloudAccountDevices is blocked in network I/O.
	select {
	case <-syncStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for slow sync to start")
	}

	// ApproveCloudDeviceLogin must succeed immediately without waiting for sync!
	approveDone := make(chan error, 1)
	go func() {
		res, appErr := host.ApproveCloudDeviceLogin(ctx, &bindingpb.CloudAccountDeviceApproveRequest{
			RequestId: "approve-fast",
			UserCode:  "ABCD-EFGH",
			Allow:     true,
		})
		if appErr == nil && !res.GetApproved() {
			appErr = context.Canceled
		}
		approveDone <- appErr
	}()

	select {
	case appErr := <-approveDone:
		if appErr != nil {
			t.Fatalf("ApproveCloudDeviceLogin while sync in-flight failed: %v", appErr)
		}
	case <-time.After(2 * time.Second):
		close(releaseSync)
		t.Fatal("ApproveCloudDeviceLogin blocked behind slow SyncCloudAccountDevices")
	}

	close(releaseSync)
	if syncErr := <-syncDone; syncErr != nil {
		t.Fatalf("SyncCloudAccountDevices: %v", syncErr)
	}
}
