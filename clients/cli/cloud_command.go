package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	cloud "github.com/anytty/anytty/access/cloud"
	accesscontract "github.com/anytty/anytty/access/contract"
	accessruntime "github.com/anytty/anytty/access/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/proto/access/apipb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const defaultCloudConsoleOrigin = "https://cloud.anytty.com/app"

func cloudCommand(socket, logFile, configPath *string) *cobra.Command {
	command := &cobra.Command{Use: "cloud", Short: "Manage AnyTTY Cloud enrollment and optional account login", Args: cobra.NoArgs}
	command.AddCommand(cloudEnrollCommand(socket, logFile, configPath))
	command.AddCommand(cloudLoginCommandWithRuntime(socket, logFile, configPath))
	command.AddCommand(cloudAccountCommand())
	command.AddCommand(cloudDevicesCommand())
	command.AddCommand(cloudConnectCommand())
	command.AddCommand(cloudUsageCommand())
	command.AddCommand(cloudLogoutCommandWithRuntime(socket, logFile, configPath))
	command.AddCommand(cloudStatusCommand(socket, logFile, configPath))
	command.AddCommand(cloudEnableCommand(socket, logFile, configPath))
	command.AddCommand(cloudDisableCommand(socket, logFile, configPath))
	command.AddCommand(cloudEdgeCommand(socket, logFile))
	return command
}

func cloudStatusCommand(socket, logFile, configPath *string) *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{Use: "status", Aliases: []string{"state", "states"}, Short: "Show local terminal pool Cloud runtime state", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		status, err := readCloudStatusForCLI(cmd, socket, logFile, configPath)
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(status)
		}
		return writeCloudStatus(cmd, status)
	}}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func cloudEnableCommand(socket, logFile, configPath *string) *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{Use: "enable", Aliases: []string{"resume", "on"}, Short: "Resume Cloud runtime without re-enrolling", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := accessruntime.RemoveCloudDisabled(); err != nil {
			return err
		}
		status, err := runCloudControlWhenRunning(cmd, socket, logFile, configPath, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
			return application.RemoteCloudEnable(ctx, &apipb.RemoteCloudEnableCommand{})
		})
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(status)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Cloud runtime enabled.")
		return writeCloudStatus(cmd, status)
	}}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func cloudDisableCommand(socket, logFile, configPath *string) *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{Use: "disable", Aliases: []string{"pause", "off"}, Short: "Temporarily stop using Cloud without deleting enrollment", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := accessruntime.WriteCloudDisabled("disabled by local command"); err != nil {
			return err
		}
		status, err := runCloudControlWhenRunning(cmd, socket, logFile, configPath, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
			return application.RemoteCloudDisable(ctx, &apipb.RemoteCloudDisableCommand{})
		})
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(status)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Cloud runtime disabled.")
		return writeCloudStatus(cmd, status)
	}}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func cloudEdgeCommand(socket, logFile *string) *cobra.Command {
	command := &cobra.Command{Use: "edge", Short: "Inspect and reselect the terminal pool Cloud Edge", Args: cobra.NoArgs}
	command.AddCommand(cloudEdgeListCommand(socket, logFile), cloudEdgePreferCommand(socket, logFile), cloudEdgeReselectCommand(socket, logFile))
	return command
}

