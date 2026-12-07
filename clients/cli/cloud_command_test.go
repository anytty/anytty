package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anytty/anytty/access/account"
	cloud "github.com/anytty/anytty/access/cloud"
	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/proto/access/apipb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

func TestCloudStatusDisableEnableOffline(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	socketPath := filepath.Join(root, "anytty.sock")
	logPath := filepath.Join(root, "anytty.log")

	status := executeCloudStatusJSON(t, "--socket", socketPath, "--log-file", logPath, "cloud", "status", "--json")
	if status.State != "not_enrolled" || status.CloudRouteState != accesscontract.CloudRouteNotEnrolled || !status.Enabled || status.Enrolled || status.Running {
		t.Fatalf("initial cloud status = %#v", status)
	}
	if status.LocalFallbackNote == "" {
		t.Fatal("initial cloud status omitted the local-first fallback note")
	}
	if _, err := os.Stat(poolRecordPath(socketPath)); !os.IsNotExist(err) {
		t.Fatalf("cloud status unexpectedly touched pool runtime record: %v", err)
	}

	disabled := executeCloudStatusJSON(t, "--socket", socketPath, "--log-file", logPath, "cloud", "disable", "--json")
	if disabled.State != "disabled" || disabled.CloudRouteState != accesscontract.CloudRouteDisabled || disabled.Enabled || disabled.Running {
		t.Fatalf("disabled cloud status = %#v", disabled)
	}
	if _, err := os.Stat(v3CloudDisabledPath()); err != nil {
		t.Fatalf("disabled marker was not written: %v", err)
	}

	enabled := executeCloudStatusJSON(t, "--socket", socketPath, "--log-file", logPath, "cloud", "enable", "--json")
	if enabled.State != "not_enrolled" || enabled.CloudRouteState != accesscontract.CloudRouteNotEnrolled || !enabled.Enabled || enabled.Enrolled || enabled.Running {
		t.Fatalf("enabled cloud status = %#v", enabled)
	}
	if _, err := os.Stat(v3CloudDisabledPath()); !os.IsNotExist(err) {
		t.Fatalf("disabled marker remains after enable: %v", err)
	}
}

func TestWriteCloudEdgeSelectionIncludesScore(t *testing.T) {
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	selection := &cloudv1.DaemonEdgeSelection{
		DaemonId: "daemon-test", SelectedEdgeId: "edge-test",
		Candidates: []*cloudv1.DaemonEdgeCandidate{{
			Locator: &cloudv1.EdgeLocator{EdgeId: "edge-test", Name: "CN2", Region: "CN2"},
			Score:   -123.4, Status: "可用",
		}},
	}
	if err := writeCloudEdgeSelection(command, selection); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "SCORE") || !strings.Contains(output.String(), "-123.4") {
		t.Fatalf("Edge selection output missing score:\n%s", output.String())
	}
}

func TestCloudEnrollDoesNotExposeControllerFlags(t *testing.T) {
	var socket, logFile, configPath string
	command := cloudEnrollCommand(&socket, &logFile, &configPath)
	for _, name := range []string{"controller", "controller-address", "controller-server-name"} {
		if command.Flags().Lookup(name) != nil {
			t.Fatalf("cloud enroll still exposes --%s", name)
		}
	}
}

