package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	clientprotocol "github.com/anytty/anytty/access/engine/adapter/protocol"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/spf13/cobra"
)

func v3AccessCommand(socket *string, logFile *string) *cobra.Command {
	command := &cobra.Command{Use: "access", Short: "Inspect and revoke terminal pool client-bound access"}
	command.AddCommand(accessRunCommand(socket, logFile))
	command.AddCommand(accessStartCommand(socket))
	command.AddCommand(accessStopCommand(socket))
	command.AddCommand(accessRestartCommand(socket))
	command.AddCommand(accessStatusCommand(socket))
	command.AddCommand(accessLogsCommand())
	command.AddCommand(v3AccessIdentityCommand(socket, logFile))
	command.AddCommand(v3AccessListCommand(socket, logFile))
	command.AddCommand(v3AccessRevokeCommand(socket, logFile))
	command.AddCommand(v3AccessSessionsCommand(socket, logFile))
	command.AddCommand(v3AccessSetViewOnlyCommand(socket, logFile))
	command.AddCommand(v3AccessKickCommand(socket, logFile))
	return command
}

func v3AccessIdentityCommand(socket *string, logFile *string) *cobra.Command {
	jsonOutput := false
	command := &cobra.Command{
		Use: "identity", Short: "Show the local terminal pool global DeviceIdentity", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := dialOrStartV3ClientContext(cmd.Context(), resolveV3Socket(*socket), resolveV3LogFilePath(*logFile), nil)
			if err != nil {
				return err
			}
			defer client.Close()
			application, err := newLocalApplicationSession(client)
			if err != nil {
				return err
			}
			response, err := clientprotocol.VerifyDaemonIdentityResult(cmd.Context(), application, clientendpoint.DaemonIdentity{})
			if err != nil {
				return err
			}
			result := response.GetIdentity()
			view := struct {
				DeviceID          string `json:"device_id"`
				DeviceFingerprint string `json:"device_fingerprint"`
				DevicePublicKey   string `json:"device_public_key"`
			}{result.GetDeviceId(), result.GetDeviceFingerprint(), base64.RawURLEncoding.EncodeToString(result.GetDevicePublicKey())}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(view)
			}
			return writeCLIFields(cmd.OutOrStdout(),
				cliField{Label: "Device", Value: view.DeviceID},
				cliField{Label: "Fingerprint", Value: view.DeviceFingerprint},
				cliField{Label: "Public key", Value: view.DevicePublicKey},
			)
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func v3AccessListCommand(socket *string, logFile *string) *cobra.Command {
	jsonOutput := false
	command := &cobra.Command{
		Use: "list", Short: "List pool-local client access grants", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := dialOrStartV3ClientContext(cmd.Context(), resolveV3Socket(*socket), resolveV3LogFilePath(*logFile), nil)
			if err != nil {
				return err
			}
			defer client.Close()
			application, err := newLocalApplicationSession(client)
			if err != nil {
				return err
			}
			response, err := application.ClientAccessList(cmd.Context(), &apipb.ClientAccessListCommand{})
			if err != nil {
				return err
			}
			result := response.GetAccess()
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result.GetRecords())
			}
			if len(result.GetRecords()) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No client access grants")
				return nil
			}
			rows := make([][]string, 0, len(result.GetRecords()))
			now := time.Now().UTC()
			for _, record := range result.GetRecords() {
				state := "active"
				if record.GetRevokedAtUnixNano() != 0 {
					state = "revoked"
				} else if record.GetExpiresAtUnixNano() != 0 && !now.Before(time.Unix(0, record.GetExpiresAtUnixNano())) {
					state = "expired"
				}
				expires := "never"
				if record.GetExpiresAtUnixNano() != 0 {
					expires = formatTerminalTime(time.Unix(0, record.GetExpiresAtUnixNano()).UTC())
				}
				name := strings.TrimSpace(record.GetAccessLabel())
				if name == "" {
					name = strings.TrimSpace(record.GetClientLabel())
				}
				if name == "" {
					name = "(unnamed)"
				}
				device := strings.TrimSpace(record.GetClientLabel())
				if device == "" {
					device = "(unknown)"
				}
				rows = append(rows, []string{
					name, device, record.GetGrantId(), state, formatClientAccessPolicy(record.GetPolicy()),
					formatTerminalTime(time.Unix(0, record.GetIssuedAtUnixNano()).UTC()), expires, record.GetSubjectKeyFingerprint(),
				})
			}
			return writeCLITable(cmd.OutOrStdout(), []string{"NAME", "DEVICE", "GRANT", "STATE", "SCOPE", "ISSUED", "EXPIRES", "DEVICE KEY"}, rows)
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func formatClientAccessPolicy(policy *remoteauthpb.AccessPolicy) string {
	if policy == nil {
		return "unknown"
	}
	level := "view-only"
	if policy.GetLevel() == remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL {
		level = "full"
	}
	mode := "persistent"
	if policy.GetMode() == remoteauthpb.GrantMode_GRANT_MODE_EPHEMERAL {
		mode = "ephemeral"
	}
	origin := strings.TrimPrefix(strings.ToLower(policy.GetOrigin().String()), "grant_origin_")
	values := []string{level, mode, origin}
	if policy.GetManageAccess() {
		values = append(values, "manage-access")
	}
	return strings.Join(values, ",")
}

