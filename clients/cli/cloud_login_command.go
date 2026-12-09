package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/anytty/anytty/access/account"
	accountpairing "github.com/anytty/anytty/access/account/pairing"
	cloud "github.com/anytty/anytty/access/cloud"
	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/access/localstate"
	accessruntime "github.com/anytty/anytty/access/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	qrcode "github.com/skip2/go-qrcode"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const defaultCloudAccountOrigin = "https://cloud.anytty.com"

const (
	cloudLoginAutoEnrollTimeout = 20 * time.Second
	cloudLoginPreSyncTimeout    = 8 * time.Second
)

var (
	cloudLoginEnrollLocal      = cloud.EnrollLocalWithProgress
	cloudLoginSyncDevices      = accountpairing.SyncAccountDevices
	cloudLoginControlPool      = runCloudControlWhenRunning
	cloudLoginRevokeHostGrants = revokeLocalAccountAttestedGrants
)

func cloudLoginCommand() *cobra.Command {
	return cloudLoginCommandWithRuntime(nil, nil, nil)
}

func cloudLoginCommandWithRuntime(socket, logFile, configPath *string) *cobra.Command {
	var noBrowser bool
	var noQR bool
	var clientOnly bool
	var deviceName string
	command := &cobra.Command{
		Use:   "login",
		Short: "Optionally sign in to AnyTTY Cloud from this CLI/TUI via Device Code",
		Long: "Sign-in is completely optional (Local-First; no startup login gate). Local, SSH, Direct, QR/MXP2 pairing, and assist codes all work without an account, and the mobile app does not require login.\n\n" +
			"By default, `anytty cloud login` signs in, automatically enrolls this machine if not yet enrolled, and pre-syncs offline credentials for other online devices in your account. Pass `--client-only` (or set ANYTTY_CLOUD_CLIENT_ONLY=1) to sign in as a controller/client only without enrolling this machine as a remotely accessible host. On headless servers without a browser session, use `anytty cloud enroll <CODE>`.\n\n" +
			"This command prints a short confirmation code, a verification URL, and (in interactive terminals) a scannable QR code. Approve it by scanning with the signed-in AnyTTY mobile app or opening the URL in any signed-in browser; the terminal never asks for or stores your account password.\n\n" +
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
			previousSession, prevErr := account.LoadSession(v3CloudAccountSessionPath())
			opened := false
			session, err := account.LoginDevice(ctx, account.DeviceLoginOptions{
				ControllerOrigin: origin,
				DeviceName:       deviceName,
				ClientVersion:    "anytty-cli",
				OnPrompt: func(prompt account.DeviceLoginPrompt) error {
					if !noQR && writeCloudLoginQRIfFits(cmd.OutOrStdout(), prompt.VerificationURI) {
						fmt.Fprintf(cmd.OutOrStdout(), "Or open this URL in a signed-in browser:\n  %s\n\n", prompt.VerificationURI)
					} else {
						fmt.Fprintf(cmd.OutOrStdout(), "Scan with the signed-in AnyTTY mobile app or open this URL in a signed-in browser:\n  %s\n\n", prompt.VerificationURI)
					}
					fmt.Fprintf(cmd.OutOrStdout(), "Confirmation code: %s\n", prompt.UserCode)
					fmt.Fprintf(cmd.OutOrStdout(), "Expires at: %s\n", prompt.ExpiresAt.Local().Format(time.RFC3339))
					if !noBrowser {
						if err := openBrowser(prompt.VerificationURI); err != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "Could not open a browser automatically: %v\n", err)
						} else {
							opened = true
						}
					}
					fmt.Fprintln(cmd.OutOrStdout(), "Waiting for approval from the AnyTTY mobile app or browser...")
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

			// Account-switch / malformed-session isolation: purge previous account's
			// synced routes and account credentials before saving the new session so
			// Account B never inherits Account A's keys.
			prevAccountID := strings.TrimSpace(previousSession.Profile.AccountID)
			newAccountID := strings.TrimSpace(session.Profile.AccountID)
			if errors.Is(prevErr, account.ErrSessionMalformed) || (prevErr == nil && prevAccountID != "" && prevAccountID != newAccountID) {
				cleanupReport, cleanupErr := accountpairing.CleanupAccountState(ctx, accountpairing.CleanupOptions{
					Credentials: accountpairing.NewCredentialStore(v3RemoteCredentialDir()),
				})
				if cleanupErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not fully clear previous account synced routes: %v\n", cleanupErr)
				} else if cleanupReport.RemovedRoutes > 0 || len(cleanupReport.RemovedCredentials) > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "Switched AnyTTY Cloud account: cleared %d synced route(s) from the previous account.\n", cleanupReport.RemovedRoutes)
				}
			}

			if err := account.SaveSession(v3CloudAccountSessionPath(), session); err != nil {
				return fmt.Errorf("save Cloud account session: %w", err)
			}
			if opened {
				fmt.Fprintln(cmd.OutOrStdout(), "Opened your browser for approval.")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Signed in to AnyTTY Cloud as %s.\n", cloudAccountLabel(session))

			effectiveClientOnly := clientOnly || isTruthyCloudEnv("ANYTTY_CLOUD_CLIENT_ONLY")
			localDaemonID := ""
			if !effectiveClientOnly {
				localDaemonID = autoEnrollAfterLogin(ctx, cmd, session, deviceName, socket, logFile, configPath)
			} else if existing, loadErr := cloud.LoadRecord(v3CloudEnrollmentRecordPath()); loadErr == nil && strings.TrimSpace(existing.AccountID) == newAccountID {
				localDaemonID = strings.TrimSpace(existing.DaemonID)
			}

			preSyncAfterLogin(ctx, cmd, session, localDaemonID)

			fmt.Fprintln(cmd.OutOrStdout(), "Local, SSH, Direct, QR/MXP2 pairing, and assist codes remain available even if you sign out.")
			return nil
		},
	}
	command.Flags().BoolVar(&noBrowser, "no-browser", false, "print the approval URL without opening a browser")
	command.Flags().BoolVar(&noQR, "no-qr", false, "print the approval URL and code without rendering a terminal QR code")
	command.Flags().BoolVar(&clientOnly, "client-only", false, "sign in as a controller/client only without enrolling this machine as a remotely accessible host")
	command.Flags().StringVar(&deviceName, "device-name", "", "label shown on the approval page (defaults to the local hostname)")
	return command
}

