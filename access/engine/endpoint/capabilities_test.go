package endpoint

import (
	"testing"
)

func TestSessionCapabilitiesSatisfyRequirements(t *testing.T) {
	capabilities := SessionCapabilities{
		ReliableStreams: true, HalfClose: true, UnreliableMedia: true,
		MaxFrameBytes: 64 << 10, MaxMediaFrameBytes: 1 << 20, MaxBitrateBPS: 2_000_000,
	}
	requirements := SessionRequirements{
		ReliableStreams: true, HalfClose: true, UnreliableMedia: true,
		MinFrameBytes: 32 << 10, MinMediaFrameBytes: 512 << 10, MinBitrateBPS: 1_000_000,
	}
	if !capabilities.Satisfies(requirements) {
		t.Fatal("matching capabilities were rejected")
	}
	withoutMedia := capabilities
	withoutMedia.UnreliableMedia = false
	if withoutMedia.Satisfies(requirements) {
		t.Fatal("route without unreliable media satisfied a media requirement")
	}
	tooSmall := capabilities
	tooSmall.MaxMediaFrameBytes = 256 << 10
	if tooSmall.Satisfies(requirements) {
		t.Fatal("route below the media frame floor satisfied the requirement")
	}
	if requirements.Empty() || (SessionRequirements{}).Empty() != true {
		t.Fatal("zero requirement set was not treated as empty")
	}
}

func TestDefaultSessionCapabilitiesKeepWebRTCMediaAndUnixReliableOnly(t *testing.T) {
	if capabilities := DefaultSessionCapabilities(RouteLocalUnix); capabilities.UnreliableMedia || !capabilities.ReliableStreams {
		t.Fatalf("local default capabilities = %+v", capabilities)
	}
	for _, kind := range []RouteKind{RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC} {
		capabilities := DefaultSessionCapabilities(kind)
		if !capabilities.UnreliableMedia || !capabilities.ReliableStreams || !capabilities.HalfClose {
			t.Fatalf("%s default capabilities = %+v", kind, capabilities)
		}
	}
}

