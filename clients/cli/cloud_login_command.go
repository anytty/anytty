package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	accesscontract "github.com/anytty/anytty/access/contract"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/spf13/cobra"
)

const defaultCloudAccountOrigin = "https://cloud.anytty.com"

func cloudLoginCommand() *cobra.Command {
	var noBrowser bool
	var deviceName string
	command := &cobra.Command{
		Use:   "login",
		Short: "Optionally sign in to AnyTTY Cloud from this CLI/TUI via browser Device Code",
		Long: "Sign-in is completely optional (Local-First; no startup login gate). Local, SSH, Direct, QR/MXP2 pairing, and assist codes all work without an account, and the mobile app does not require login.\n\n" +
			"Use `anytty cloud login` on a personal CLI/TUI control machine to view enrolled Cloud devices and quotas. On headless servers or hosts that only need Cloud reachability, use `anytty cloud enroll` instead of storing an account session.\n\n" +
			"This command prints a short confirmation code and a browser URL. Approve it in any signed-in browser; the terminal never asks for or stores your account password.\n\n" +
			"Set ANYTTY_CLOUD_ORIGIN to use a non-production Controller web origin.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			origin := cloudAccountOrigin()
			if deviceName == "" {
				deviceName, _ = os.Hostname()
			}
			if strings.TrimSpace(deviceName) == "" {
				deviceName = "AnyTTY CLI"
			}
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 12*time.Minute)
				defer cancel()
			}
			opened := false
			session, err := account.LoginDevice(ctx, account.DeviceLoginOptions{
				ControllerOrigin: origin,
				DeviceName:       deviceName,
				ClientVersion:    "anytty-cli",
				OnPrompt: func(prompt account.DeviceLoginPrompt) error {
					fmt.Fprintf(cmd.OutOrStdout(), "Open this URL in a signed-in browser to approve this CLI/TUI session:\n  %s\n\n", prompt.VerificationURI)
					fmt.Fprintf(cmd.OutOrStdout(), "Confirmation code: %s\n", prompt.UserCode)
					fmt.Fprintf(cmd.OutOrStdout(), "Expires at: %s\n", prompt.ExpiresAt.Local().Format(time.RFC3339))
					if !noBrowser {
						if err := openBrowser(prompt.VerificationURI); err != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "Could not open a browser automatically: %v\n", err)
						} else {
							opened = true
						}
					}
					fmt.Fprintln(cmd.OutOrStdout(), "Waiting for browser approval...")
					return nil
				},
			})
			if err != nil {
				switch {
				case errors.Is(err, account.ErrDeviceLoginDenied):
					return errors.New("AnyTTY Cloud sign-in was denied in the browser")
				case errors.Is(err, account.ErrDeviceLoginExpired):
					return errors.New("AnyTTY Cloud confirmation code expired; run `anytty cloud login` again")
				default:
					return fmt.Errorf("Cloud login: %w", err)
				}
			}
			if err := account.SaveSession(v3CloudAccountSessionPath(), session); err != nil {
				return fmt.Errorf("save Cloud account session: %w", err)
			}
			if opened {
				fmt.Fprintln(cmd.OutOrStdout(), "Opened your browser for approval.")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Signed in to AnyTTY Cloud as %s.\n", cloudAccountLabel(session))
			fmt.Fprintln(cmd.OutOrStdout(), "Local, SSH, Direct, QR/MXP2 pairing, and assist codes remain available even if you sign out.")
			return nil
		},
	}
	command.Flags().BoolVar(&noBrowser, "no-browser", false, "print the approval URL without opening a browser")
	command.Flags().StringVar(&deviceName, "device-name", "", "label shown on the browser approval page (defaults to the local hostname)")
	return command
}

