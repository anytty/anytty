package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
)

func TestCloudConnectCommandUsesSharedPairingAndPrintsRoutes(t *testing.T) {
	originalLoad, originalPair := cloudConnectLoadSession, cloudConnectPair
	t.Cleanup(func() { cloudConnectLoadSession, cloudConnectPair = originalLoad, originalPair })
	cloudConnectLoadSession = func(context.Context) (account.Session, *cloudv1.GetCurrentAccountResponse, error) {
		return account.Session{ControllerOrigin: "https://cloud.anytty.com", AccessToken: "account-access-token"}, nil, nil
	}
	var received accountpairing.Options
	cloudConnectPair = func(_ context.Context, options accountpairing.Options) (accountpairing.Result, error) {
		received = options
		identity, err := remoteauth.GenerateClientAccessIdentity("ep-1", nil)
		if err != nil {
			t.Fatal(err)
		}
		target := endpoint.Endpoint{
			ID: "ep-1", Label: "Lab", LabelSource: endpoint.SourceCloud,
			DaemonIdentity: endpoint.DaemonIdentity{DeviceID: "device-local", DeviceFingerprint: "ed25519-sha256:daemon"},
			ConnectMode:    endpoint.ConnectOnDemand, Enabled: true,
			Routes: map[endpoint.RouteID]endpoint.AccessRoute{
				"cloud": {ID: "cloud", Kind: endpoint.RouteManagedWebRTC, Enabled: true, Source: endpoint.SourceCloud, PolicySource: endpoint.SourceLocal, TargetDeviceID: "device-local", CredentialRef: "managed-ref", RelayMode: endpoint.RelayAuto},
			},
		}
		return accountpairing.Result{DaemonID: "daemon-cloud", Endpoint: target, Credential: remoteauth.ClientAccessCredential{
			Version: 3, EndpointID: "ep-1", Identity: identity, CapabilityGrant: "grant",
		}}, nil
	}
	command := cloudConnectCommand()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"daemon-cloud", "--id", "ep-1", "--label", "Lab", "--json"})
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if received.AccessToken != "account-access-token" || received.DaemonID != "daemon-cloud" || received.EndpointID != "ep-1" ||
		received.Label != "Lab" || received.Product != cloudv1.ClientProduct_CLIENT_PRODUCT_CLI || received.Account == nil ||
		received.Cloud == nil || received.Peers == nil || received.Credentials == nil {
		t.Fatalf("pairing options = %+v", received)
	}
	var view cloudConnectView
	if err := json.Unmarshal(output.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.EndpointID != "ep-1" || view.DaemonID != "daemon-cloud" || view.DeviceID != "device-local" ||
		len(view.Routes) != 1 || view.Routes[0].Kind != string(endpoint.RouteManagedWebRTC) {
		t.Fatalf("command view = %+v", view)
	}
	if len(view.NextSteps) == 0 {
		t.Fatal("command view has no next steps")
	}
}

func TestCloudConnectTextOutputPrintsCloudDaemonID(t *testing.T) {
	identity, err := remoteauth.GenerateClientAccessIdentity("ep-text", nil)
	if err != nil {
		t.Fatal(err)
	}
	view := cloudConnectViewFromResult(accountpairing.Result{
		DaemonID: "daemon-cloud",
		Endpoint: endpoint.Endpoint{
			ID: "ep-text", Label: "Text", LabelSource: endpoint.SourceCloud,
			DaemonIdentity: endpoint.DaemonIdentity{DeviceID: "device-local", DeviceFingerprint: "ed25519-sha256:device"},
			Enabled:        true, ConnectMode: endpoint.ConnectOnDemand,
			Routes: map[endpoint.RouteID]endpoint.AccessRoute{
				"cloud": {ID: "cloud", Kind: endpoint.RouteManagedWebRTC, Enabled: true, Source: endpoint.SourceCloud, PolicySource: endpoint.SourceLocal, TargetDeviceID: "device-local", CredentialRef: "managed-ref"},
			},
		},
		Credential: remoteauth.ClientAccessCredential{Version: 3, EndpointID: "ep-text", Identity: identity},
	})
	if view.DaemonID != "daemon-cloud" || view.DeviceID != "device-local" {
		t.Fatalf("view daemon=%q device=%q", view.DaemonID, view.DeviceID)
	}
	var output bytes.Buffer
	if err := writeCloudConnectView(&output, view); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if !strings.Contains(text, "Daemon") || !strings.Contains(text, "daemon-cloud") ||
		!strings.Contains(text, "Device") || !strings.Contains(text, "device-local") {
		t.Fatalf("cloud connect text output = %q", text)
	}
}

func TestCloudConnectCommandReportsCloudUnavailableWithoutBlockingLocal(t *testing.T) {
	originalLoad, originalPair := cloudConnectLoadSession, cloudConnectPair
	t.Cleanup(func() { cloudConnectLoadSession, cloudConnectPair = originalLoad, originalPair })
	cloudConnectLoadSession = func(context.Context) (account.Session, *cloudv1.GetCurrentAccountResponse, error) {
		return account.Session{ControllerOrigin: "https://cloud.anytty.com", AccessToken: "token"}, nil, nil
	}
	cloudConnectPair = func(context.Context, accountpairing.Options) (accountpairing.Result, error) {
		return accountpairing.Result{}, accountpairing.ErrCloudRouteUnavailable
	}
	command := cloudConnectCommand()
	command.SetArgs([]string{"daemon-1"})
	err := command.ExecuteContext(context.Background())
	if err == nil || !errors.Is(err, accountpairing.ErrCloudRouteUnavailable) ||
		!strings.Contains(err.Error(), "local, LAN, SSH") {
		t.Fatalf("cloud unavailable error = %v", err)
	}
}
