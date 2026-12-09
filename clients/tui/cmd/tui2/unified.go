package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/clients/tui/endpoint"
	"github.com/anytty/anytty/clients/tui/runtime"
	wire "github.com/anytty/anytty/proto/ui"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// unifiedPairCall is the per-device singleflight anchor for on-demand pairing.
// Every goroutine that selects the same Cloud-only device waits on done instead
// of starting a second attestation/Pair flow.
type unifiedPairCall struct {
	done   chan struct{}
	device endpoint.UnifiedDevice
	err    error
}

// startUnifiedDevices implements the D3 first-paint contract:
//   - local/previously paired devices are loaded synchronously and registered
//     with the existing endpoint.Manager (no Cloud network);
//   - the optional account list/quota refresh runs once in the background with
//     a bounded context and only repaints/updates the catalog when it returns;
//   - no session means no Cloud call and CloudRouteUnauthenticated, never a
//     login wall.
func (h *Host) startUnifiedDevices() {
	options := h.unifiedDeviceOptions()
	loadLocal := h.opts.UnifiedDevicesLocal
	if loadLocal == nil {
		loadLocal = endpoint.LoadUnifiedDevicesLocal
	}
	local := loadLocal(options)
	h.setUnifiedDevices(local)
	h.registerUnifiedLocalConfigs(local)
	if !h.opts.LoadSharedRegistry {
		for _, warning := range local.Warnings {
			h.queueNotice("warning", warning)
		}
	}
	if !local.AccountSessionAvailable {
		return
	}
	refresh := h.opts.UnifiedDevicesCloud
	if refresh == nil {
		// A test-injected local catalog has no D3 local snapshot to refresh;
		// falling back to the production loader would hit the network, so the
		// caller must inject both seams when it wants a Cloud refresh.
		if h.opts.UnifiedDevicesLocal != nil {
			return
		}
		refresh = endpoint.RefreshUnifiedDevicesCloud
	}
	timeout := options.CloudTimeout
	if timeout <= 0 {
		timeout = endpoint.DefaultUnifiedCloudTimeout
	}
	baseCtx := h.unifiedCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	h.unifiedWG.Add(1)
	go func() {
		defer h.unifiedWG.Done()
		ctx, cancel := context.WithTimeout(baseCtx, timeout+250*time.Millisecond)
		defer cancel()
		refreshed := refresh(ctx, local)
		if baseCtx.Err() != nil {
			return
		}
		h.mergeUnifiedDevices(refreshed)
		for _, warning := range refreshed.Warnings {
			h.logf("tui2 unified: %s", warning)
		}
		h.signalWake()

		// Background pre-sync of online same-account devices that do not yet
		// have local credentials/routes (production path only; test-injected
		// loaders keep their read-only isolation).
		if h.opts.UnifiedDevicesCloud == nil && h.opts.UnifiedDevicesLocal == nil && endpoint.UnifiedDevicesNeedPreSync(refreshed) {
			h.runBackgroundPreSync(baseCtx, refreshed)
		}
	}()
}

// runBackgroundPreSync coordinates background pre-sync with h.unifiedPairing so
// interactive pairEndpoint and background pre-sync never double-pair the same
// daemon concurrently, and stops cleanly when Host.Run() cancels baseCtx.
func (h *Host) runBackgroundPreSync(baseCtx context.Context, refreshed endpoint.UnifiedDeviceList) {
	if baseCtx.Err() != nil {
		return
	}
	claimed, skipDaemonIDs := h.claimPreSyncDevices(refreshed)
	if len(claimed) == 0 {
		return
	}
	var reloaded endpoint.UnifiedDeviceList
	hasReloaded := false
	defer func() {
		reloadedByID := make(map[string]endpoint.UnifiedDevice, len(reloaded.Devices))
		if hasReloaded {
			for _, d := range reloaded.Devices {
				reloadedByID[d.EndpointID] = d
			}
		}
		h.unifiedMu.Lock()
		for epID, call := range claimed {
			if updated, ok := reloadedByID[epID]; ok && updated.LocalConfig != nil {
				call.device = updated
				call.err = nil
			} else if baseCtx.Err() != nil {
				call.err = baseCtx.Err()
			} else {
				call.err = endpoint.ErrUnifiedPairingUnavailable
			}
			if h.unifiedPairing[epID] == call {
				delete(h.unifiedPairing, epID)
			}
		}
		h.unifiedMu.Unlock()
		for _, call := range claimed {
			close(call.done)
		}
	}()

	syncCtx, cancelSync := context.WithTimeout(baseCtx, endpoint.DefaultUnifiedPreSyncTimeout)
	report, ran := endpoint.PreSyncUnifiedDevices(syncCtx, refreshed, skipDaemonIDs...)
	cancelSync()
	if baseCtx.Err() != nil || !ran || len(report.PairedDaemonIDs) == 0 {
		return
	}
	reloaded = endpoint.ReloadUnifiedDevicesLocal(refreshed)
	hasReloaded = true
	if baseCtx.Err() != nil {
		return
	}
	h.mergeUnifiedDevices(reloaded)
	h.registerUnifiedLocalConfigs(reloaded)
	h.signalWake()
	h.publishSources()
}