func cloudAccountCommand() *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{
		Use:   "account",
		Short: "Show the optional AnyTTY Cloud CLI/TUI account session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
			}
			session, current, err := loadCurrentCloudAccount(ctx)
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
					Origin  string          `json:"origin"`
					Profile account.Profile `json:"profile"`
				}{Origin: session.ControllerOrigin, Profile: session.Profile})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "AnyTTY Cloud: signed in (optional CLI/TUI session)\n")
			fmt.Fprintf(cmd.OutOrStdout(), "Account: %s\n", cloudAccountLabel(session))
			if current != nil && current.GetAccount() != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "Account ID: %s\n", current.GetAccount().GetAccountId())
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Origin: %s\n", session.ControllerOrigin)
			return nil
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func cloudLogoutCommand() *cobra.Command {
	var all bool
	command := &cobra.Command{
		Use:   "logout",
		Short: "Sign out of the optional AnyTTY Cloud account session on this device",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			session, err := account.LoadSession(v3CloudAccountSessionPath())
			if errors.Is(err, account.ErrSessionNotFound) {
				fmt.Fprintln(cmd.OutOrStdout(), "Not signed in to AnyTTY Cloud. Local, SSH, Direct, and assist-code features remain available.")
				return nil
			}
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
			}
			client, clientErr := account.NewClient(session.ControllerOrigin)
			if clientErr == nil {
				if session.AccessExpired(time.Now().UTC()) {
					if refreshed, refreshErr := account.RefreshSession(ctx, client, session, time.Now().UTC()); refreshErr == nil {
						session = refreshed
						_ = account.SaveSession(v3CloudAccountSessionPath(), session)
					}
				}
				if logoutErr := client.Logout(ctx, session.AccessToken, all); logoutErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "Cloud sign-out could not be confirmed remotely (local session will still be removed): %v\n", logoutErr)
				}
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "Cloud sign-out could not be confirmed remotely (local session will still be removed): %v\n", clientErr)
			}
			if err := account.DeleteSession(v3CloudAccountSessionPath()); err != nil {
				return fmt.Errorf("remove local Cloud account session: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Signed out of AnyTTY Cloud on this device. Local-first connections and enrolled daemons are unaffected.")
			return nil
		},
	}
	command.Flags().BoolVar(&all, "all", false, "revoke every Cloud account session across all signed-in browsers and CLI/TUI clients")
	return command
}

func loadCurrentCloudAccount(ctx context.Context) (account.Session, *cloudv1.GetCurrentAccountResponse, error) {
	session, err := account.LoadSession(v3CloudAccountSessionPath())
	if errors.Is(err, account.ErrSessionNotFound) {
		return account.Session{}, nil, fmt.Errorf("not signed in to AnyTTY Cloud; sign-in is optional, or run `anytty cloud login` to inspect your Cloud account and enrolled devices: %w", account.ErrSessionNotFound)
	}
	if err != nil {
		return account.Session{}, nil, err
	}
	client, err := account.NewClient(session.ControllerOrigin)
	if err != nil {
		return account.Session{}, nil, err
	}
	if session.AccessExpired(time.Now().UTC()) {
		refreshed, refreshErr := account.RefreshSession(ctx, client, session, time.Now().UTC())
		if refreshErr != nil {
			return account.Session{}, nil, fmt.Errorf("refresh Cloud account session: %w", refreshErr)
		}
		session = refreshed
		if err := account.SaveSession(v3CloudAccountSessionPath(), session); err != nil {
			return account.Session{}, nil, err
		}
	}
	current, currentErr := client.Current(ctx, session.AccessToken)
	if account.IsUnauthenticated(currentErr) {
		refreshed, refreshErr := account.RefreshSession(ctx, client, session, time.Now().UTC())
		if refreshErr != nil {
			return account.Session{}, nil, fmt.Errorf("Cloud account session is no longer valid; run `anytty cloud login` again: %w", refreshErr)
		}
		session = refreshed
		if err := account.SaveSession(v3CloudAccountSessionPath(), session); err != nil {
			return account.Session{}, nil, err
		}
		current, currentErr = client.Current(ctx, session.AccessToken)
	}
	if currentErr != nil {
		return account.Session{}, nil, currentErr
	}
	return session, current, nil
}