func cloudEdgeListCommand(socket, logFile *string) *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{Use: "list", Short: "Probe and rank available Edge servers", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		selection, err := callCloudEdge(cmd, socket, logFile, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudEdgesResult, error) {
			return application.RemoteCloudEdges(ctx, &apipb.RemoteCloudEdgesCommand{})
		})
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(selection)
		}
		return writeCloudEdgeSelection(cmd, selection)
	}}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func cloudEdgePreferCommand(socket, logFile *string) *cobra.Command {
	return &cobra.Command{Use: "prefer EDGE_ID_OR_NAME", Short: "Prefer one Edge and immediately reselect", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		current, err := callCloudEdge(cmd, socket, logFile, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudEdgesResult, error) {
			return application.RemoteCloudEdges(ctx, &apipb.RemoteCloudEdgesCommand{})
		})
		if err != nil {
			return err
		}
		edgeID, err := resolveCloudEdgeSelector(current, args[0])
		if err != nil {
			return err
		}
		selection, err := callCloudEdge(cmd, socket, logFile, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudEdgesResult, error) {
			return application.RemoteCloudPreferEdge(ctx, &apipb.RemoteCloudPreferEdgeCommand{EdgeId: edgeID, ExpectedPreferenceRevision: current.GetPreferenceRevision()})
		})
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Edge preference saved; Cloud connection is reselecting without restarting the pool.")
		return writeCloudEdgeSelection(cmd, selection)
	}}
}

func cloudEdgeReselectCommand(socket, logFile *string) *cobra.Command {
	return &cobra.Command{Use: "reselect", Short: "Probe and reselect an Edge without restarting the pool", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		selection, err := callCloudEdge(cmd, socket, logFile, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudEdgesResult, error) {
			return application.RemoteCloudReselectEdge(ctx, &apipb.RemoteCloudReselectEdgeCommand{})
		})
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Cloud Edge reselected without restarting the pool.")
		return writeCloudEdgeSelection(cmd, selection)
	}}
}

type localApplicationSession interface {
	RemoteCloudStatus(context.Context, *apipb.RemoteCloudStatusCommand) (*apipb.RemoteCloudStatusResult, error)
	RemoteCloudEnable(context.Context, *apipb.RemoteCloudEnableCommand) (*apipb.RemoteCloudStatusResult, error)
	RemoteCloudDisable(context.Context, *apipb.RemoteCloudDisableCommand) (*apipb.RemoteCloudStatusResult, error)
	RemoteCloudEdges(context.Context, *apipb.RemoteCloudEdgesCommand) (*apipb.RemoteCloudEdgesResult, error)
	RemoteCloudPreferEdge(context.Context, *apipb.RemoteCloudPreferEdgeCommand) (*apipb.RemoteCloudEdgesResult, error)
	RemoteCloudReselectEdge(context.Context, *apipb.RemoteCloudReselectEdgeCommand) (*apipb.RemoteCloudEdgesResult, error)
}

func callCloudEdge(cmd *cobra.Command, socket, logFile *string, call func(context.Context, localApplicationSession) (*apipb.RemoteCloudEdgesResult, error)) (*cloudv1.DaemonEdgeSelection, error) {
	ctx := cmd.Context()
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
	}
	application, client, err := dialLocalApplicationSession(ctx, resolveV3Socket(*socket), resolveV3LogFilePath(*logFile))
	if err != nil {
		return nil, err
	}
	defer client.Close()
	response, err := call(ctx, application)
	if err != nil {
		return nil, err
	}
	if response.GetSelection() == nil {
		return nil, errors.New("pool returned no Edge selection")
	}
	return response.GetSelection(), nil
}

func readCloudStatusForCLI(cmd *cobra.Command, socket, logFile, configPath *string) (cloudStatusView, error) {
	socketPath := resolveV3Socket(*socket)
	pool, _, err := poolStatus(socketPath, *logFile, *configPath)
	if err != nil {
		return cloudStatusView{}, err
	}
	if pool.State == "running" {
		response, err := callCloudStatus(cmd, socket, logFile, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
			return application.RemoteCloudStatus(ctx, &apipb.RemoteCloudStatusCommand{})
		})
		if err != nil {
			return cloudStatusView{}, err
		}
		return cloudStatusViewFromProto(response), nil
	}
	status, err := accessruntime.LoadCloudStatus(v3CloudEnrollmentRecordPath(), v3CloudDisabledPath(), nil, false, "")
	if err != nil {
		return cloudStatusView{}, err
	}
	return cloudStatusViewFromCore(status), nil
}