func (h *Host) claimPreSyncDevices(list endpoint.UnifiedDeviceList) (map[string]*unifiedPairCall, []string) {
	h.unifiedMu.Lock()
	defer h.unifiedMu.Unlock()
	if h.unifiedPairing == nil {
		h.unifiedPairing = map[string]*unifiedPairCall{}
	}
	claimed := make(map[string]*unifiedPairCall)
	var skipDaemonIDs []string
	for _, d := range list.Devices {
		if d.CloudDaemon == nil || !d.CloudDaemon.GetRuntime().GetOnline() || d.CloudDaemon.GetEdgeLocator() == nil {
			continue
		}
		if !d.CloudOnly() && d.Reachability.Cloud {
			continue
		}
		daemonID := strings.TrimSpace(d.CloudDaemon.GetDaemon().GetDaemonId())
		if existing := h.unifiedPairing[d.EndpointID]; existing != nil {
			if daemonID != "" {
				skipDaemonIDs = append(skipDaemonIDs, daemonID)
			}
			continue
		}
		call := &unifiedPairCall{done: make(chan struct{}), device: d}
		h.unifiedPairing[d.EndpointID] = call
		claimed[d.EndpointID] = call
	}
	return claimed, skipDaemonIDs
}

// unifiedDeviceOptions fills the D3 paths from the host registry list. Cloud
// and account defaults stay in endpoint.UnifiedDeviceOptions.withDefaults so
// there is exactly one production account/session implementation.
func (h *Host) unifiedDeviceOptions() endpoint.UnifiedDeviceOptions {
	options := h.opts.UnifiedDeviceOptions
	if len(options.RegistryPaths) == 0 {
		options.RegistryPaths = append([]string(nil), h.registryPaths...)
	}
	return options
}

// unifiedPairingOptions reuses the same registry, credential store and account
// session as the D3 catalog. It never writes an explicit read-only registry;
// endpoint.PairingOptions default RegistryPath remains the CLI shared path.
func (h *Host) unifiedPairingOptions() endpoint.PairingOptions {
	options := h.opts.UnifiedPairingOptions
	base := h.unifiedDeviceOptions()
	if len(options.RegistryPaths) == 0 {
		options.RegistryPaths = append([]string(nil), base.RegistryPaths...)
	}
	if options.CredentialDir == "" {
		options.CredentialDir = base.CredentialDir
	}
	if options.SessionPath == "" {
		options.SessionPath = base.SessionPath
	}
	if options.Now == nil {
		options.Now = base.Now
	}
	if options.Timeout <= 0 {
		options.Timeout = h.opts.UnifiedPairTimeout
	}
	return options
}

func (h *Host) setUnifiedDevices(list endpoint.UnifiedDeviceList) {
	h.unifiedMu.Lock()
	h.unified = list
	h.unifiedReady = true
	h.unifiedMu.Unlock()
}

// mergeUnifiedDevices applies one background Cloud refresh without letting a
// refresh that started before a pairing overwrite the newly paired local
// route. Matching devices keep their local config and only receive the newer
// Cloud metadata; Cloud-only devices are replaced normally.
func (h *Host) mergeUnifiedDevices(refreshed endpoint.UnifiedDeviceList) {
	h.unifiedMu.Lock()
	current := make(map[string]endpoint.UnifiedDevice, len(h.unified.Devices))
	for _, device := range h.unified.Devices {
		current[device.EndpointID] = device
	}
	for i := range refreshed.Devices {
		device := refreshed.Devices[i]
		previous, ok := current[device.EndpointID]
		if !ok || previous.LocalConfig == nil || device.LocalConfig != nil || previous.Identity != device.Identity {
			continue
		}
		merged := previous
		if device.CloudDaemon != nil {
			merged.CloudDaemon = device.CloudDaemon
		}
		merged.Quota = device.Quota
		merged.CloudDetail = device.CloudDetail
		merged.Reachability.CloudRoute = device.Reachability.CloudRoute
		merged.Reachability.CloudDetail = device.Reachability.CloudDetail
		refreshed.Devices[i] = merged
	}
	h.unified = refreshed
	h.unifiedReady = true
	h.unifiedMu.Unlock()
}

