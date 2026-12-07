package main

import (
	"strings"
	"testing"

	wire "github.com/anytty/anytty/proto/ui"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

func unifiedEndpointSource(id, title, status string, needsPair bool, tags map[string]string) *pb.Source {
	merged := map[string]string{
		wire.SourceTagDeviceStatus:           status,
		wire.SourceTagDeviceNeedsAccountPair: boolString(needsPair),
	}
	for key, value := range tags {
		merged[key] = value
	}
	return &pb.Source{
		Id:       "endpoint:" + id,
		Kind:     wire.SourceKindEndpoint,
		Title:    title,
		Endpoint: id,
		Health:   "unknown",
		Tags:     merged,
	}
}

func unifiedCloudSource(route, detail string, tags map[string]string) *pb.Source {
	merged := map[string]string{
		wire.SourceTagCloudRoute:          route,
		wire.SourceTagCloudDetail:         detail,
		wire.SourceTagCloudAccountSession: boolString(route != "unauthenticated"),
	}
	for key, value := range tags {
		merged[key] = value
	}
	return &pb.Source{
		Id:     "cloud:account",
		Kind:   wire.SourceKindCloud,
		Title:  "AnyTTY Cloud",
		Health: route,
		Tags:   merged,
	}
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func pickerItemIndex(items []pickerItem, endpointID string) int {
	for i, item := range items {
		if item.source != nil && item.source.GetEndpoint() == endpointID {
			return i
		}
	}
	return -1
}

// T1 UI: unauthenticated mode shows local/paired/account devices in the same
// picker, marks the Cloud-only row as needing pairing, and renders a subdued
// hint without a login wall or blocking prompt.
func TestShellUnauthenticatedShowsLocalAndAccountDevices(t *testing.T) {
	m := newModel()
	m.hello(&pb.Hello{ViewId: "view:local:1", Epoch: 1, Cols: 120, Rows: 32})
	m.sourcesEvent([]*pb.Source{
		terminalSource("terminal:local:main", "main", false),
		unifiedEndpointSource("desk", "Desk", "local", false, map[string]string{
			wire.SourceTagDeviceReachable: "true", wire.SourceTagDeviceLocal: "true",
		}),
		unifiedEndpointSource("studio", "Studio", "paired", false, map[string]string{
			wire.SourceTagDeviceReachable: "true", wire.SourceTagDeviceLocal: "true",
		}),
		unifiedEndpointSource("cloud-one", "Cloud One", "cloud_only", true, map[string]string{
			wire.SourceTagDeviceCloudRoute: "unauthenticated",
		}),
		unifiedCloudSource("unauthenticated", "Not signed in to AnyTTY Cloud; sign-in is optional.", nil),
	})
	items := m.pickerItems()
	if index := pickerItemIndex(items, "cloud-one"); index < 0 {
		t.Fatalf("Cloud-only device missing from picker: %+v", items)
	} else if !strings.Contains(items[index].info, "pair on connect") {
		t.Fatalf("Cloud-only row info = %q, want a pairing marker", items[index].info)
	}
	for _, id := range []string{"desk", "studio"} {
		if index := pickerItemIndex(items, id); index < 0 {
			t.Fatalf("local/paired device %q missing from picker: %+v", id, items)
		}
	}
	if m.cloud == nil || m.cloud.route != "unauthenticated" {
		t.Fatalf("cloud status = %+v, want unauthenticated", m.cloud)
	}
	line := m.footerLine()
	if strings.Contains(strings.ToLower(line), "cloud") || strings.Contains(strings.ToLower(line), "login") {
		t.Fatalf("footer = %q, unauthenticated Local-First mode must stay free of Cloud/login noise", line)
	}
	if m.mode == modePrompt || m.mode == modeHelp {
		t.Fatalf("unauthenticated startup opened a blocking mode: %v", m.mode)
	}
}

// T4 UI: quota/degraded/subscription states stay in the footer as route-only
// warnings while every local endpoint remains listed.
func TestShellCloudDegradationDoesNotHideLocalEndpoints(t *testing.T) {
	tests := []struct {
		route string
		want  string
	}{
		{"quota_limited", "Cloud quota reached"},
		{"subscription_inactive", "Cloud subscription inactive"},
		{"degraded", "Cloud route degraded"},
	}
	for _, test := range tests {
		t.Run(test.route, func(t *testing.T) {
			m := newModel()
			m.hello(&pb.Hello{ViewId: "view:local:1", Epoch: 1, Cols: 120, Rows: 32})
			m.sourcesEvent([]*pb.Source{
				terminalSource("terminal:local:main", "main", false),
				unifiedEndpointSource("desk", "Desk", "local", false, map[string]string{
					wire.SourceTagDeviceReachable: "true", wire.SourceTagDeviceLocal: "true",
				}),
				unifiedEndpointSource("lan", "LAN", "paired", false, map[string]string{
					wire.SourceTagDeviceReachable: "true", wire.SourceTagDeviceLAN: "true",
				}),
				unifiedEndpointSource("ssh", "SSH", "paired", false, map[string]string{
					wire.SourceTagDeviceReachable: "true", wire.SourceTagDeviceSSH: "true",
				}),
				unifiedCloudSource(test.route, "route detail", nil),
			})
			items := m.pickerItems()
			for _, id := range []string{"desk", "lan", "ssh"} {
				if index := pickerItemIndex(items, id); index < 0 {
					t.Fatalf("local endpoint %q disappeared in %s: %+v", id, test.route, items)
				}
			}
			line := m.footerLine()
			if !strings.Contains(line, test.want) || !strings.Contains(line, "local/SSH active") {
				t.Fatalf("footer = %q, want %q with a fallback note", line, test.want)
			}
			if !strings.Contains(line, "route detail") {
				t.Fatalf("footer = %q, want the degraded detail surfaced", line)
			}
		})
	}
}

// T3 UI: selecting a Cloud-only row emits endpoint.pair first; the successful
// response continues with the standard terminal.create, and the second
// selection uses terminal.create directly (no second Pair).
func TestShellPairOnCloudDeviceThenStandardCreate(t *testing.T) {
	m := newModel()
	fake := &fakeEmitter{epoch: 1}
	p := newProgram(m, fake)
	p.onHello(&pb.Hello{ViewId: "view:local:1", Epoch: 1, Cols: 120, Rows: 32})
	p.onSources([]*pb.Source{
		unifiedEndpointSource("cloud-one", "Cloud One", "cloud_only", true, nil),
		unifiedCloudSource("ready", "", nil),
	})
	index := pickerItemIndex(m.pickerItems(), "cloud-one")
	if index < 0 {
		t.Fatalf("Cloud-only row missing: %+v", m.pickerItems())
	}
	m.pickerIdx = index
	p.onKey(&pb.KeyEvent{Id: "ev-1", Key: "enter"})
	if len(fake.emits) != 1 || fake.emits[0].method != "endpoint.pair" {
		t.Fatalf("selection emits = %+v, want endpoint.pair", fake.emits)
	}
	fake.answer(t, 0, &pb.Response{RequestId: 1, Epoch: 1, Ok: true, Data: &pb.MethodData{Endpoint: "cloud-one"}})
	if len(fake.emits) != 2 || fake.emits[1].method != "terminal.create" {
		t.Fatalf("pair follow-up emits = %+v, want terminal.create", fake.emits)
	}
	if got := fake.emits[1].params.GetEndpoint(); got != "cloud-one" {
		t.Fatalf("follow-up endpoint = %q", got)
	}
	fake.answer(t, 1, &pb.Response{RequestId: 2, Epoch: 1, Ok: true, Data: &pb.MethodData{Endpoint: "cloud-one", Id: "term-1"}})
	if got := m.focusSlot().sourceID; got != "terminal:cloud-one:term-1" {
		t.Fatalf("bound source = %q", got)
	}

	// Once the host republishes the paired endpoint, the next selection goes
	// straight to terminal.create.
	p.onSources([]*pb.Source{
		unifiedEndpointSource("cloud-one", "Cloud One", "paired", false, nil),
		unifiedCloudSource("ready", "", nil),
	})
	m.mode = modePicker
	m.pickerIdx = pickerItemIndex(m.pickerItems(), "cloud-one")
	before := len(fake.emits)
	p.onKey(&pb.KeyEvent{Id: "ev-2", Key: "enter"})
	if len(fake.emits) != before+1 || fake.emits[len(fake.emits)-1].method != "terminal.create" {
		t.Fatalf("paired selection emits = %+v, want terminal.create only", fake.emits[before:])
	}
}