func TestRouteSelectionPlannerDesktopRequirementSkipsNonMediaSessions(t *testing.T) {
	target := capabilityPlannerEndpoint()
	requirements := SessionRequirements{ReliableStreams: true, HalfClose: true, UnreliableMedia: true}
	plan, err := (RouteSelectionPlanner{}).Plan(RouteSelectionRequest{
		Endpoint: target, Intent: ConnectIntent{Kind: "desktop"}, Generation: 21,
		SupportedRouteKinds:         []RouteKind{RouteLocalUnix, RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC},
		AvailableCredentialRefs:     []string{"grant:desktop", "ssh:desktop"},
		RouteCapabilities:           desktopRouteCapabilities(),
		RequiredSessionCapabilities: requirements,
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Generation() != 21 {
		t.Fatalf("generation = %d, want 21", plan.Generation())
	}
	groups := plan.Groups()
	if len(groups) != 1 || len(groups[0].Attempts()) != 2 {
		t.Fatalf("desktop plan groups = %#v", groups)
	}
	attempts := groups[0].Attempts()
	if attempts[0].Route.ID != "cloud" || attempts[1].Route.ID != "direct" {
		t.Fatalf("desktop attempts = %#v", attempts)
	}
	for _, attempt := range attempts {
		if attempt.Generation != 21 || attempt.RequiredCapabilities != requirements {
			t.Fatalf("attempt %#v lost generation/capability requirements", attempt)
		}
		if attempt.AttemptID != AttemptID("desktop:21:"+string(attempt.Route.ID)) {
			t.Fatalf("attempt id = %q", attempt.AttemptID)
		}
	}

	diagnostics := plan.Diagnostics()
	wantReasons := map[RouteID]RoutePlanDiagnosticReason{
		"local":     RoutePlanCapabilityMismatch,
		"ssh":       RoutePlanCapabilityMismatch,
		"tcp":       RoutePlanCapabilityMismatch,
		"websocket": RoutePlanCapabilityMismatch,
	}
	if len(diagnostics) != len(wantReasons) {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != ErrorRouteUnavailable || diagnostic.Reason != wantReasons[diagnostic.RouteID] {
			t.Fatalf("diagnostic = %#v", diagnostic)
		}
	}
}

func TestRouteSelectionPlannerCapabilityOverrideDoesNotFallback(t *testing.T) {
	target := capabilityPlannerEndpoint()
	request := RouteSelectionRequest{
		Endpoint: target, Intent: ConnectIntent{Kind: "desktop"}, RouteOverride: "ssh", Generation: 22,
		SupportedRouteKinds:         []RouteKind{RouteLocalUnix, RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC},
		AvailableCredentialRefs:     []string{"grant:desktop", "ssh:desktop"},
		RouteCapabilities:           desktopRouteCapabilities(),
		RequiredSessionCapabilities: SessionRequirements{UnreliableMedia: true},
	}
	if _, err := (RouteSelectionPlanner{}).Plan(request); !IsCode(err, ErrorRouteUnavailable) {
		t.Fatalf("non-media override error = %v, want route_unavailable", err)
	}
	request.RouteOverride = "cloud"
	plan, err := (RouteSelectionPlanner{}).Plan(request)
	if err != nil {
		t.Fatal(err)
	}
	attempts := plan.Groups()[0].Attempts()
	if len(attempts) != 1 || attempts[0].Route.ID != "cloud" {
		t.Fatalf("media override attempts = %#v", attempts)
	}
}

func TestRouteSelectionPlannerCapabilityFilterPreservesPriorityGroups(t *testing.T) {
	target := capabilityPlannerEndpoint()
	localPriority, directPriority := 10, 20
	local := target.Routes["local"]
	local.Priority = &localPriority
	target.Routes["local"] = local
	direct := target.Routes["direct"]
	direct.Priority = &directPriority
	target.Routes["direct"] = direct
	cloud := target.Routes["cloud"]
	cloud.Priority = &directPriority
	target.Routes["cloud"] = cloud
	for _, routeID := range []RouteID{"ssh", "tcp", "websocket"} {
		route := target.Routes[routeID]
		route.Enabled = false
		target.Routes[routeID] = route
	}
	plan, err := (RouteSelectionPlanner{}).Plan(RouteSelectionRequest{
		Endpoint: target, Intent: ConnectIntent{Kind: "desktop"}, Generation: 23,
		SupportedRouteKinds:         []RouteKind{RouteLocalUnix, RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC},
		AvailableCredentialRefs:     []string{"grant:desktop", "ssh:desktop"},
		RouteCapabilities:           desktopRouteCapabilities(),
		RequiredSessionCapabilities: SessionRequirements{UnreliableMedia: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	groups := plan.Groups()
	if len(groups) != 1 || *groups[0].Priority() != 20 {
		t.Fatalf("capability filtering changed priority groups: %#v", groups)
	}
	attempts := groups[0].Attempts()
	if len(attempts) != 2 || attempts[0].Route.ID != "cloud" || attempts[1].Route.ID != "direct" {
		t.Fatalf("filtered priority attempts = %#v", attempts)
	}
}

func TestRouteSelectionPlannerCloudGating(t *testing.T) {
	target := capabilityPlannerEndpoint()
	plan, err := (RouteSelectionPlanner{}).Plan(RouteSelectionRequest{
		Endpoint: target, Intent: ConnectIntent{Kind: "interactive"}, Generation: 24,
		SupportedRouteKinds:     []RouteKind{RouteLocalUnix},
		AvailableCredentialRefs: []string{"grant:desktop", "ssh:desktop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	attempts := plan.Groups()[0].Attempts()
	if len(attempts) != 1 || attempts[0].Route.ID != "local" {
		t.Fatalf("cloud-unsupported attempts = %#v", attempts)
	}
	var cloudDisabled bool
	for _, diagnostic := range plan.Diagnostics() {
		if diagnostic.RouteID == "cloud" && diagnostic.Reason == RoutePlanPlatformUnsupported {
			cloudDisabled = true
		}
	}
	if !cloudDisabled {
		t.Fatalf("cloud route was not gated by supported kinds: %#v", plan.Diagnostics())
	}

	for _, routeID := range []RouteID{"local", "direct", "ssh", "tcp", "websocket"} {
		route := target.Routes[routeID]
		route.Enabled = false
		target.Routes[routeID] = route
	}
	plan, err = (RouteSelectionPlanner{}).Plan(RouteSelectionRequest{
		Endpoint: target, Intent: ConnectIntent{Kind: "interactive"}, Generation: 25,
		SupportedRouteKinds:     []RouteKind{RouteManagedWebRTC},
		AvailableCredentialRefs: []string{"grant:desktop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	attempts = plan.Groups()[0].Attempts()
	if len(attempts) != 1 || attempts[0].Route.ID != "cloud" {
		t.Fatalf("cloud-only attempts = %#v", attempts)
	}
}

func TestEvaluateRouteAvailabilityProjectsCapabilityMismatch(t *testing.T) {
	target := capabilityPlannerEndpoint()
	availability, err := EvaluateRouteAvailability(RouteAvailabilityRequest{
		Endpoint: target, PlanningEndpoint: target,
		SupportedRouteKinds:         []RouteKind{RouteLocalUnix, RouteDirectWebRTCTCP, RouteSSHWebRTCTCP, RouteManagedWebRTC},
		AvailableCredentialRefs:     []string{"grant:desktop", "ssh:desktop"},
		RouteCapabilities:           desktopRouteCapabilities(),
		RequiredSessionCapabilities: SessionRequirements{UnreliableMedia: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	byRoute := make(map[RouteID]RouteAvailability, len(availability))
	for _, item := range availability {
		byRoute[item.RouteID] = item
	}
	for _, routeID := range []RouteID{"local", "ssh", "tcp", "websocket"} {
		if item := byRoute[routeID]; item.Available || item.Reason != RouteAvailabilityCapabilityMismatch {
			t.Fatalf("route %q availability = %#v", routeID, item)
		}
	}
	for _, routeID := range []RouteID{"direct", "cloud"} {
		if item := byRoute[routeID]; !item.Available || item.Reason != RouteAvailabilityAvailable {
			t.Fatalf("route %q availability = %#v", routeID, item)
		}
	}
}

func capabilityPlannerEndpoint() Endpoint {
	identity := DaemonIdentity{DeviceID: "device-desktop", DeviceFingerprint: "SHA256:desktop"}
	// tcp/websocket reuse existing route kinds only because Phase 4A
	// intentionally does not add parallel RouteKinds; the explicit capability
	// evidence is what the neutral planner filters.
	return Endpoint{
		ID: "desktop", Label: "Desktop", LabelSource: SourceUser, DaemonIdentity: identity, ConnectMode: ConnectOnDemand, Enabled: true,
		Routes: map[RouteID]AccessRoute{
			"local": {ID: "local", Kind: RouteLocalUnix, Enabled: true, Source: SourceLocal, PolicySource: SourceUser, Socket: "auto"},
			"direct": {
				ID: "direct", Kind: RouteDirectWebRTCTCP, Enabled: true, Source: SourceBootstrap, PolicySource: SourceUser,
				CredentialRef: "grant:desktop", SignalingAddresses: []string{"desktop:41120"}, ICETCPAddresses: []string{"desktop:41121"},
			},
			"ssh": {
				ID: "ssh", Kind: RouteSSHWebRTCTCP, Enabled: true, Source: SourceManual, PolicySource: SourceUser,
				Host: "desktop", RemoteSignalingAddress: "127.0.0.1:41120", RemoteICETCPAddress: "127.0.0.1:41121",
				CredentialRef: "grant:desktop", SSHCredentialRef: "ssh:desktop",
			},
			"tcp": {
				ID: "tcp", Kind: RouteDirectWebRTCTCP, Enabled: true, Source: SourceManual, PolicySource: SourceUser,
				CredentialRef: "grant:desktop", SignalingAddresses: []string{"tcp:41120"}, ICETCPAddresses: []string{"tcp:41121"},
			},
			"websocket": {
				ID: "websocket", Kind: RouteDirectWebRTCTCP, Enabled: true, Source: SourceManual, PolicySource: SourceUser,
				CredentialRef: "grant:desktop", SignalingAddresses: []string{"websocket:41120"}, ICETCPAddresses: []string{"websocket:41121"},
			},
			"cloud": {
				ID: "cloud", Kind: RouteManagedWebRTC, Enabled: true, Source: SourceCloud, PolicySource: SourceUser,
				TargetDeviceID: identity.DeviceID, RelayMode: RelayAuto, CredentialRef: "grant:desktop",
			},
		},
	}
}

func desktopRouteCapabilities() []RouteCapabilities {
	return []RouteCapabilities{
		{RouteID: "local", Capabilities: SessionCapabilities{ReliableStreams: true, HalfClose: true, TransportKind: "unix"}},
		{RouteID: "tcp", Capabilities: SessionCapabilities{ReliableStreams: true, HalfClose: true, TransportKind: "tcp"}},
		{RouteID: "ssh", Capabilities: SessionCapabilities{ReliableStreams: true, HalfClose: true, TransportKind: "ssh"}},
		{RouteID: "websocket", Capabilities: SessionCapabilities{ReliableStreams: true, HalfClose: true, TransportKind: "websocket"}},
		{RouteID: "direct", Capabilities: SessionCapabilities{ReliableStreams: true, HalfClose: true, UnreliableMedia: true, TransportKind: "direct"}},
		{RouteID: "cloud", Capabilities: SessionCapabilities{ReliableStreams: true, HalfClose: true, UnreliableMedia: true, TransportKind: "cloud"}},
	}
}