func (h *Host) unifiedSnapshot() (endpoint.UnifiedDeviceList, bool) {
	h.unifiedMu.Lock()
	defer h.unifiedMu.Unlock()
	if !h.unifiedReady {
		return endpoint.UnifiedDeviceList{}, false
	}
	list := h.unified
	list.Devices = append([]endpoint.UnifiedDevice(nil), h.unified.Devices...)
	return list, true
}

func (h *Host) unifiedDevice(endpointID string) (endpoint.UnifiedDevice, bool) {
	endpointID = strings.TrimSpace(endpointID)
	if endpointID == "" {
		return endpoint.UnifiedDevice{}, false
	}
	h.unifiedMu.Lock()
	defer h.unifiedMu.Unlock()
	for _, device := range h.unified.Devices {
		if device.EndpointID == endpointID {
			return device, true
		}
	}
	return endpoint.UnifiedDevice{}, false
}

func (h *Host) replaceUnifiedDevice(device endpoint.UnifiedDevice) {
	if strings.TrimSpace(device.EndpointID) == "" {
		return
	}
	h.unifiedMu.Lock()
	defer h.unifiedMu.Unlock()
	for i := range h.unified.Devices {
		if h.unified.Devices[i].EndpointID == device.EndpointID {
			h.unified.Devices[i] = device
			return
		}
	}
	h.unified.Devices = append(h.unified.Devices, device)
}