func runCloudControlWhenRunning(cmd *cobra.Command, socket, logFile, configPath *string, call func(context.Context, localApplicationSession) (*apipb.RemoteCloudStatusResult, error)) (cloudStatusView, error) {
	socketPath := resolveV3Socket(*socket)
	pool, _, err := poolStatus(socketPath, *logFile, *configPath)
	if err != nil {
		return cloudStatusView{}, err
	}
	if pool.State == "running" {
		response, err := callCloudStatus(cmd, socket, logFile, call)
		if err != nil {
			return cloudStatusView{}, err
		}
		return cloudStatusViewFromProto(response), nil
	}
	status, err := accessruntime.LoadCloudStatus(v3CloudEnrollmentRecordPath(), v3CloudDisabledPath(), nil, false, "")
	if err != nil {
		return cloudStatusView{}, err
	}
	return cloudStatusViewFromCore(status), nil
}

func callCloudStatus(cmd *cobra.Command, socket, logFile *string, call func(context.Context, localApplicationSession) (*apipb.RemoteCloudStatusResult, error)) (*apipb.RemoteCloudStatusResult, error) {
	ctx := cmd.Context()
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	application, client, err := dialLocalApplicationSession(ctx, resolveV3Socket(*socket), resolveV3LogFilePath(*logFile))
	if err != nil {
		return nil, err
	}
	defer client.Close()
	response, err := call(ctx, application)
	if err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("pool returned no Cloud status")
	}
	return response, nil
}

