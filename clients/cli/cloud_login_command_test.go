package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/account"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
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