func TestCloudEnrollmentProgressShowsRoutingWithoutPrivateCapacity(t *testing.T) {
	var output bytes.Buffer
	locator := &cloudv1.EdgeLocator{EdgeId: "edge-cn2", Name: "CN2", Region: "CN2", PublicEndpoint: "cn2.example.com:41102"}
	measurement := &cloudv1.DaemonEdgeMeasurement{EdgeId: locator.GetEdgeId(), Reachable: true, ConnectLatencyMs: 42, SampleCount: 3}
	candidate := &cloudv1.DaemonEdgeCandidate{Locator: locator, Online: true, Eligible: true, Measurement: measurement, Score: 1000, Status: "available"}
	writeCloudEnrollmentProgress(&output, cloud.EnrollmentProgress{Stage: cloud.EnrollmentProgressCandidates, Candidates: []*cloudv1.DaemonEdgeCandidate{candidate}})
	writeCloudEnrollmentProgress(&output, cloud.EnrollmentProgress{Stage: cloud.EnrollmentProgressMeasured, Candidates: []*cloudv1.DaemonEdgeCandidate{candidate}, Measurements: []*cloudv1.DaemonEdgeMeasurement{measurement}})
	writeCloudEnrollmentProgress(&output, cloud.EnrollmentProgress{Stage: cloud.EnrollmentProgressSelected, Selection: &cloudv1.DaemonEdgeSelection{SelectedEdgeId: locator.GetEdgeId(), Candidates: []*cloudv1.DaemonEdgeCandidate{candidate}}, SelectedEdge: locator})
	logged := output.String()
	for _, expected := range []string{"CN2", "cn2.example.com:41102", "latency=42 ms", "score=1000.0", "selected CN2"} {
		if !strings.Contains(logged, expected) {
			t.Fatalf("enrollment progress %q does not contain %q", logged, expected)
		}
	}
	for _, private := range []string{"capacity", "agent_count", "load"} {
		if strings.Contains(strings.ToLower(logged), private) {
			t.Fatalf("enrollment progress exposed %q: %s", private, logged)
		}
	}
}