func resolveCloudEdgeSelector(selection *cloudv1.DaemonEdgeSelection, selector string) (string, error) {
	selector = strings.TrimSpace(selector)
	if strings.EqualFold(selector, "auto") {
		return "", nil
	}
	matches := make([]string, 0, 1)
	for _, candidate := range selection.GetCandidates() {
		locator := candidate.GetLocator()
		if locator.GetEdgeId() == selector {
			return locator.GetEdgeId(), nil
		}
		if strings.EqualFold(locator.GetName(), selector) {
			matches = append(matches, locator.GetEdgeId())
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("Edge name %q is ambiguous; use an Edge ID", selector)
	}
	return "", fmt.Errorf("Edge %q was not found", selector)
}

func writeCloudEdgeSelection(cmd *cobra.Command, selection *cloudv1.DaemonEdgeSelection) error {
	preferred := selection.GetPreferredEdgeId()
	if preferred == "" {
		preferred = "auto"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Daemon: %s\nPreferred: %s\nSelected: %s\n", selection.GetDaemonId(), preferred, selection.GetSelectedEdgeId())
	rows := make([][]string, 0, len(selection.GetCandidates()))
	for _, candidate := range selection.GetCandidates() {
		locator, measurement := candidate.GetLocator(), candidate.GetMeasurement()
		latency, failures := "-", "-"
		if measurement != nil {
			latency = fmt.Sprintf("%d ms", measurement.GetConnectLatencyMs())
			failures = fmt.Sprintf("%.0f%%", measurement.GetConnectionFailureRate()*100)
		}
		flags := ""
		if candidate.GetCurrent() {
			flags += "current "
		}
		if candidate.GetPreferred() {
			flags += "preferred"
		}
		rows = append(rows, []string{locator.GetEdgeId(), locator.GetName(), locator.GetRegion(), latency, failures, fmt.Sprintf("%.1f", candidate.GetScore()), candidate.GetStatus(), strings.TrimSpace(flags)})
	}
	return writeCLITable(cmd.OutOrStdout(), []string{"EDGE ID", "NAME", "REGION", "LATENCY", "CONNECT FAIL", "SCORE", "STATUS", "FLAGS"}, rows)
}

const cloudLocalFallbackNote = "Local, LAN, SSH, pair, and assist connections remain available without AnyTTY Cloud."

type cloudStatusView struct {
	Enrolled          bool                           `json:"enrolled"`
	Enabled           bool                           `json:"enabled"`
	Running           bool                           `json:"running"`
	Ready             bool                           `json:"ready"`
	State             string                         `json:"state"`
	Detail            string                         `json:"detail,omitempty"`
	CloudRouteState   accesscontract.CloudRouteState `json:"cloud_route_state"`
	CloudRouteDetail  string                         `json:"cloud_route_detail,omitempty"`
	LocalFallbackNote string                         `json:"local_fallback_note,omitempty"`
	DaemonID          string                         `json:"daemon_id,omitempty"`
	AccountID         string                         `json:"account_id,omitempty"`
	EdgeID            string                         `json:"edge_id,omitempty"`
	EdgeName          string                         `json:"edge_name,omitempty"`
	EdgeRegion        string                         `json:"edge_region,omitempty"`
	PublicEndpoint    string                         `json:"public_endpoint,omitempty"`
	ServerName        string                         `json:"server_name,omitempty"`
	LifecycleState    string                         `json:"lifecycle_state,omitempty"`
	LifecycleRevision uint64                         `json:"lifecycle_revision,omitempty"`
	ActiveSessions    int                            `json:"active_sessions,omitempty"`
	EnrolledAt        string                         `json:"enrolled_at,omitempty"`
	UpdatedAt         string                         `json:"updated_at,omitempty"`
	RecordPath        string                         `json:"record_path,omitempty"`
	DisabledPath      string                         `json:"disabled_path,omitempty"`
}

func cloudStatusViewFromCore(status accesscontract.RemoteCloudStatus) cloudStatusView {
	view := cloudStatusView{
		Enrolled: status.Enrolled, Enabled: status.Enabled, Running: status.Running, Ready: status.Ready,
		State: status.State, Detail: status.Detail, DaemonID: status.DaemonID, AccountID: status.AccountID,
		EdgeID: status.EdgeID, EdgeName: status.EdgeName, EdgeRegion: status.EdgeRegion,
		PublicEndpoint: status.PublicEndpoint, ServerName: status.ServerName,
		LifecycleState: status.LifecycleState, LifecycleRevision: status.LifecycleRevision, ActiveSessions: status.ActiveSessions,
		EnrolledAt: formatCloudTime(status.EnrolledAt), UpdatedAt: formatCloudTime(status.UpdatedAt),
		RecordPath: status.RecordPath, DisabledPath: status.DisabledPath,
	}
	applyCloudRouteState(&view, status)
	return view
}

func cloudStatusViewFromProto(status *apipb.RemoteCloudStatusResult) cloudStatusView {
	if status == nil {
		return cloudStatusView{}
	}
	view := cloudStatusView{
		Enrolled: status.GetEnrolled(), Enabled: status.GetEnabled(), Running: status.GetRunning(), Ready: status.GetReady(),
		State: status.GetState(), Detail: status.GetDetail(), DaemonID: status.GetDaemonId(), AccountID: status.GetAccountId(),
		EdgeID: status.GetEdgeId(), EdgeName: status.GetEdgeName(), EdgeRegion: status.GetEdgeRegion(),
		PublicEndpoint: status.GetPublicEndpoint(), ServerName: status.GetServerName(),
		LifecycleState: status.GetLifecycleState(), LifecycleRevision: status.GetLifecycleRevision(), ActiveSessions: int(status.GetActiveSessions()),
		EnrolledAt: formatCloudUnixNano(status.GetEnrolledAtUnixNano()), UpdatedAt: formatCloudUnixNano(status.GetUpdatedAtUnixNano()),
		RecordPath: status.GetRecordPath(), DisabledPath: status.GetDisabledPath(),
	}
	applyCloudRouteState(&view, accesscontract.RemoteCloudStatus{
		Enrolled: view.Enrolled, Enabled: view.Enabled, Running: view.Running, Ready: view.Ready,
		State: view.State, Detail: view.Detail,
	})
	return view
}

func applyCloudRouteState(view *cloudStatusView, status accesscontract.RemoteCloudStatus) {
	if view == nil {
		return
	}
	view.CloudRouteState = accesscontract.CloudRouteStateForStatus(status)
	view.CloudRouteDetail = status.Detail
	view.LocalFallbackNote = cloudLocalFallbackNote
}

func (view cloudStatusView) routeState() accesscontract.CloudRouteState {
	if view.CloudRouteState == "" {
		return accesscontract.CloudRouteDegraded
	}
	return view.CloudRouteState
}

func writeCloudStatus(cmd *cobra.Command, status cloudStatusView) error {
	fields := []cliField{
		{Label: "State", Value: status.State},
		{Label: "Cloud route", Value: string(status.routeState())},
		{Label: "Enrolled", Value: formatCloudBool(status.Enrolled)},
		{Label: "Enabled", Value: formatCloudBool(status.Enabled)},
		{Label: "Running", Value: formatCloudBool(status.Running)},
		{Label: "Ready", Value: formatCloudBool(status.Ready)},
	}
	if status.Detail != "" {
		fields = append(fields, cliField{Label: "Detail", Value: status.Detail})
	}
	if status.LocalFallbackNote != "" {
		fields = append(fields, cliField{Label: "Fallback", Value: status.LocalFallbackNote})
	}
	if status.DaemonID != "" {
		fields = append(fields, cliField{Label: "Daemon", Value: status.DaemonID})
	}
	if status.AccountID != "" {
		fields = append(fields, cliField{Label: "Account", Value: status.AccountID})
	}
	if status.EdgeID != "" {
		edge := status.EdgeID
		if status.EdgeName != "" {
			edge = fmt.Sprintf("%s (%s)", status.EdgeName, status.EdgeID)
		}
		if status.EdgeRegion != "" {
			edge += " " + status.EdgeRegion
		}
		fields = append(fields, cliField{Label: "Edge", Value: edge})
	}
	if status.PublicEndpoint != "" {
		fields = append(fields, cliField{Label: "Endpoint", Value: status.PublicEndpoint})
	}
	if status.ServerName != "" {
		fields = append(fields, cliField{Label: "ServerName", Value: status.ServerName})
	}
	if status.LifecycleState != "" {
		fields = append(fields, cliField{Label: "Lifecycle", Value: fmt.Sprintf("%s rev=%d", status.LifecycleState, status.LifecycleRevision)})
	}
	if status.ActiveSessions > 0 {
		fields = append(fields, cliField{Label: "Sessions", Value: fmt.Sprintf("%d", status.ActiveSessions)})
	}
	if status.EnrolledAt != "" {
		fields = append(fields, cliField{Label: "EnrolledAt", Value: status.EnrolledAt})
	}
	if status.UpdatedAt != "" {
		fields = append(fields, cliField{Label: "UpdatedAt", Value: status.UpdatedAt})
	}
	if status.RecordPath != "" {
		fields = append(fields, cliField{Label: "Record", Value: status.RecordPath})
	}
	if status.DisabledPath != "" {
		fields = append(fields, cliField{Label: "DisabledMarker", Value: status.DisabledPath})
	}
	return writeCLIFields(cmd.OutOrStdout(), fields...)
}

func formatCloudBool(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func formatCloudUnixNano(value int64) string {
	if value == 0 {
		return ""
	}
	return time.Unix(0, value).UTC().Format(time.RFC3339)
}

func formatCloudTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func cloudEnrollCommand(socket, logFile, configPath *string) *cobra.Command {
	var daemonName string
	command := &cobra.Command{
		Use:   "enroll [CODE]",
		Short: "Enroll this terminal pool DeviceIdentity into AnyTTY Cloud",
		Long: "Enroll this machine's terminal pool into AnyTTY Cloud.\n\n" +
			"If you have already signed in with `anytty cloud login`, run `anytty cloud enroll` with no arguments to issue an enrollment code automatically. " +
			"On headless servers without a logged-in account session, pass a one-time code created in the web console: `anytty cloud enroll <CODE>`.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			controller, err := cliCloudControllerEndpointFromEnvironment()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 45*time.Second)
				defer cancel()
			}
			var enrollCode string
			if len(args) == 1 {
				enrollCode = strings.TrimSpace(args[0])
			} else {
				session, _, acctErr := loadCurrentCloudAccount(ctx)
				if acctErr != nil {
					return fmt.Errorf("no enrollment code provided and not signed in (%w); run `anytty cloud login` first or pass `anytty cloud enroll <CODE>`", acctErr)
				}
				if existing, loadErr := cloud.LoadRecord(v3CloudEnrollmentRecordPath()); loadErr == nil && strings.TrimSpace(existing.AccountID) == strings.TrimSpace(session.Profile.AccountID) {
					fmt.Fprintf(cmd.OutOrStdout(), "Cloud enrollment: this device is already enrolled in this AnyTTY Cloud account (pool=%s).\n", existing.DaemonID)
					if disabled, disErr := accessruntime.CloudDisabled(v3CloudDisabledPath()); disErr == nil && !disabled {
						if status, ctrlErr := runCloudControlWhenRunning(cmd, socket, logFile, configPath, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
							return application.RemoteCloudEnable(ctx, &apipb.RemoteCloudEnableCommand{})
						}); ctrlErr == nil && status.Ready {
							fmt.Fprintf(cmd.OutOrStdout(), "Cloud enrollment: connected to %s (%s) at %s.\n", status.EdgeName, status.EdgeRegion, status.PublicEndpoint)
						}
					}
					return nil
				}
				client, clientErr := account.NewClient(session.ControllerOrigin)
				if clientErr != nil {
					return clientErr
				}
				name := strings.TrimSpace(daemonName)
				if name == "" {
					name, _ = os.Hostname()
				}
				if strings.TrimSpace(name) == "" {
					name = "AnyTTY Host"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Cloud enrollment: creating enrollment code for %q using signed-in account %s...\n", name, cloudAccountLabel(session))
				issued, issueErr := client.CreateMyDaemonEnrollment(ctx, session.AccessToken, name)
				if issueErr != nil {
					return fmt.Errorf("create Cloud enrollment code: %w", issueErr)
				}
				enrollCode = strings.TrimSpace(issued.GetEnrollmentCode())
			}
			record, err := cloud.EnrollLocalWithProgress(ctx, controller.address, controller.serverName, enrollCode, v3RemoteIdentityDir(), v3CloudEnrollmentRecordPath(), func(progress cloud.EnrollmentProgress) {
				writeCloudEnrollmentProgress(cmd.OutOrStdout(), progress)
			})
			if err != nil {
				if failure := cloudclient.EntitlementFailure(err); failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_SUBSCRIPTION_INACTIVE {
					return fmt.Errorf("AnyTTY Cloud subscription is inactive; ask the account owner to manage it at %s/subscription", defaultCloudConsoleOrigin)
				}
				if status.Code(err) == codes.ResourceExhausted && strings.Contains(status.Convert(err).Message(), "cloud_daemon_limit_exhausted") {
					return fmt.Errorf("Cloud pool limit reached; upgrade the plan or permanently delete an unused pool at %s/devices", defaultCloudConsoleOrigin)
				}
				if status.Code(err) == codes.FailedPrecondition && strings.Contains(status.Convert(err).Message(), "DeviceIdentity conflicts") {
					return fmt.Errorf("this device identity is already registered in AnyTTY Cloud; check `anytty cloud status` or delete the old device entry at %s/devices before re-enrolling", defaultCloudConsoleOrigin)
				}
				return fmt.Errorf("enroll pool in AnyTTY Cloud: %w", err)
			}
			if disabled, err := accessruntime.CloudDisabled(v3CloudDisabledPath()); err != nil {
				return fmt.Errorf("Cloud enrollment was saved, but its runtime state could not be read: %w", err)
			} else if !disabled {
				fmt.Fprintln(cmd.OutOrStdout(), "Cloud enrollment: starting the local pool runtime...")
				status, err := runCloudControlWhenRunning(cmd, socket, logFile, configPath, func(ctx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
					return application.RemoteCloudEnable(ctx, &apipb.RemoteCloudEnableCommand{})
				})
				if err != nil {
					return fmt.Errorf("Cloud enrollment was saved, but the running pool could not reload it: %w", err)
				}
				if status.Ready {
					fmt.Fprintf(cmd.OutOrStdout(), "Cloud enrollment: connected to %s (%s) at %s.\n", status.EdgeName, status.EdgeRegion, status.PublicEndpoint)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "Cloud enrollment: runtime state is %s; it will connect when the pool is running.\n", status.State)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Cloud enrollment complete: pool=%s account=%s\n", record.DaemonID, record.AccountID)
			if record.DaemonLimit > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Registered terminal pools: %d / %d. Manage the plan at %s/devices\n", record.DaemonCount, record.DaemonLimit, defaultCloudConsoleOrigin)
			}
			return nil
		},
	}
	command.Flags().StringVar(&daemonName, "name", "", "display name for this device when enrolling via signed-in account (defaults to local hostname)")
	return command
}

func writeCloudEnrollmentProgress(writer io.Writer, progress cloud.EnrollmentProgress) {
	switch progress.Stage {
	case cloud.EnrollmentProgressDiscovering:
		fmt.Fprintln(writer, "Cloud enrollment: requesting eligible Edge candidates...")
	case cloud.EnrollmentProgressCandidates:
		fmt.Fprintf(writer, "Cloud enrollment: Controller returned %d eligible Edge candidates:\n", len(progress.Candidates))
		for _, candidate := range progress.Candidates {
			locator := candidate.GetLocator()
			fmt.Fprintf(writer, "  - %s (%s) %s\n", locator.GetName(), locator.GetRegion(), locator.GetPublicEndpoint())
		}
	case cloud.EnrollmentProgressMeasuring:
		fmt.Fprintf(writer, "Cloud enrollment: measuring %d Edge candidates with 3 health checks each...\n", len(progress.Candidates))
	case cloud.EnrollmentProgressMeasured:
		fmt.Fprintln(writer, "Cloud enrollment: local measurements:")
		measurements := make(map[string]*cloudv1.DaemonEdgeMeasurement, len(progress.Measurements))
		for _, measurement := range progress.Measurements {
			measurements[measurement.GetEdgeId()] = measurement
		}
		for _, candidate := range progress.Candidates {
			locator := candidate.GetLocator()
			measurement := measurements[locator.GetEdgeId()]
			state := "unreachable"
			if measurement.GetReachable() {
				state = "reachable"
			}
			fmt.Fprintf(writer, "  - %s (%s): %s, latency=%d ms, failures=%.0f%%, samples=%d\n", locator.GetName(), locator.GetRegion(), state, measurement.GetConnectLatencyMs(), measurement.GetConnectionFailureRate()*100, measurement.GetSampleCount())
		}
	case cloud.EnrollmentProgressSelecting:
		fmt.Fprintln(writer, "Cloud enrollment: submitting measurements for Controller filtering and scoring...")
	case cloud.EnrollmentProgressSelected:
		fmt.Fprintln(writer, "Cloud enrollment: Controller ranking:")
		for index, candidate := range progress.Selection.GetCandidates() {
			locator, measurement := candidate.GetLocator(), candidate.GetMeasurement()
			latency := "unmeasured"
			if measurement != nil {
				latency = fmt.Sprintf("%d ms, failures=%.0f%%", measurement.GetConnectLatencyMs(), measurement.GetConnectionFailureRate()*100)
			}
			fmt.Fprintf(writer, "  %d. %s (%s): score=%.1f, %s, status=%s\n", index+1, locator.GetName(), locator.GetRegion(), candidate.GetScore(), latency, candidate.GetStatus())
		}
		selected := progress.SelectedEdge
		fmt.Fprintf(writer, "Cloud enrollment: selected %s (%s) at %s.\n", selected.GetName(), selected.GetRegion(), selected.GetPublicEndpoint())
	}
}