func cloudAccountLabel(session account.Session) string {
	if session.Profile.Email != "" {
		return session.Profile.Email
	}
	if session.Profile.DisplayName != "" {
		return session.Profile.DisplayName
	}
	return session.Profile.AccountID
}

func cloudAccountOrigin() string {
	if origin := strings.TrimSpace(os.Getenv("ANYTTY_CLOUD_ORIGIN")); origin != "" {
		return origin
	}
	return defaultCloudAccountOrigin
}

func openBrowser(url string) error {
	if strings.TrimSpace(url) == "" {
		return errors.New("browser URL is empty")
	}
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", url)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	return command.Start()
}

func cloudDevicesCommand() *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{
		Use:   "devices",
		Short: "List daemons enrolled in your optional AnyTTY Cloud account",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
			}
			session, _, err := loadCurrentCloudAccount(ctx)
			if err != nil {
				return err
			}
			client, err := account.NewClient(session.ControllerOrigin)
			if err != nil {
				return err
			}
			response, err := client.ListDaemons(ctx, session.AccessToken)
			if account.IsUnauthenticated(err) {
				refreshed, refreshErr := account.RefreshSession(ctx, client, session, time.Now().UTC())
				if refreshErr != nil {
					return fmt.Errorf("refresh Cloud account session: %w", refreshErr)
				}
				session = refreshed
				if saveErr := account.SaveSession(v3CloudAccountSessionPath(), session); saveErr != nil {
					return saveErr
				}
				response, err = client.ListDaemons(ctx, session.AccessToken)
			}
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(response.GetDaemons())
			}
			rows := make([][]string, 0, len(response.GetDaemons()))
			for _, managed := range response.GetDaemons() {
				daemon := managed.GetDaemon()
				state := daemon.GetState().String()
				if runtime := managed.GetRuntime(); runtime != nil && runtime.GetOnline() {
					state = "online"
				}
				rows = append(rows, []string{daemon.GetDaemonId(), daemon.GetDisplayName(), daemon.GetDeviceId(), state})
			}
			return writeCLITable(cmd.OutOrStdout(), []string{"DAEMON", "NAME", "DEVICE", "STATE"}, rows)
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

type cloudUsageView struct {
	Account           string                         `json:"account,omitempty"`
	CloudRouteState   accesscontract.CloudRouteState `json:"cloud_route_state"`
	CloudRouteDetail  string                         `json:"cloud_route_detail,omitempty"`
	LocalFallbackNote string                         `json:"local_fallback_note,omitempty"`
	Subscription      string                         `json:"subscription,omitempty"`
	Plan              string                         `json:"plan,omitempty"`
	Entitlement       string                         `json:"entitlement,omitempty"`
	ManagedP2P        bool                           `json:"managed_p2p_enabled"`
	RelayEnabled      bool                           `json:"relay_enabled"`
	RelayConcurrency  uint32                         `json:"relay_max_concurrency"`
	RelayQuotaBytes   uint64                         `json:"relay_quota_bytes"`
	RelayUsedBytes    uint64                         `json:"relay_used_bytes"`
	RelayRemaining    uint64                         `json:"relay_remaining_bytes"`
	PeriodStart       string                         `json:"period_start,omitempty"`
	PeriodEnd         string                         `json:"period_end,omitempty"`
	EffectiveUntil    string                         `json:"effective_until,omitempty"`
}

func cloudUsageCommand() *cobra.Command {
	var jsonOutput bool
	command := &cobra.Command{
		Use:   "usage",
		Short: "Show Cloud subscription, route state and Relay quota for the optional account",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
			}
			view, err := loadCloudUsage(ctx)
			if err != nil {
				view = cloudUsageViewForError(err)
				// Usage is an observation surface. A missing session, an
				// unreachable Controller, or an unknown entitlement state is
				// reported in-band instead of blocking local-first work. A
				// missing optional session is a normal state, so it stays out
				// of stderr.
				if !errors.Is(err, account.ErrSessionNotFound) {
					fmt.Fprintf(cmd.ErrOrStderr(), "Cloud usage is unavailable: %v\n", err)
				}
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(view)
			}
			return writeCloudUsage(cmd, view)
		},
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "print machine-readable JSON")
	return command
}

