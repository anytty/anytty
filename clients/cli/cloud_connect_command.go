package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	"github.com/anytty/anytty/access/engine/adapter/webrtc/pion"
	"github.com/anytty/anytty/access/engine/endpoint"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var (
	cloudConnectLoadSession = loadCurrentCloudAccount
	cloudConnectPair        = accountpairing.Pair
)

type cloudConnectRouteView struct {
	RouteID       string `json:"route_id"`
	Kind          string `json:"kind"`
	Enabled       bool   `json:"enabled"`
	CredentialRef string `json:"credential_ref,omitempty"`
	TargetDevice  string `json:"target_device_id,omitempty"`
}

type cloudConnectView struct {
	EndpointID        string                  `json:"endpoint_id"`
	DaemonID          string                  `json:"daemon_id"`
	DeviceID          string                  `json:"device_id"`
	DeviceFingerprint string                  `json:"device_fingerprint"`
	CredentialID      string                  `json:"credential_fingerprint"`
	Routes            []cloudConnectRouteView `json:"routes"`
	NextSteps         []string                `json:"next_steps"`
}

func cloudConnectCommand() *cobra.Command {
	var endpointID string
	var label string
	var jsonOutput bool
	command := &cobra.Command{
		Use:   "connect <DAEMON_ID>",
		Short: "Connect to one same-account enrolled daemon and save its routes",
		Long: "Exchange the optional Cloud account session for a short-lived Controller attestation, " +
			"complete the daemon AccountOpen handshake, and save the daemon-issued persistent grant, " +
			"CloudRouteGrant, Edge locator, and route projection locally. Later connections use the normal " +
			"CapabilityOpen path and do not request another attestation.\n\n" +
			"This never sends your account Access/Refresh token to an Edge or daemon. Local, LAN, SSH, " +
			"pairing, and assist connections remain available without this command.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
				defer cancel()
			}
			daemonID := strings.TrimSpace(args[0])
			if daemonID == "" {
				return usageCLIError("cloud connect requires a daemon ID")
			}
			session, _, err := cloudConnectLoadSession(ctx)
			if err != nil {
				return err
			}
			accountClient, err := account.NewClient(session.ControllerOrigin)
			if err != nil {
				return err
			}
			edgeClient, err := cloudclient.NewEdgeClient(cloudclient.Config{
				BootID: uuid.NewString(), SoftwareVersion: "anytty-cli",
			})
			if err != nil {
				return err
			}
			result, err := cloudConnectPair(ctx, accountpairing.Options{
				Account: accountClient, AccessToken: session.AccessToken, DaemonID: daemonID,
				EndpointID: endpoint.EndpointID(strings.TrimSpace(endpointID)), Label: strings.TrimSpace(label),
				Product: cloudv1.ClientProduct_CLIENT_PRODUCT_CLI, Credentials: accountpairing.NewCredentialStore(v3RemoteCredentialDir()),
				Peers: pion.Factory{}, Cloud: edgeClient, Now: time.Now,
			})
			if err != nil {
				if errors.Is(err, accountpairing.ErrCloudRouteUnavailable) || errors.Is(err, accountpairing.ErrDaemonUnavailable) {
					return fmt.Errorf("%w\nCloud is unavailable for this daemon; existing local, LAN, SSH, pairing, and assist connections are unaffected", err)
				}
				return err
			}
			view := cloudConnectViewFromResult(result)
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(view)
			}
			return writeCloudConnectView(cmd.OutOrStdout(), view)
		},
	}
	command.Flags().StringVar(&endpointID, "id", "", "client-local endpoint ID (defaults to the daemon ID)")
	command.Flags().StringVar(&label, "label", "", "override the endpoint display label")
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func cloudConnectViewFromResult(result accountpairing.Result) cloudConnectView {
	routes := result.Endpoint.RouteList()
	views := make([]cloudConnectRouteView, 0, len(routes))
	for _, route := range routes {
		views = append(views, cloudConnectRouteView{
			RouteID: string(route.ID), Kind: string(route.Kind), Enabled: route.Enabled,
			CredentialRef: route.CredentialRef, TargetDevice: route.TargetDeviceID,
		})
	}
	return cloudConnectView{
		EndpointID: string(result.Endpoint.ID), DaemonID: result.DaemonID,
		DeviceID: result.Endpoint.DaemonIdentity.DeviceID, DeviceFingerprint: result.Endpoint.DaemonIdentity.DeviceFingerprint,
		CredentialID: result.Credential.Identity.Fingerprint, Routes: views,
		NextSteps: []string{
			fmt.Sprintf("Run `anytty endpoint show %s` to inspect the saved routes.", result.Endpoint.ID),
			"Future connections use the saved daemon grant and do not request another account attestation.",
			"Local, LAN, SSH, pairing, and assist connections remain available without Cloud.",
		},
	}
}

func writeCloudConnectView(output io.Writer, view cloudConnectView) error {
	if err := writeCLIFields(output,
		cliField{Label: "Endpoint", Value: view.EndpointID},
		cliField{Label: "Daemon", Value: view.DaemonID},
		cliField{Label: "Device", Value: view.DeviceID},
		cliField{Label: "Fingerprint", Value: view.DeviceFingerprint},
		cliField{Label: "Client key", Value: view.CredentialID},
	); err != nil {
		return err
	}
	if _, err := io.WriteString(output, "\nRoutes\n"); err != nil {
		return err
	}
	rows := make([][]string, 0, len(view.Routes))
	for _, route := range view.Routes {
		state := "disabled"
		if route.Enabled {
			state = "enabled"
		}
		rows = append(rows, []string{route.RouteID, route.Kind, state, route.TargetDevice})
	}
	if err := writeCLITable(output, []string{"ID", "KIND", "STATE", "TARGET"}, rows); err != nil {
		return err
	}
	if _, err := io.WriteString(output, "\nNext steps\n"); err != nil {
		return err
	}
	for _, step := range view.NextSteps {
		if _, err := fmt.Fprintf(output, "  - %s\n", step); err != nil {
			return err
		}
	}
	return nil
}