func TestCloudStatusQuotaLimitedKeepsLocalRoutesExplicit(t *testing.T) {
	view := cloudStatusViewFromProto(&apipb.RemoteCloudStatusResult{
		Enrolled: true, Enabled: true, Running: true, Ready: false,
		State: "quota_limited", Detail: "pool limit reached (limit 2)",
	})
	if view.CloudRouteState != accesscontract.CloudRouteQuotaLimited {
		t.Fatalf("CloudRouteState = %q", view.CloudRouteState)
	}
	if view.CloudRouteDetail != "pool limit reached (limit 2)" {
		t.Fatalf("CloudRouteDetail = %q", view.CloudRouteDetail)
	}
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	if err := writeCloudStatus(command, view); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Cloud route", "quota_limited", "pool limit reached", "Local, LAN, SSH, pair, and assist"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("cloud status output %q does not contain %q", output.String(), expected)
		}
	}
	payload, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"cloud_route_state":"quota_limited"`, `"local_fallback_note"`} {
		if !strings.Contains(string(payload), expected) {
			t.Fatalf("cloud status JSON %s does not contain %q", payload, expected)
		}
	}
}

func TestCloudStatusUnknownStateIsExplicitAndNonFatal(t *testing.T) {
	view := cloudStatusViewFromCore(accesscontract.RemoteCloudStatus{
		Enabled: true, Enrolled: true, Running: true, Ready: false,
		State: "mystery", Detail: "AnyTTY Cloud service unavailable",
	})
	if view.CloudRouteState != accesscontract.CloudRouteDegraded {
		t.Fatalf("CloudRouteState = %q, want degraded", view.CloudRouteState)
	}
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	if err := writeCloudStatus(command, view); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"degraded", "service unavailable", "Local, LAN, SSH, pair, and assist"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("cloud status output %q does not contain %q", output.String(), expected)
		}
	}
}

func TestCloudUsageQuotaLimitedKeepsLocalRoutesExplicit(t *testing.T) {
	view := cloudUsageViewFromCommerce("owner@example.com", &cloudv1.GetAccountCommerceResponse{
		Subscription: &cloudv1.SubscriptionProjection{State: cloudv1.SubscriptionState_SUBSCRIPTION_STATE_ACTIVE, PlanName: "Pro"},
		Entitlement: &cloudv1.EffectiveEntitlement{
			State: cloudv1.EntitlementState_ENTITLEMENT_STATE_ACTIVE,
			Capability: &cloudv1.CloudCapability{
				ManagedP2PEnabled: true, RelayEnabled: true, RelayMaxBytesPerPeriod: 100, RelayMaxConcurrency: 1,
			},
			RelayRemainingBytes: 0,
		},
		Usage: &cloudv1.UsagePeriodProjection{QuotaBytes: 100, RemainingBytes: 0, RelayTotalBytes: 100},
	})
	if view.CloudRouteState != accesscontract.CloudRouteQuotaLimited {
		t.Fatalf("CloudRouteState = %q", view.CloudRouteState)
	}
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	if err := writeCloudUsage(command, view); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Cloud route", "quota_limited", "Relay quota", "Local, LAN, SSH, pair, and assist"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("cloud usage output %q does not contain %q", output.String(), expected)
		}
	}
}

func TestCloudUsageUnauthenticatedTextIsExplicit(t *testing.T) {
	view := cloudUsageViewForError(account.ErrSessionNotFound)
	if view.CloudRouteState != accesscontract.CloudRouteUnauthenticated {
		t.Fatalf("CloudRouteState = %q", view.CloudRouteState)
	}
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	if err := writeCloudUsage(command, view); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Account", "not signed in", "Cloud route", "unauthenticated", "Fallback", "Local, LAN, SSH, pair, and assist"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("cloud usage output %q does not contain %q", output.String(), expected)
		}
	}
}

func TestCloudUsageUnknownStateIsExplicitAndNonFatal(t *testing.T) {
	view := cloudUsageViewFromCommerce("", &cloudv1.GetAccountCommerceResponse{})
	if view.CloudRouteState != accesscontract.CloudRouteDegraded {
		t.Fatalf("CloudRouteState = %q", view.CloudRouteState)
	}
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	if err := writeCloudUsage(command, view); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"degraded", "unavailable or unknown", "Local, LAN, SSH, pair, and assist"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("cloud usage output %q does not contain %q", output.String(), expected)
		}
	}
}

func TestCloudUsageWithoutSessionDoesNotBlockLocalStatus(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "runtime"))
	socketPath := filepath.Join(root, "anytty.sock")
	logPath := filepath.Join(root, "anytty.log")

	command := newRootCmd()
	var output, stderr bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&stderr)
	command.SetArgs([]string{"--socket", socketPath, "--log-file", logPath, "cloud", "usage", "--json"})
	if err := command.Execute(); err != nil {
		t.Fatalf("cloud usage without a session is fatal: %v\n%s", err, stderr.String())
	}
	var view cloudUsageView
	if err := json.Unmarshal(output.Bytes(), &view); err != nil {
		t.Fatalf("decode cloud usage %q: %v", output.String(), err)
	}
	if view.CloudRouteState != accesscontract.CloudRouteUnauthenticated {
		t.Fatalf("CloudRouteState = %q, want unauthenticated", view.CloudRouteState)
	}
	if !strings.Contains(view.LocalFallbackNote, "Local, LAN, SSH, pair, and assist") {
		t.Fatalf("LocalFallbackNote = %q", view.LocalFallbackNote)
	}

	// Local pool status must stay independent from the optional Cloud account.
	local := newRootCmd()
	var localOutput bytes.Buffer
	local.SetOut(&localOutput)
	local.SetErr(io.Discard)
	local.SetArgs([]string{"--socket", socketPath, "--log-file", logPath, "pool", "status", "--json"})
	if err := local.Execute(); err != nil {
		t.Fatalf("local pool status was blocked by Cloud session state: %v", err)
	}
	var pool poolStatusView
	if err := json.Unmarshal(localOutput.Bytes(), &pool); err != nil {
		t.Fatalf("decode pool status %q: %v", localOutput.String(), err)
	}
	if pool.State != "stopped" {
		t.Fatalf("local pool state = %q, want stopped", pool.State)
	}
}

func executeCloudStatusJSON(t *testing.T, args ...string) cloudStatusView {
	t.Helper()
	command := newRootCmd()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(io.Discard)
	command.SetArgs(args)
	if err := command.Execute(); err != nil {
		t.Fatalf("anytty %v: %v\n%s", args, err, output.String())
	}
	var status cloudStatusView
	if err := json.Unmarshal(output.Bytes(), &status); err != nil {
		t.Fatalf("decode cloud status %q: %v", output.String(), err)
	}
	return status
}