func loadCloudUsage(ctx context.Context) (cloudUsageView, error) {
	session, _, err := loadCurrentCloudAccount(ctx)
	if err != nil {
		return cloudUsageView{}, err
	}
	client, err := account.NewClient(session.ControllerOrigin)
	if err != nil {
		return cloudUsageView{}, err
	}
	response, err := client.GetCommerce(ctx, session.AccessToken)
	if account.IsUnauthenticated(err) {
		refreshed, refreshErr := account.RefreshSession(ctx, client, session, time.Now().UTC())
		if refreshErr != nil {
			return cloudUsageView{}, fmt.Errorf("refresh Cloud account session: %w", refreshErr)
		}
		session = refreshed
		if saveErr := account.SaveSession(v3CloudAccountSessionPath(), session); saveErr != nil {
			return cloudUsageView{}, saveErr
		}
		response, err = client.GetCommerce(ctx, session.AccessToken)
	}
	if err != nil {
		return cloudUsageView{}, err
	}
	return cloudUsageViewFromCommerce(cloudAccountLabel(session), response), nil
}

func cloudUsageViewFromCommerce(accountLabel string, response *cloudv1.GetAccountCommerceResponse) cloudUsageView {
	if response == nil {
		return cloudUsageViewForError(errors.New("Controller returned no Cloud commerce response"))
	}
	subscription, entitlement, usage := response.GetSubscription(), response.GetEntitlement(), response.GetUsage()
	capability := entitlement.GetCapability()
	view := cloudUsageView{
		Account:          accountLabel,
		Subscription:     subscription.GetState().String(),
		Plan:             subscription.GetPlanName(),
		Entitlement:      entitlement.GetState().String(),
		ManagedP2P:       capability.GetManagedP2PEnabled(),
		RelayEnabled:     capability.GetRelayEnabled(),
		RelayConcurrency: capability.GetRelayMaxConcurrency(),
		RelayUsedBytes:   entitlement.GetRelayUsedBytes(),
		RelayRemaining:   entitlement.GetRelayRemainingBytes(),
		RelayQuotaBytes:  capability.GetRelayMaxBytesPerPeriod(),
	}
	if usage != nil {
		view.PeriodStart = formatCloudTime(usage.GetPeriodStart().AsTime())
		view.PeriodEnd = formatCloudTime(usage.GetPeriodEnd().AsTime())
		if usage.GetQuotaBytes() > 0 {
			view.RelayQuotaBytes = usage.GetQuotaBytes()
		}
		if usage.GetRemainingBytes() > 0 || usage.GetQuotaBytes() > 0 {
			view.RelayRemaining = usage.GetRemainingBytes()
		}
		if usage.GetRelayTotalBytes() > 0 {
			view.RelayUsedBytes = usage.GetRelayTotalBytes()
		}
	}
	if until := entitlement.GetEffectiveUntil(); until != nil {
		view.EffectiveUntil = formatCloudTime(until.AsTime())
	}
	view.CloudRouteState = accesscontract.CloudRouteStateForEntitlement(accesscontract.CloudEntitlementProjection{
		SubscriptionState:   subscription.GetState().String(),
		EntitlementState:    entitlement.GetState().String(),
		ManagedP2PEnabled:   view.ManagedP2P,
		RelayEnabled:        view.RelayEnabled,
		RelayQuotaBytes:     view.RelayQuotaBytes,
		RelayRemainingBytes: view.RelayRemaining,
	})
	view.CloudRouteDetail = cloudUsageRouteDetail(view)
	view.LocalFallbackNote = cloudLocalFallbackNote
	return view
}

func cloudUsageViewForError(err error) cloudUsageView {
	state := accesscontract.CloudRouteDegraded
	detail := "AnyTTY Cloud usage could not be read; retry later."
	if errors.Is(err, account.ErrSessionNotFound) {
		state = accesscontract.CloudRouteUnauthenticated
		detail = "Not signed in to AnyTTY Cloud; sign-in is optional."
	} else if err != nil {
		detail = err.Error()
	}
	return cloudUsageView{
		CloudRouteState:   state,
		CloudRouteDetail:  detail,
		LocalFallbackNote: cloudLocalFallbackNote,
	}
}

