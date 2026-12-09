package account

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestDeviceLoginWaitsForBrowserApproval(t *testing.T) {
	now := time.Now().UTC()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/device/code":
			writeProtoJSON(t, writer, &cloudv1.BeginDeviceLoginResponse{
				DeviceCode: "device-secret", UserCode: "ABCD-EFGH",
				VerificationUri: "https://cloud.example/app/activate?code=ABCD-EFGH",
				ExpiresAt:       timestamppb.New(now.Add(10 * time.Minute)), IntervalSeconds: 1,
			})
		case "/api/device/token":
			if request.Method != http.MethodPost {
				t.Fatalf("device token method = %s", request.Method)
			}
			writeProtoJSON(t, writer, &cloudv1.PollDeviceLoginResponse{
				Status:  cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_APPROVED,
				Account: &cloudv1.AccountProfile{AccountId: "account-1", Email: "user@example.com", DisplayName: "User"},
				Roles:   []cloudv1.AccountRole{cloudv1.AccountRole_ACCOUNT_ROLE_USER},
				Credential: &cloudv1.AccountTokenCredential{
					RefreshId: "refresh-1", AccessToken: "access-1",
					RefreshToken: []byte("refresh-token"), AccessExpiresAt: timestamppb.New(now.Add(time.Hour)),
					RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
				},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	var prompt DeviceLoginPrompt
	session, err := LoginDevice(context.Background(), DeviceLoginOptions{
		ControllerOrigin: server.URL,
		DeviceName:       "test laptop",
		PollInterval:     time.Millisecond,
		Now:              func() time.Time { return now },
		OnPrompt: func(value DeviceLoginPrompt) error {
			prompt = value
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if prompt.UserCode != "ABCD-EFGH" || prompt.VerificationURI != "https://cloud.example/app/activate?code=ABCD-EFGH" {
		t.Fatalf("prompt = %+v", prompt)
	}
	if session.Profile.AccountID != "account-1" || session.Profile.Email != "user@example.com" || session.AccessToken != "access-1" {
		t.Fatalf("session = %+v", session)
	}
	if session.ControllerOrigin != server.URL || len(session.RefreshToken) == 0 {
		t.Fatalf("session origin/refresh = %+v", session)
	}
}

func TestSessionStoreIsOwnerOnlyAndStrict(t *testing.T) {
	now := time.Now().UTC()
	path := filepath.Join(t.TempDir(), "private", "cloud_account.json")
	session := Session{
		SchemaVersion: SessionSchemaVersion, ControllerOrigin: "https://cloud.example",
		Profile:     Profile{AccountID: "account-1", Email: "user@example.com"},
		AccessToken: "access-1", AccessExpiresAt: now.Add(time.Hour),
		RefreshID: "refresh-1", RefreshToken: []byte("refresh-token"), RefreshExpiresAt: now.Add(24 * time.Hour), UpdatedAt: now,
	}
	if err := SaveSession(path, session); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("session mode = %o, want 600", info.Mode().Perm())
	}
	loaded, err := LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Profile.AccountID != session.Profile.AccountID || string(loaded.RefreshToken) != "refresh-token" {
		t.Fatalf("loaded session = %+v", loaded)
	}
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"controller_origin":"https://cloud.example","unknown":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSession(path); err == nil {
		t.Fatal("unknown session field was accepted")
	}
}

func writeProtoJSON(t *testing.T, writer http.ResponseWriter, message proto.Message) {
	t.Helper()
	payload, err := protojson.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(payload)
}

func TestRequestAccountDeviceAttestation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/account/device-attestation" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		input := &cloudv1.IssueAccountDeviceAttestationRequest{}
		if err := protojson.Unmarshal(readAll(t, request), input); err != nil {
			t.Fatal(err)
		}
		if input.GetDaemonId() != "daemon-1" || len(input.GetClientPublicKey()) != 32 {
			t.Fatalf("request = %+v", input)
		}
		writeProtoJSON(t, writer, &cloudv1.IssueAccountDeviceAttestationResponse{Attestation: &cloudv1.AccountDeviceAttestation{
			AccountId: "account-1", DaemonId: "daemon-1", ClientPublicKey: input.GetClientPublicKey(),
		}})
	}))
	defer server.Close()
	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	attestation, err := client.RequestAccountDeviceAttestation(context.Background(), "access-token", "daemon-1", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	if attestation.GetAccountId() != "account-1" || attestation.GetDaemonId() != "daemon-1" {
		t.Fatalf("attestation = %+v", attestation)
	}
}

func readAll(t *testing.T, request *http.Request) []byte {
	t.Helper()
	payload, err := io.ReadAll(request.Body)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestListDaemonsDecodesListMyDaemonsResponseAndUnknownFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/daemons" || request.Method != http.MethodGet {
			http.NotFound(writer, request)
			return
		}
		if got := request.Header.Get("Authorization"); got != "Bearer tok-123" {
			t.Fatalf("Authorization = %q", got)
		}
		writer.Header().Set("Content-Type", "application/json")
		// Production Controller returns ListMyDaemonsResponse with daemon_count,
		// daemon_limit, and potentially future additive fields.
		_, _ = writer.Write([]byte(`{"daemons":[{"daemon":{"daemon_id":"d-1","display_name":"win-box"}}],"daemon_count":1,"daemon_limit":5,"future_field":"ignored"}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.ListDaemons(context.Background(), "tok-123")
	if err != nil {
		t.Fatalf("ListDaemons failed: %v", err)
	}
	if len(res.GetDaemons()) != 1 || res.GetDaemons()[0].GetDaemon().GetDaemonId() != "d-1" {
		t.Fatalf("unexpected daemons: %+v", res.GetDaemons())
	}
}

func TestCreateMyDaemonEnrollment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/daemons/enroll" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		input := &cloudv1.CreateMyDaemonEnrollmentRequest{}
		if err := protojson.Unmarshal(readAll(t, request), input); err != nil {
			t.Fatal(err)
		}
		if input.GetDaemonName() != "my-win" {
			t.Fatalf("daemon_name = %q, want my-win", input.GetDaemonName())
		}
		writeProtoJSON(t, writer, &cloudv1.CreateDaemonEnrollmentResponse{
			AccountId:      "acct-1",
			EnrollmentCode: "enroll-code-xyz",
			DaemonCount:    2,
			DaemonLimit:    5,
		})
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.CreateMyDaemonEnrollment(context.Background(), "tok-123", "my-win")
	if err != nil {
		t.Fatalf("CreateMyDaemonEnrollment failed: %v", err)
	}
	if res.GetEnrollmentCode() != "enroll-code-xyz" {
		t.Fatalf("code = %q", res.GetEnrollmentCode())
	}
}

func TestLoginWithPassword(t *testing.T) {
	now := time.Now().UTC()
	const secretPassword = "super-secret-password-99"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/account/native-login" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		input := &cloudv1.LoginAccountRequest{}
		if err := protojson.Unmarshal(readAll(t, request), input); err != nil {
			t.Fatal(err)
		}
		if input.GetLogin() != "alice@example.com" {
			t.Fatalf("login = %q, want alice@example.com", input.GetLogin())
		}
		if input.GetPassword() != secretPassword {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusUnauthorized)
			_, _ = writer.Write([]byte(`{"code":"unauthenticated","message":"invalid email or password"}`))
			return
		}
		writeProtoJSON(t, writer, &cloudv1.LoginAccountResponse{
			Account: &cloudv1.AccountProfile{
				AccountId:   "acct-alice",
				Email:       "alice@example.com",
				DisplayName: "Alice",
			},
			Roles: []cloudv1.AccountRole{cloudv1.AccountRole_ACCOUNT_ROLE_USER},
			Credential: &cloudv1.AccountTokenCredential{
				RefreshId:        "ref-1",
				AccessToken:      "access-alice",
				RefreshToken:     []byte("refresh-alice"),
				AccessExpiresAt:  timestamppb.New(now.Add(time.Hour)),
				RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
			},
		})
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.LoginWithPassword(context.Background(), "  ", secretPassword); err == nil {
		t.Fatal("expected error for empty login")
	}
	if _, err := client.LoginWithPassword(context.Background(), "alice@example.com", ""); err == nil {
		t.Fatal("expected error for empty password")
	}

	if _, err := client.LoginWithPassword(context.Background(), "alice@example.com", "wrong-pass"); err == nil {
		t.Fatal("expected error for wrong password")
	} else if strings.Contains(err.Error(), "wrong-pass") {
		t.Fatalf("error message leaked password: %v", err)
	}

	resp, err := client.LoginWithPassword(context.Background(), " alice@example.com ", secretPassword)
	if err != nil {
		t.Fatalf("LoginWithPassword failed: %v", err)
	}
	if resp.GetAccount().GetAccountId() != "acct-alice" || resp.GetCredential().GetAccessToken() != "access-alice" || string(resp.GetCredential().GetRefreshToken()) != "refresh-alice" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestDecodeResponseErrorDoesNotEchoRawPayload(t *testing.T) {
	const leakedSecret = "eyJhbGciOiJFZERTQSJ9.super-secret-jwt-payload"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"access_token":"` + leakedSecret + `", invalid-json`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.LoginWithPassword(context.Background(), "alice@example.com", "pw")
	if err == nil {
		t.Fatal("expected decode error for malformed JSON")
	}
	if strings.Contains(err.Error(), leakedSecret) {
		t.Fatalf("decode error echoed raw payload: %v", err)
	}
}

func TestRefreshUsesNativeRefreshEndpoint(t *testing.T) {
	now := time.Now().UTC()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/account/native-refresh" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		if cookie := request.Header.Get("Cookie"); cookie != "" {
			t.Fatalf("unexpected Cookie header on native-refresh: %q", cookie)
		}
		input := &cloudv1.RefreshAccountTokenRequest{}
		if err := protojson.Unmarshal(readAll(t, request), input); err != nil {
			t.Fatal(err)
		}
		if string(input.GetRefreshToken()) != "old-refresh-token" {
			t.Fatalf("refresh_token = %q, want old-refresh-token", string(input.GetRefreshToken()))
		}
		writeProtoJSON(t, writer, &cloudv1.RefreshAccountTokenResponse{
			Account: &cloudv1.AccountProfile{AccountId: "acct-1", Email: "user@example.com"},
			Credential: &cloudv1.AccountTokenCredential{
				RefreshId:        "ref-2",
				AccessToken:      "access-2",
				RefreshToken:     []byte("new-refresh-token"),
				AccessExpiresAt:  timestamppb.New(now.Add(time.Hour)),
				RefreshExpiresAt: timestamppb.New(now.Add(24 * time.Hour)),
			},
		})
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Refresh(context.Background(), []byte("old-refresh-token"))
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if resp.GetCredential().GetAccessToken() != "access-2" || string(resp.GetCredential().GetRefreshToken()) != "new-refresh-token" {
		t.Fatalf("unexpected refresh response: %+v", resp)
	}
}

func TestApproveDeviceLogin(t *testing.T) {
	var gotAllow bool
	var gotCode string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/device/approve" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		gotAuth = request.Header.Get("Authorization")
		input := &cloudv1.ApproveDeviceLoginRequest{}
		if err := protojson.Unmarshal(readAll(t, request), input); err != nil {
			t.Fatal(err)
		}
		gotCode = input.GetUserCode()
		gotAllow = input.GetAllow()
		writeProtoJSON(t, writer, &cloudv1.ApproveDeviceLoginResponse{})
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.ApproveDeviceLogin(context.Background(), "", "ABCD-EFGH", true); err == nil {
		t.Fatal("expected error for empty accessToken")
	}
	if err := client.ApproveDeviceLogin(context.Background(), "tok-1", "   ", true); err == nil {
		t.Fatal("expected error for empty userCode")
	}
	if err := client.ApproveDeviceLogin(context.Background(), " tok-1 ", " ABCD-EFGH ", true); err != nil {
		t.Fatalf("ApproveDeviceLogin allow failed: %v", err)
	}
	if gotAuth != "Bearer tok-1" || gotCode != "ABCD-EFGH" || !gotAllow {
		t.Fatalf("approve allow got auth=%q code=%q allow=%v", gotAuth, gotCode, gotAllow)
	}
	if err := client.ApproveDeviceLogin(context.Background(), "tok-2", "WXYZ-1234", false); err != nil {
		t.Fatalf("ApproveDeviceLogin deny failed: %v", err)
	}
	if gotAuth != "Bearer tok-2" || gotCode != "WXYZ-1234" || gotAllow {
		t.Fatalf("approve deny got auth=%q code=%q allow=%v", gotAuth, gotCode, gotAllow)
	}
}