func v3AccessRevokeCommand(socket *string, logFile *string) *cobra.Command {
	jsonOutput := false
	command := &cobra.Command{
		Use: "revoke GRANT_ID", Short: "Revoke one pool-local client access grant", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			grantID := strings.TrimSpace(args[0])
			if grantID == "" {
				return usageCLIError("grant id is required")
			}
			client, err := dialOrStartV3ClientContext(cmd.Context(), resolveV3Socket(*socket), resolveV3LogFilePath(*logFile), nil)
			if err != nil {
				return err
			}
			defer client.Close()
			application, err := newLocalApplicationSession(client)
			if err != nil {
				return err
			}
			response, err := application.ClientAccessRevoke(cmd.Context(), &apipb.ClientAccessRevokeCommand{Request: &remoteauthpb.ClientAccessRevokeRequest{GrantId: grantID}})
			if err != nil {
				return err
			}
			result := response.GetRecord()
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Revoked client access grant %s for %s\n", result.GetGrantId(), result.GetSubjectKeyFingerprint())
			return nil
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func v3AccessSessionsCommand(socket *string, logFile *string) *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{
		Use: "sessions", Short: "List active remote sessions", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := dialOrStartV3ClientContext(cmd.Context(), resolveV3Socket(*socket), resolveV3LogFilePath(*logFile), nil)
			if err != nil {
				return err
			}
			defer client.Close()
			application, err := newLocalApplicationSession(client)
			if err != nil {
				return err
			}
			result, err := application.ActiveSessionList(cmd.Context(), &apipb.ActiveSessionListCommand{})
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result.GetSessions())
			}
			rows := make([][]string, 0, len(result.GetSessions()))
			for _, session := range result.GetSessions() {
				rows = append(rows, []string{session.GetSessionId(), session.GetClientLabel(), session.GetAccessLabel(), session.GetEffectiveLevel().String(), session.GetGrantMode().String(), formatTerminalTime(time.Unix(0, session.GetConnectedAtUnixNano()).UTC())})
			}
			return writeCLITable(cmd.OutOrStdout(), []string{"SESSION", "CLIENT", "ACCESS", "LEVEL", "MODE", "CONNECTED"}, rows)
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func v3AccessSetViewOnlyCommand(socket *string, logFile *string) *cobra.Command {
	var disabled bool
	command := &cobra.Command{
		Use: "view-only SESSION_ID", Short: "Pause or resume input for one active session", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := dialOrStartV3ClientContext(cmd.Context(), resolveV3Socket(*socket), resolveV3LogFilePath(*logFile), nil)
			if err != nil {
				return err
			}
			defer client.Close()
			application, err := newLocalApplicationSession(client)
			if err != nil {
				return err
			}
			viewOnly := !disabled
			result, err := application.ActiveSessionSetViewOnly(cmd.Context(), &apipb.ActiveSessionSetViewOnlyCommand{SessionId: args[0], ViewOnly: viewOnly})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s view-only=%t\n", result.GetSession().GetSessionId(), result.GetSession().GetEffectiveLevel() == remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY)
			return nil
		},
	}
	command.Flags().BoolVar(&disabled, "off", false, "restore full control")
	return command
}

func v3AccessKickCommand(socket *string, logFile *string) *cobra.Command {
	var revoke bool
	command := &cobra.Command{
		Use: "kick SESSION_ID", Short: "Disconnect one active session", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := dialOrStartV3ClientContext(cmd.Context(), resolveV3Socket(*socket), resolveV3LogFilePath(*logFile), nil)
			if err != nil {
				return err
			}
			defer client.Close()
			application, err := newLocalApplicationSession(client)
			if err != nil {
				return err
			}
			result, err := application.ActiveSessionKick(cmd.Context(), &apipb.ActiveSessionKickCommand{SessionId: args[0], RevokeGrant: revoke})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "kicked %s revoked=%t\n", args[0], result.GetRevoked())
			return nil
		},
	}
	command.Flags().BoolVar(&revoke, "revoke", false, "also persist revocation of the session grant")
	return command
}