// renderCloudLoginQR encodes a Device Code verification URI into a compact
// ANSI half-block square QR code with a crisp 1-module quiet zone so standard
// 80x24 terminals can display it without wrapping.
func renderCloudLoginQR(uri string) (rendered string, modules int, terminalRows int, err error) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return "", 0, 0, errors.New("verification URI is empty")
	}
	code, err := qrcode.New(uri, qrcode.Low)
	if err != nil {
		return "", 0, 0, fmt.Errorf("encode cloud login QR: %w", err)
	}
	code.DisableBorder = true
	rawBitmap := code.Bitmap()
	if len(rawBitmap) == 0 {
		return "", 0, 0, errors.New("encode cloud login QR: empty bitmap")
	}
	rawSize := len(rawBitmap)
	for _, row := range rawBitmap {
		if len(row) != rawSize {
			return "", 0, 0, errors.New("encode cloud login QR: non-square bitmap")
		}
	}
	// Pad with a 1-module white quiet zone around all four edges.
	const quietZone = 1
	modules = rawSize + 2*quietZone
	moduleAt := func(row, col int) bool {
		if row < quietZone || col < quietZone || row >= rawSize+quietZone || col >= rawSize+quietZone {
			return false
		}
		return rawBitmap[row-quietZone][col-quietZone]
	}
	var out strings.Builder
	for row := 0; row < modules; row += 2 {
		for column := 0; column < modules; column++ {
			top := moduleAt(row, column)
			bottom := false
			if row+1 < modules {
				bottom = moduleAt(row+1, column)
			}
			switch {
			case top && bottom:
				out.WriteString("\x1b[40m ")
			case !top && !bottom:
				out.WriteString("\x1b[47m ")
			case top:
				out.WriteString("\x1b[30;47m▀")
			default:
				out.WriteString("\x1b[30;47m▄")
			}
		}
		out.WriteString("\x1b[0m\n")
	}
	return out.String(), modules, (modules + 1) / 2, nil
}

