package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func v3AssistCommand(socket *string, logFile *string) *cobra.Command {
	command := &cobra.Command{Use: "assist", Short: "Temporary assistance codes and host consent"}
	command.AddCommand(v3AssistHostCommand(socket, logFile))
	command.AddCommand(v3AssistPendingCommand(socket, logFile))
	command.AddCommand(v3AssistApproveCommand(socket, logFile, true))
	command.AddCommand(v3AssistApproveCommand(socket, logFile, false))
	command.AddCommand(v3AssistJoinCommand())
	return command
}

func v3AssistHostCommand(socket *string, logFile *string) *cobra.Command {
	var ttl time.Duration
	var viewOnly bool
	var jsonOutput bool
	var live bool
	var printOnly bool
	command := &cobra.Command{
		Use: "host", Short: "Create a 9-digit temporary assistance code", Args: cobra.NoArgs,
		Long: "Create a temporary assistance code. In an interactive terminal this opens a live console for consent, pause/resume, and disconnect/revoke. Scripts and redirected output keep the print-only behavior.",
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
			level := remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL
			if viewOnly {
				level = remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY
			}
			result, err := application.AssistCodeCreate(cmd.Context(), &apipb.AssistCodeCreateCommand{TtlSeconds: int64(ttl / time.Second), MaxLevel: level})
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}
			if err := writeCLIFields(cmd.OutOrStdout(),
				cliField{Label: "Assist code", Value: result.GetAssistCode()},
				cliField{Label: "LAN PIN", Value: result.GetLanPin()},
				cliField{Label: "Expires", Value: formatTerminalTime(time.Unix(0, result.GetExpiresAtUnixNano()).UTC())},
			); err != nil {
				return err
			}
			if printOnly || !live && !assistConsoleIsTTY(cmd.InOrStdin(), cmd.OutOrStdout()) {
				return nil
			}
			return runAssistConsole(cmd.Context(), application, result, assistConsoleOptions{
				Input: cmd.InOrStdin(), Output: cmd.OutOrStdout(),
			})
		},
	}
	command.Flags().DurationVar(&ttl, "ttl", 5*time.Minute, "code lifetime (maximum 10m)")
	command.Flags().BoolVar(&viewOnly, "view-only", false, "only allow desktop viewing")
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	command.Flags().BoolVar(&live, "live", false, "keep a terminal console open for consent and session control")
	command.Flags().BoolVar(&printOnly, "print-only", false, "print the code and exit even in an interactive terminal")
	return command
}

func assistConsoleIsTTY(input io.Reader, output io.Writer) bool {
	inputFile, inputOK := input.(*os.File)
	outputFile, outputOK := output.(*os.File)
	return inputOK && outputOK && term.IsTerminal(int(inputFile.Fd())) && term.IsTerminal(int(outputFile.Fd()))
}

func v3AssistPendingCommand(socket *string, logFile *string) *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{
		Use: "pending", Short: "List pending host consent requests", Args: cobra.NoArgs,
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
			result, err := application.AssistConsentList(cmd.Context(), &apipb.AssistConsentListCommand{})
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result.GetRequests())
			}
			rows := make([][]string, 0, len(result.GetRequests()))
			for _, request := range result.GetRequests() {
				rows = append(rows, []string{request.GetRequestId(), request.GetAssistCode(), request.GetClientLabel(), request.GetRequestedLevel().String(), formatTerminalTime(time.Unix(0, request.GetExpiresAtUnixNano()).UTC())})
			}
			return writeCLITable(cmd.OutOrStdout(), []string{"REQUEST", "CODE", "CLIENT", "LEVEL", "EXPIRES"}, rows)
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func v3AssistApproveCommand(socket *string, logFile *string, approve bool) *cobra.Command {
	var viewOnly bool
	name := "deny"
	if approve {
		name = "approve"
	}
	command := &cobra.Command{
		Use: name + " REQUEST_ID", Short: "Resolve a pending assistance consent request", Args: cobra.ExactArgs(1),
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
			level := remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL
			if viewOnly {
				level = remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY
			}
			if _, err := application.AssistConsentDecide(cmd.Context(), &apipb.AssistConsentDecideCommand{RequestId: args[0], Allow: approve, GrantedLevel: level}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n", name, args[0])
			return nil
		},
	}
	if approve {
		command.Flags().BoolVar(&viewOnly, "view-only", false, "grant only desktop viewing")
	}
	return command
}

func v3AssistJoinCommand() *cobra.Command {
	return &cobra.Command{
		Use: "join CODE", Short: "Join a temporary assistance session", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("assist join requires a configured Cloud Edge or LAN resolver; use the native app or `anytty assist host` on the controlled device")
		},
	}
}