func cloudUsageRouteDetail(view cloudUsageView) string {
	switch view.CloudRouteState {
	case accesscontract.CloudRouteQuotaLimited:
		return fmt.Sprintf("Cloud Relay quota is exhausted for the current period (quota %s, remaining %s).", formatCloudBytes(view.RelayQuotaBytes), formatCloudBytes(view.RelayRemaining))
	case accesscontract.CloudRouteSubscriptionInactive:
		return "AnyTTY Cloud subscription is inactive; renew it to use Cloud routes."
	case accesscontract.CloudRouteUnauthenticated:
		return "Not signed in to AnyTTY Cloud; sign-in is optional."
	case accesscontract.CloudRouteEntitlementDenied:
		return "The current plan does not include AnyTTY Cloud access."
	case accesscontract.CloudRouteDegraded:
		return "AnyTTY Cloud entitlement state is unavailable or unknown; retry later."
	default:
		return "AnyTTY Cloud route is available."
	}
}

func writeCloudUsage(cmd *cobra.Command, view cloudUsageView) error {
	fields := make([]cliField, 0, 14)
	if view.Account != "" {
		fields = append(fields, cliField{Label: "Account", Value: view.Account})
	} else if view.CloudRouteState == accesscontract.CloudRouteUnauthenticated {
		fields = append(fields, cliField{Label: "Account", Value: "not signed in"})
	}
	fields = append(fields,
		cliField{Label: "Cloud route", Value: string(view.CloudRouteState)},
		cliField{Label: "Detail", Value: view.CloudRouteDetail},
	)
	if view.Subscription != "" {
		fields = append(fields, cliField{Label: "Subscription", Value: view.Subscription})
	}
	if view.Plan != "" {
		fields = append(fields, cliField{Label: "Plan", Value: view.Plan})
	}
	if view.Entitlement != "" {
		fields = append(fields, cliField{Label: "Entitlement", Value: view.Entitlement})
	}
	if view.CloudRouteState != accesscontract.CloudRouteUnauthenticated {
		fields = append(fields,
			cliField{Label: "P2P", Value: formatCloudBool(view.ManagedP2P)},
			cliField{Label: "Relay", Value: formatCloudBool(view.RelayEnabled)},
			cliField{Label: "Relay concurrency", Value: fmt.Sprintf("%d", view.RelayConcurrency)},
			cliField{Label: "Relay quota", Value: formatCloudBytes(view.RelayQuotaBytes)},
			cliField{Label: "Relay used", Value: formatCloudBytes(view.RelayUsedBytes)},
			cliField{Label: "Relay remaining", Value: formatCloudBytes(view.RelayRemaining)},
		)
	}
	if view.PeriodStart != "" || view.PeriodEnd != "" {
		fields = append(fields, cliField{Label: "Period", Value: view.PeriodStart + " - " + view.PeriodEnd})
	}
	if view.EffectiveUntil != "" {
		fields = append(fields, cliField{Label: "Effective until", Value: view.EffectiveUntil})
	}
	if view.LocalFallbackNote != "" {
		fields = append(fields, cliField{Label: "Fallback", Value: view.LocalFallbackNote})
	}
	return writeCLIFields(cmd.OutOrStdout(), fields...)
}

func formatCloudBytes(value uint64) string {
	const (
		kib = 1 << 10
		mib = 1 << 20
		gib = 1 << 30
	)
	switch {
	case value >= gib:
		return fmt.Sprintf("%.1f GiB", float64(value)/gib)
	case value >= mib:
		return fmt.Sprintf("%.1f MiB", float64(value)/mib)
	case value >= kib:
		return fmt.Sprintf("%.1f KiB", float64(value)/kib)
	default:
		return fmt.Sprintf("%d B", value)
	}
}