// writeCloudLoginQRIfFits renders the Device Code verification QR to interactive
// terminals with enough columns/rows, falling back gracefully to text-only on
// non-TTY outputs or small terminals.
func writeCloudLoginQRIfFits(output io.Writer, uri string) bool {
	if !v3PairOutputIsTerminal(output) {
		return false
	}
	rendered, width, rows, err := renderCloudLoginQR(uri)
	if err != nil {
		return false
	}
	const promptOverheadRows = 6
	if columns, termRows, ok := v3PairTerminalSize(output); ok && (columns < width || termRows < rows+promptOverheadRows) {
		return false
	}
	if _, err := io.WriteString(output, "Scan this QR code with the signed-in AnyTTY mobile app:\n"); err != nil {
		return false
	}
	if _, err := io.WriteString(output, rendered); err != nil {
		return false
	}
	_, err = io.WriteString(output, "\n")
	return err == nil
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
	return cloudLogoutCommandWithRuntime(nil, nil, nil)
}

func cloudLogoutCommandWithRuntime(socket, logFile, configPath *string) *cobra.Command {
	var all bool
	var unenroll bool
	command := &cobra.Command{
		Use:   "logout",
		Short: "Sign out of the optional AnyTTY Cloud account session on this device",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if _, ok := ctx.Deadline(); !ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
			}
			session, err := account.LoadSession(v3CloudAccountSessionPath())
			missingSession := errors.Is(err, account.ErrSessionNotFound)
			malformedSession := errors.Is(err, account.ErrSessionMalformed)
			if err != nil && !missingSession && !malformedSession {
				return err
			}
			if err == nil {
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
			}

			// Run idempotent account cleanup BEFORE removing the session file
			// (and even when the session file is missing or malformed) so a
			// partial failure can always be retried safely.
			cleanupReport, cleanupErr := accountpairing.CleanupAccountState(ctx, accountpairing.CleanupOptions{
				Credentials: accountpairing.NewCredentialStore(v3RemoteCredentialDir()),
			})
			if cleanupErr != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not clean up all synced Cloud routes: %v\n", cleanupErr)
			} else if cleanupReport.RemovedRoutes > 0 || len(cleanupReport.RemovedCredentials) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed %d synced Cloud route(s) (local, LAN, SSH, and offline-paired routes are unaffected).\n", cleanupReport.RemovedRoutes)
			}

			if !missingSession {
				if err := account.DeleteSession(v3CloudAccountSessionPath()); err != nil {
					return fmt.Errorf("remove local Cloud account session: %w", err)
				}
			}

			if unenroll {
				// Fail closed: revoke account-issued grants first; never delete
				// cloud_enrollment.json if revocation fails.
				revoked, revokeErr := cloudLoginRevokeHostGrants(ctx, socket, logFile)
				if revokeErr != nil {
					return fmt.Errorf("revoke local account-issued host grants before unenroll (enrollment kept): %w", revokeErr)
				}
				if revoked > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "Revoked %d account-issued host grant(s) (manual/QR/assist grants are unaffected).\n", revoked)
				}
				wasDisabled, _ := accessruntime.CloudDisabled(v3CloudDisabledPath())
				if err := cloud.DeleteRecord(v3CloudEnrollmentRecordPath()); err != nil {
					return fmt.Errorf("remove local Cloud enrollment record: %w", err)
				}
				// Stop live in-memory cloud.Runtime immediately if the local pool is running.
				if stopErr := stopLivePoolCloudRuntime(cmd, socket, logFile, configPath); stopErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "Warning: removed enrollment record, but could not notify running pool to stop Cloud runtime: %v\n", stopErr)
				}
				if !wasDisabled {
					_ = accessruntime.RemoveCloudDisabled()
				}
				fmt.Fprintln(cmd.OutOrStdout(), "Removed local Cloud host enrollment on this device.")
			}

			if missingSession && !unenroll {
				fmt.Fprintln(cmd.OutOrStdout(), "Not signed in to AnyTTY Cloud. Local, SSH, Direct, and assist-code features remain available.")
				return nil
			}
			if unenroll {
				fmt.Fprintln(cmd.OutOrStdout(), "Signed out of AnyTTY Cloud on this device. Local-first connections remain unaffected.")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "Signed out of AnyTTY Cloud on this device. Local-first connections and enrolled daemons are unaffected.")
			}
			return nil
		},
	}
	command.Flags().BoolVar(&all, "all", false, "revoke every Cloud account session across all signed-in browsers and CLI/TUI clients")
	command.Flags().BoolVar(&unenroll, "unenroll", false, "also remove this machine's local Cloud host enrollment and revoke account-issued grants")
	return command
}