// pairUnifiedDevice runs at most one EnsureUnifiedDevicePaired per selected
// device. A device that is already local/paired is a no-op, which is what makes
// a stale picker row's second selection use the normal connection path.
func (h *Host) pairUnifiedDevice(ctx context.Context, device endpoint.UnifiedDevice) (endpoint.UnifiedDevice, error) {
	if !device.NeedsAccountPair {
		if current, ok := h.unifiedDevice(device.EndpointID); ok {
			return current, nil
		}
		return device, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	h.unifiedMu.Lock()
	if h.unifiedPairing == nil {
		h.unifiedPairing = map[string]*unifiedPairCall{}
	}
	if call := h.unifiedPairing[device.EndpointID]; call != nil {
		h.unifiedMu.Unlock()
		select {
		case <-call.done:
			return call.device, call.err
		case <-ctx.Done():
			return device, ctx.Err()
		}
	}
	call := &unifiedPairCall{done: make(chan struct{})}
	h.unifiedPairing[device.EndpointID] = call
	h.unifiedMu.Unlock()

	defer func() {
		h.unifiedMu.Lock()
		delete(h.unifiedPairing, device.EndpointID)
		h.unifiedMu.Unlock()
		close(call.done)
	}()

	pair := h.opts.UnifiedPairDevice
	if pair == nil {
		pair = endpoint.EnsureUnifiedDevicePaired
	}
	timeout := h.opts.UnifiedPairTimeout
	if timeout <= 0 {
		timeout = endpoint.DefaultUnifiedPairingTimeout
	}
	pairCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	refreshed, err := pair(pairCtx, device, h.unifiedPairingOptions())
	if refreshed.EndpointID != "" {
		h.replaceUnifiedDevice(refreshed)
	}
	call.device, call.err = refreshed, err
	return refreshed, err
}

func (h *Host) registerUnifiedLocalConfigs(list endpoint.UnifiedDeviceList) {
	if h.endpoints == nil {
		return
	}
	for _, device := range list.Devices {
		if device.LocalConfig == nil {
			continue
		}
		cfg := *device.LocalConfig
		if _, ok := h.endpoints.Kind(cfg.Name); ok {
			continue
		}
		if err := h.endpoints.Register(cfg); err != nil {
			h.queueNotice("warning", fmt.Sprintf("endpoint %s: %v", cfg.Name, err))
		}
	}
}

// pairEndpoint is the UI-selected action for a Cloud-only device. Pairing is
// async and bounded; local/SSH selection keeps working while it runs. On
// success the LocalConfig is registered with the standard endpoint.Manager so
// the follow-up terminal.create uses the normal CapabilityOpen path.
func (g *gateHandler) pairEndpoint(req runtime.Request) (runtime.Outcome, bool) {
	endpointID := strings.TrimSpace(req.Params.GetEndpoint())
	if endpointID == "" {
		return runtime.Outcome{Error: "missing params.endpoint"}, false
	}
	device, ok := g.host.unifiedDevice(endpointID)
	if !ok {
		return runtime.Outcome{Error: fmt.Sprintf("AnyTTY Cloud device %s is not in the unified catalog", endpointID)}, false
	}
	return g.asyncDaemon(req, func(req runtime.Request) (runtime.Outcome, bool) {
		paired, err := g.host.pairUnifiedDevice(context.Background(), device)
		if err != nil {
			g.host.queueNotice("warning", fmt.Sprintf("AnyTTY Cloud pairing %s: %v", device.Label, err))
			return runtime.Outcome{Error: err.Error()}, false
		}
		if paired.LocalConfig == nil {
			return runtime.Outcome{Error: "pairing completed without a local endpoint configuration"}, false
		}
		cfg := *paired.LocalConfig
		if _, exists := g.host.endpoints.Kind(cfg.Name); !exists {
			if err := g.host.endpoints.Register(cfg); err != nil {
				g.host.queueNotice("warning", fmt.Sprintf("endpoint %s: %v", cfg.Name, err))
				return runtime.Outcome{Error: err.Error()}, false
			}
		}
		g.host.replaceUnifiedDevice(paired)
		g.host.signalWake()
		g.host.publishSources()
		return runtime.Outcome{OK: true, Data: &pb.MethodData{Endpoint: cfg.Name}}, false
	})
}

// unifiedEndpointTags projects the catalog into Source.Tags keyed by endpoint
// ID. Only endpoints present in the unified catalog are annotated; manager
// endpoints learned from tui2.json keep their historical shape.
func (h *Host) unifiedEndpointTags() map[string]map[string]string {
	list, ok := h.unifiedSnapshot()
	if !ok {
		return nil
	}
	tags := make(map[string]map[string]string, len(list.Devices))
	for _, device := range list.Devices {
		tags[device.EndpointID] = unifiedDeviceTags(list, device)
	}
	return tags
}

// unifiedSources adds the Cloud-only devices and the account-wide Cloud status
// to the daemon inventory. Local/paired devices are already published by the
// endpoint.Manager, so they are never duplicated here.
func (h *Host) unifiedSources() []*pb.Source {
	list, ok := h.unifiedSnapshot()
	if !ok {
		return nil
	}
	sources := make([]*pb.Source, 0, len(list.Devices)+1)
	if cloud := unifiedCloudSource(list); cloud != nil {
		sources = append(sources, cloud)
	}
	for _, device := range list.Devices {
		if !device.CloudOnly() {
			continue
		}
		if h.endpoints != nil {
			if _, exists := h.endpoints.Kind(device.EndpointID); exists {
				// A tui2.json endpoint already owns this protocol ID. Keep one
				// row; the catalog tags still annotate that manager source.
				continue
			}
		}
		title := strings.TrimSpace(device.Label)
		if title == "" {
			title = device.EndpointID
		}
		sources = append(sources, &pb.Source{
			Id:       "endpoint:" + device.EndpointID,
			Kind:     wire.SourceKindEndpoint,
			Title:    title,
			Endpoint: device.EndpointID,
			Health:   endpoint.HealthUnknown,
			Tags:     unifiedDeviceTags(list, device),
		})
	}
	return sources
}

func unifiedDeviceTags(list endpoint.UnifiedDeviceList, device endpoint.UnifiedDevice) map[string]string {
	status := "local"
	switch {
	case device.CloudOnly():
		status = "cloud_only"
	case device.CloudDaemon != nil:
		status = "paired"
	}
	reachability := device.Reachability
	tags := map[string]string{
		wire.SourceTagDeviceStatus:           status,
		wire.SourceTagDeviceNeedsAccountPair: strconv.FormatBool(device.NeedsAccountPair),
		wire.SourceTagDeviceCloudRoute:       string(reachability.CloudRoute),
		wire.SourceTagDeviceCloudDetail:      device.CloudDetail,
		wire.SourceTagDeviceCloudUsable:      strconv.FormatBool(reachability.CloudUsable()),
		wire.SourceTagDeviceReachable:        strconv.FormatBool(reachability.Reachable),
		wire.SourceTagDeviceLocal:            strconv.FormatBool(reachability.Local),
		wire.SourceTagDeviceLAN:              strconv.FormatBool(reachability.LAN),
		wire.SourceTagDeviceSSH:              strconv.FormatBool(reachability.SSH),
		wire.SourceTagDeviceCloud:            strconv.FormatBool(reachability.Cloud),
		wire.SourceTagDeviceAccountSession:   strconv.FormatBool(list.AccountSessionAvailable),
	}
	return tags
}

func unifiedCloudSource(list endpoint.UnifiedDeviceList) *pb.Source {
	detail := strings.TrimSpace(list.CloudDetail)
	quota := list.CloudQuota
	tags := map[string]string{
		wire.SourceTagCloudRoute:               string(list.Cloud),
		wire.SourceTagCloudDetail:              detail,
		wire.SourceTagCloudAccountSession:      strconv.FormatBool(list.AccountSessionAvailable),
		wire.SourceTagCloudQuotaSubscription:   quota.Subscription,
		wire.SourceTagCloudQuotaPlan:           quota.Plan,
		wire.SourceTagCloudQuotaEntitlement:    quota.Entitlement,
		wire.SourceTagCloudQuotaManagedP2P:     strconv.FormatBool(quota.ManagedP2PEnabled),
		wire.SourceTagCloudQuotaRelay:          strconv.FormatBool(quota.RelayEnabled),
		wire.SourceTagCloudQuotaRelayQuota:     strconv.FormatUint(quota.RelayQuotaBytes, 10),
		wire.SourceTagCloudQuotaRelayRemaining: strconv.FormatUint(quota.RelayRemainingBytes, 10),
	}
	if !quota.PeriodEnd.IsZero() {
		tags[wire.SourceTagCloudQuotaPeriodEnd] = quota.PeriodEnd.UTC().Format(time.RFC3339)
	}
	return &pb.Source{
		Id:     "cloud:account",
		Kind:   wire.SourceKindCloud,
		Title:  "AnyTTY Cloud",
		Health: string(list.Cloud),
		Tags:   tags,
	}
}

// endpointRows extends endpoint.list with the unified status fields. The
// historical name/label/kind/health keys stay unchanged so existing layout
// programs keep working; the new keys are additive JSON fields.
func (h *Host) endpointRows() []string {
	devices := map[string]endpoint.UnifiedDevice{}
	list, unified := h.unifiedSnapshot()
	if unified {
		for _, device := range list.Devices {
			devices[device.EndpointID] = device
		}
	}
	rows := make([]map[string]string, 0)
	seen := map[string]bool{}
	if h.endpoints != nil {
		for _, cfg := range h.endpoints.Configs() {
			seen[cfg.Name] = true
			row := map[string]string{
				"name": cfg.Name, "label": h.endpoints.Label(cfg.Name),
				"kind": cfg.KindName(), "health": h.endpoints.Health(cfg.Name),
			}
			if device, ok := devices[cfg.Name]; ok {
				addUnifiedRowFields(row, list, device)
			}
			rows = append(rows, row)
		}
	}
	for _, device := range list.Devices {
		if !unified || seen[device.EndpointID] {
			continue
		}
		row := map[string]string{
			"name": device.EndpointID, "label": device.Label,
			"kind": endpoint.KindDaemon, "health": endpoint.HealthUnknown,
		}
		addUnifiedRowFields(row, list, device)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i]["name"] < rows[j]["name"] })
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		encoded, _ := json.Marshal(row)
		out = append(out, string(encoded))
	}
	return out
}

func addUnifiedRowFields(row map[string]string, list endpoint.UnifiedDeviceList, device endpoint.UnifiedDevice) {
	status := "local"
	switch {
	case device.CloudOnly():
		status = "cloud_only"
	case device.CloudDaemon != nil:
		status = "paired"
	}
	row["status"] = status
	row["needs_account_pair"] = strconv.FormatBool(device.NeedsAccountPair)
	row["cloud_route"] = string(device.Reachability.CloudRoute)
	row["cloud_detail"] = device.CloudDetail
	row["cloud_usable"] = strconv.FormatBool(device.Reachability.CloudUsable())
	row["reachable"] = strconv.FormatBool(device.Reachability.Reachable)
	row["local"] = strconv.FormatBool(device.Reachability.Local)
	row["lan"] = strconv.FormatBool(device.Reachability.LAN)
	row["ssh"] = strconv.FormatBool(device.Reachability.SSH)
	row["cloud"] = strconv.FormatBool(device.Reachability.Cloud)
	row["account_session"] = strconv.FormatBool(list.AccountSessionAvailable)
}

func mergeSourceTags(base, extra map[string]string) map[string]string {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	merged := make(map[string]string, len(base)+len(extra))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range extra {
		merged[key] = value
	}
	return merged
}
