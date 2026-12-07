package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
)

const assistConsolePollInterval = time.Second

type assistConsoleSession interface {
	AssistCodeCancel(context.Context, *apipb.AssistCodeCancelCommand) (*apipb.AssistCodeCancelResult, error)
	AssistConsentList(context.Context, *apipb.AssistConsentListCommand) (*apipb.AssistConsentListResult, error)
	AssistConsentDecide(context.Context, *apipb.AssistConsentDecideCommand) (*apipb.AssistConsentDecideResult, error)
	ActiveSessionList(context.Context, *apipb.ActiveSessionListCommand) (*apipb.ActiveSessionListResult, error)
	ActiveSessionSetViewOnly(context.Context, *apipb.ActiveSessionSetViewOnlyCommand) (*apipb.ActiveSessionSetViewOnlyResult, error)
	ActiveSessionKick(context.Context, *apipb.ActiveSessionKickCommand) (*apipb.ActiveSessionKickResult, error)
}

type assistConsoleOptions struct {
	Input        io.Reader
	Output       io.Writer
	PollInterval time.Duration
}

func runAssistConsole(ctx context.Context, session assistConsoleSession, code *apipb.AssistCodeCreateResult, options assistConsoleOptions) error {
	if session == nil || code == nil {
		return errors.New("assist console requires an application session and assist code")
	}
	if options.Input == nil {
		options.Input = strings.NewReader("")
	}
	if options.Output == nil {
		options.Output = io.Discard
	}
	if options.PollInterval <= 0 {
		options.PollInterval = assistConsolePollInterval
	}
	output := options.Output
	reader := bufio.NewScanner(options.Input)
	lines := make(chan string, 8)
	go func() {
		defer close(lines)
		for reader.Scan() {
			select {
			case lines <- reader.Text():
			case <-ctx.Done():
				return
			}
		}
	}()

	fmt.Fprintln(output, "Remote assistance console (no account required; temporary access ends on disconnect)")
	fmt.Fprintln(output, "  y  allow control for the pending request")
	fmt.Fprintln(output, "  v  allow view-only access for the pending request")
	fmt.Fprintln(output, "  n  deny the pending request")
	fmt.Fprintln(output, "  p  pause or resume control for the first active session (or: p SESSION_ID)")
	fmt.Fprintln(output, "  k  disconnect and revoke the first active session (or: k SESSION_ID / k all)")
	fmt.Fprintln(output, "  x  emergency stop: disconnect and revoke all active sessions immediately")
	fmt.Fprintln(output, "  q  cancel the unused code and exit (keeps active sessions running)")
	fmt.Fprintln(output)

	expiresAt := time.Unix(0, code.GetExpiresAtUnixNano()).UTC()
	expired := false
	announced := make(map[string]struct{})
	var pending []*apipb.AssistConsentRequestView
	var sessions []*apipb.ActiveRemoteSession

	refresh := func() error {
		consent, err := session.AssistConsentList(ctx, &apipb.AssistConsentListCommand{})
		if err != nil {
			return err
		}
		active, err := session.ActiveSessionList(ctx, &apipb.ActiveSessionListCommand{})
		if err != nil {
			return err
		}
		pending = consent.GetRequests()
		sessions = active.GetSessions()
		for _, request := range pending {
			if _, ok := announced[request.GetRequestId()]; ok {
				continue
			}
			announced[request.GetRequestId()] = struct{}{}
			fmt.Fprintf(output, "\nREMOTE ASSIST REQUEST  from=%s  code=%s  requested=%s  expires=%s\n", request.GetClientLabel(), request.GetAssistCode(), request.GetRequestedLevel().String(), formatTerminalTime(time.Unix(0, request.GetExpiresAtUnixNano()).UTC()))
			fmt.Fprintln(output, "  [y] allow control   [v] allow view-only   [n] deny")
		}
		if len(sessions) > 0 {
			printAssistSessions(output, sessions)
		}
		return nil
	}

	refreshAndReport := func() {
		if err := refresh(); err != nil {
			fmt.Fprintf(output, "refresh assistance state: %v\n", err)
		}
	}
	if err := refresh(); err != nil {
		return err
	}

	ticker := time.NewTicker(options.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			cancelAssistCode(ctx, session, code.GetAssistCode())
			return nil
		case <-ticker.C:
			if !expired && time.Now().UTC().After(expiresAt) {
				expired = true
				fmt.Fprintln(output, "\nAssist code expired. Active sessions stay controllable here; press q to exit.")
				cancelAssistCode(ctx, session, code.GetAssistCode())
			}
			refreshAndReport()
		case line, ok := <-lines:
			if !ok {
				cancelAssistCode(ctx, session, code.GetAssistCode())
				fmt.Fprintln(output, "Input closed; assist code cancelled.")
				return nil
			}
			command := strings.ToLower(strings.TrimSpace(line))
			if command == "" {
				continue
			}
			if len(pending) > 0 {
				switch command {
				case "y", "a", "allow":
					if err := decideAssist(ctx, session, pending[0], true, remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL); err != nil {
						fmt.Fprintf(output, "allow assistance: %v\n", err)
					} else {
						fmt.Fprintf(output, "Approved %s with control (temporary grant; ends on disconnect).\n", pending[0].GetClientLabel())
					}
					refreshAndReport()
					continue
				case "v", "view", "view-only":
					if err := decideAssist(ctx, session, pending[0], true, remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY); err != nil {
						fmt.Fprintf(output, "allow view-only assistance: %v\n", err)
					} else {
						fmt.Fprintf(output, "Approved %s with view-only access (temporary grant; ends on disconnect).\n", pending[0].GetClientLabel())
					}
					refreshAndReport()
					continue
				case "n", "deny":
					if err := decideAssist(ctx, session, pending[0], false, remoteauthpb.AccessLevel_ACCESS_LEVEL_UNSPECIFIED); err != nil {
						fmt.Fprintf(output, "deny assistance: %v\n", err)
					} else {
						fmt.Fprintf(output, "Denied request from %s.\n", pending[0].GetClientLabel())
					}
					refreshAndReport()
					continue
				}
			}
			switch {
			case command == "q" || command == "quit":
				cancelAssistCode(ctx, session, code.GetAssistCode())
				fmt.Fprintln(output, "Assist code cancelled. Active sessions remain running; use `anytty access sessions` or `anytty access kick` to manage them.")
				return nil
			case command == "?" || command == "help":
				printAssistConsoleHelp(output)
			case command == "r" || command == "refresh":
				refreshAndReport()
			case command == "p" || command == "pause" || strings.HasPrefix(command, "p "):
				target, err := assistSessionTarget(sessions, strings.TrimSpace(strings.TrimPrefix(command, "p")))
				if err != nil {
					fmt.Fprintf(output, "%v\n", err)
					continue
				}
				viewOnly := target.GetEffectiveLevel() != remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY
				if _, err := session.ActiveSessionSetViewOnly(ctx, &apipb.ActiveSessionSetViewOnlyCommand{SessionId: target.GetSessionId(), ViewOnly: viewOnly}); err != nil {
					fmt.Fprintf(output, "pause/resume assistance: %v\n", err)
				} else if viewOnly {
					fmt.Fprintf(output, "Paused control for %s (now view-only).\n", target.GetClientLabel())
				} else {
					fmt.Fprintf(output, "Resumed control for %s.\n", target.GetClientLabel())
				}
				refreshAndReport()
			case command == "k" || command == "kick" || strings.HasPrefix(command, "k "):
				selector := strings.TrimSpace(strings.TrimPrefix(command, "k"))
				if selector == "all" || selector == "*" {
					if err := kickAssistSessions(ctx, session, sessions); err != nil {
						fmt.Fprintf(output, "disconnect assistance: %v\n", err)
					} else {
						fmt.Fprintln(output, "Disconnected and revoked all active assistance sessions.")
					}
					refreshAndReport()
					continue
				}
				target, err := assistSessionTarget(sessions, selector)
				if err != nil {
					fmt.Fprintf(output, "%v\n", err)
					continue
				}
				if _, err := session.ActiveSessionKick(ctx, &apipb.ActiveSessionKickCommand{SessionId: target.GetSessionId(), RevokeGrant: true}); err != nil {
					fmt.Fprintf(output, "disconnect assistance: %v\n", err)
				} else {
					fmt.Fprintf(output, "Disconnected and revoked %s.\n", target.GetClientLabel())
				}
				refreshAndReport()
			case command == "x" || command == "emergency":
				if err := kickAssistSessions(ctx, session, sessions); err != nil {
					fmt.Fprintf(output, "emergency stop: %v\n", err)
				} else {
					fmt.Fprintln(output, "Emergency stop: disconnected and revoked all active assistance sessions.")
				}
				refreshAndReport()
			default:
				fmt.Fprintf(output, "Unknown command %q; enter ? for available commands.\n", command)
			}
		}
	}
}