func autoEnrollAfterLogin(ctx context.Context, cmd *cobra.Command, session account.Session, deviceName string, socket, logFile, configPath *string) string {
	recordPath := v3CloudEnrollmentRecordPath()
	accountID := strings.TrimSpace(session.Profile.AccountID)
	wasDisabled, _ := accessruntime.CloudDisabled(v3CloudDisabledPath())
	switchedAccount := false
	existing, loadErr := cloud.LoadRecord(recordPath)
	if loadErr == nil {
		if strings.TrimSpace(existing.AccountID) == accountID {
			fmt.Fprintf(cmd.OutOrStdout(), "This device is already enrolled in this AnyTTY Cloud account (pool=%s).\n", existing.DaemonID)
			return strings.TrimSpace(existing.DaemonID)
		}
		switchedAccount = true
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: this machine was enrolled in another AnyTTY Cloud account (%s); switching host enrollment to %s...\n", existing.AccountID, accountID)
		// Fail closed: revoke previous account's host grants before removing enrollment.
		if _, revokeErr := cloudLoginRevokeHostGrants(ctx, socket, logFile); revokeErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not revoke previous account's host grants (%v); keeping existing enrollment unchanged. Signed in in client-only mode; run `anytty cloud enroll` after resolving.\n", revokeErr)
			return ""
		}
		if delErr := cloud.DeleteRecord(recordPath); delErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not remove previous account enrollment (%v). Signed in in client-only mode; run `anytty cloud enroll` later.\n", delErr)
			return ""
		}
		// Immediately stop any live in-memory cloud.Runtime for the previous account.
		wasDisabled, _ := accessruntime.CloudDisabled(v3CloudDisabledPath())
		if stopErr := stopLivePoolCloudRuntime(cmd, socket, logFile, configPath); stopErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not stop previous account's live Cloud runtime: %v\n", stopErr)
		}
		if !wasDisabled {
			_ = accessruntime.RemoveCloudDisabled()
		}
	} else if !errors.Is(loadErr, os.ErrNotExist) {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not inspect existing Cloud enrollment (%v). Signed in in client-only mode; run `anytty cloud enroll` later.\n", loadErr)
		return ""
	}

	enrollCtx, cancel := context.WithTimeout(ctx, cloudLoginAutoEnrollTimeout)
	defer cancel()

	controller, err := cliCloudControllerEndpointFromEnvironment()
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: automatic host enrollment skipped (%v). Signed in in client-only mode; run `anytty cloud enroll` later.\n", err)
		return ""
	}
	accountClient, err := account.NewClient(session.ControllerOrigin)
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: automatic host enrollment failed (%v). Signed in in client-only mode; run `anytty cloud enroll` later.\n", err)
		return ""
	}
	issued, err := accountClient.CreateMyDaemonEnrollment(enrollCtx, session.AccessToken, deviceName)
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: automatic host enrollment failed (%s). Signed in in client-only mode; run `anytty cloud enroll` later.\n", describeAutoEnrollError(err))
		return ""
	}
	enrollCode := strings.TrimSpace(issued.GetEnrollmentCode())
	record, err := cloudLoginEnrollLocal(enrollCtx, controller.address, controller.serverName, enrollCode, v3RemoteIdentityDir(), recordPath, nil)
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: automatic host enrollment failed (%s). Signed in in client-only mode; run `anytty cloud enroll` later.\n", describeAutoEnrollError(err))
		return ""
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Enrolled this device in AnyTTY Cloud (pool=%s).\n", record.DaemonID)

	// Re-enable/reload the running pool runtime ONLY after the new enrollment succeeded.
	if !wasDisabled {
		if switchedAccount {
			_ = accessruntime.RemoveCloudDisabled()
		}
		sock, logf, cfg := derefStringPtr(socket), derefStringPtr(logFile), derefStringPtr(configPath)
		if _, reloadErr := cloudLoginControlPool(cmd, &sock, &logf, &cfg, func(reloadCtx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
			return application.RemoteCloudEnable(reloadCtx, &apipb.RemoteCloudEnableCommand{})
		}); reloadErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: Cloud enrollment was saved, but the running pool could not reload it yet: %v\n", reloadErr)
		}
	}
	return strings.TrimSpace(record.DaemonID)
}

func stopLivePoolCloudRuntime(cmd *cobra.Command, socket, logFile, configPath *string) error {
	sock, logf, cfg := derefStringPtr(socket), derefStringPtr(logFile), derefStringPtr(configPath)
	_, err := cloudLoginControlPool(cmd, &sock, &logf, &cfg, func(disableCtx context.Context, application localApplicationSession) (*apipb.RemoteCloudStatusResult, error) {
		return application.RemoteCloudDisable(disableCtx, &apipb.RemoteCloudDisableCommand{})
	})
	return err
}

func preSyncAfterLogin(ctx context.Context, cmd *cobra.Command, session account.Session, localDaemonID string) {
	syncCtx, cancel := context.WithTimeout(ctx, cloudLoginPreSyncTimeout)
	defer cancel()

	report, err := accountpairing.SyncFromSession(syncCtx, accountpairing.SessionSyncOptions{
		Session:         session,
		SessionPath:     v3CloudAccountSessionPath(),
		LocalDaemonID:   localDaemonID,
		Product:         cloudv1.ClientProduct_CLIENT_PRODUCT_CLI,
		SoftwareVersion: "anytty-cli",
		CredentialDir:   v3RemoteCredentialDir(),
		Now:             time.Now,
		SyncFunc:        cloudLoginSyncDevices,
	})
	if err != nil {
		return
	}
	if len(report.PairedDaemonIDs) > 0 || len(report.OfflineDaemonIDs) > 0 {
		if len(report.OfflineDaemonIDs) > 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "Synced offline credentials for %d device(s) (%d offline).\n", len(report.PairedDaemonIDs), len(report.OfflineDaemonIDs))
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "Synced offline credentials for %d device(s).\n", len(report.PairedDaemonIDs))
		}
	}
}

func revokeLocalAccountAttestedGrants(ctx context.Context, socket, logFile *string) (int, error) {
	revoked, err := accountpairing.RevokeOfflineAccountAttestedGrants(v3RemoteIdentityDir(), localstate.RemoteAccessDir())
	if err == nil || !errors.Is(err, accountpairing.ErrAccessStoreLocked) {
		return revoked, err
	}
	// The local pool currently owns the AccessStore lock; revoke via local control RPC.
	rpcCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	application, client, dialErr := dialLocalApplicationSession(rpcCtx, resolveV3Socket(derefStringPtr(socket)), resolveV3LogFilePath(derefStringPtr(logFile)))
	if dialErr != nil {
		return 0, err
	}
	defer client.Close()
	listed, listErr := application.ClientAccessList(rpcCtx, &apipb.ClientAccessListCommand{})
	if listErr != nil {
		return 0, listErr
	}
	revokedCount := 0
	var firstErr error
	for _, record := range listed.GetAccess().GetRecords() {
		if record.GetRevokedAtUnixNano() != 0 {
			continue
		}
		if record.GetPolicy().GetOrigin() != remoteauthpb.GrantOrigin_GRANT_ORIGIN_ACCOUNT_ATTESTED {
			continue
		}
		if _, revErr := application.ClientAccessRevoke(rpcCtx, &apipb.ClientAccessRevokeCommand{
			Request: &remoteauthpb.ClientAccessRevokeRequest{GrantId: record.GetGrantId()},
		}); revErr != nil {
			if firstErr == nil {
				firstErr = revErr
			}
			continue
		}
		revokedCount++
	}
	return revokedCount, firstErr
}

func describeAutoEnrollError(err error) string {
	if failure := cloudclient.EntitlementFailure(err); failure.GetCode() == cloudv1.CloudEntitlementErrorCode_CLOUD_ENTITLEMENT_ERROR_CODE_SUBSCRIPTION_INACTIVE {
		return fmt.Sprintf("AnyTTY Cloud subscription is inactive; manage it at %s/subscription", defaultCloudConsoleOrigin)
	}
	if status.Code(err) == codes.ResourceExhausted && strings.Contains(status.Convert(err).Message(), "cloud_daemon_limit_exhausted") {
		return fmt.Sprintf("Cloud pool limit reached; manage devices at %s/devices", defaultCloudConsoleOrigin)
	}
	if status.Code(err) == codes.FailedPrecondition && strings.Contains(status.Convert(err).Message(), "DeviceIdentity conflicts") {
		return fmt.Sprintf("this device identity is already registered in AnyTTY Cloud; delete the old device entry at %s/devices to re-enroll", defaultCloudConsoleOrigin)
	}
	return err.Error()
}

func isTruthyCloudEnv(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func derefStringPtr(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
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