func decideAssist(ctx context.Context, session assistConsoleSession, request *apipb.AssistConsentRequestView, allow bool, level remoteauthpb.AccessLevel) error {
	_, err := session.AssistConsentDecide(ctx, &apipb.AssistConsentDecideCommand{
		RequestId: request.GetRequestId(), Allow: allow, GrantedLevel: level,
	})
	return err
}

func kickAssistSessions(ctx context.Context, session assistConsoleSession, sessions []*apipb.ActiveRemoteSession) error {
	var failures []error
	for _, active := range sessions {
		if _, err := session.ActiveSessionKick(ctx, &apipb.ActiveSessionKickCommand{SessionId: active.GetSessionId(), RevokeGrant: true}); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func assistSessionTarget(sessions []*apipb.ActiveRemoteSession, selector string) (*apipb.ActiveRemoteSession, error) {
	if len(sessions) == 0 {
		return nil, errors.New("no active assistance sessions")
	}
	if selector == "" {
		return sessions[0], nil
	}
	for _, active := range sessions {
		if active.GetSessionId() == selector {
			return active, nil
		}
	}
	return nil, fmt.Errorf("active assistance session %q was not found", selector)
}

func printAssistSessions(output io.Writer, sessions []*apipb.ActiveRemoteSession) {
	ordered := append([]*apipb.ActiveRemoteSession(nil), sessions...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].GetSessionId() < ordered[j].GetSessionId() })
	fmt.Fprintln(output, "\nACTIVE REMOTE SESSIONS")
	for _, active := range ordered {
		fmt.Fprintf(output, "  %s  %s  %s  %s\n", active.GetSessionId(), active.GetClientLabel(), active.GetEffectiveLevel().String(), active.GetAccessLabel())
	}
	fmt.Fprintln(output, "  [p] pause/resume first   [k] disconnect & revoke first   [x] emergency stop all   [q] cancel code & exit")
}

func printAssistConsoleHelp(output io.Writer) {
	fmt.Fprintln(output, "Commands: y=allow control, v=view-only, n=deny, p=pause/resume, k=disconnect & revoke, x=emergency stop, r=refresh, q=cancel code & exit")
}

func cancelAssistCode(ctx context.Context, session assistConsoleSession, code string) {
	cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_, _ = session.AssistCodeCancel(cancelCtx, &apipb.AssistCodeCancelCommand{AssistCode: code})
}
