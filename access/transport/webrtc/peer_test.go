package webrtc

import (
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/wire"
	pion "github.com/pion/webrtc/v4"
)

func TestNewPeerConnectionWithLoggerAcceptsOwnedLogger(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	peer, err := NewPeerConnectionWithLogger(pion.Configuration{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestProductionPionAPIAdvertisesEncodedFrameLimit(t *testing.T) {
	peer, err := newPeerConnectionAPI(pion.SettingEngine{}).NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if _, err := peer.CreateDataChannel("protocol", nil); err != nil {
		t.Fatal(err)
	}
	offer, err := peer.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("a=max-message-size:%d\r\n", wire.MaxEncodedFrameSize)
	if !strings.Contains(offer.SDP, want) {
		t.Fatalf("production Pion offer does not contain %q", want)
	}
}

func TestContainsLoopbackTURNOnlyAcceptsExplicitLoopbackRelay(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{name: "ipv4", url: "turn:127.0.0.1:3478?transport=udp", want: true},
		{name: "localhost", url: "turn:localhost:3478?transport=udp", want: true},
		{name: "public relay", url: "turn:relay.example.test:3478?transport=udp", want: false},
		{name: "loopback stun", url: "stun:127.0.0.1:3478", want: false},
		{name: "malformed", url: "turn:not-an-address", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := containsLoopbackTURN([]pion.ICEServer{{URLs: []string{test.url}}})
			if got != test.want {
				t.Fatalf("containsLoopbackTURN(%q) = %t, want %t", test.url, got, test.want)
			}
		})
	}
}

func TestApplyDirectICEAcceptanceMinWait(t *testing.T) {
	readDurationField := func(settings pion.SettingEngine, name string) (time.Duration, bool) {
		field := reflect.ValueOf(settings).FieldByName("timeout").FieldByName(name)
		if !field.IsValid() || field.IsNil() {
			return 0, false
		}
		return time.Duration(field.Elem().Int()), true
	}

	// Nil safety
	ApplyDirectICEAcceptanceMinWait(nil, pion.ICETransportPolicyAll)

	t.Run("ICETransportPolicyAll configures 0ms/50ms/100ms and leaves relay unset", func(t *testing.T) {
		var settings pion.SettingEngine
		ApplyDirectICEAcceptanceMinWait(&settings, pion.ICETransportPolicyAll)

		if got, ok := readDurationField(settings, "ICEHostAcceptanceMinWait"); !ok || got != 0 {
			t.Fatalf("ICEHostAcceptanceMinWait = (%v, %t), want (0s, true)", got, ok)
		}
		if got, ok := readDurationField(settings, "ICESrflxAcceptanceMinWait"); !ok || got != 50*time.Millisecond {
			t.Fatalf("ICESrflxAcceptanceMinWait = (%v, %t), want (50ms, true)", got, ok)
		}
		if got, ok := readDurationField(settings, "ICEPrflxAcceptanceMinWait"); !ok || got != 100*time.Millisecond {
			t.Fatalf("ICEPrflxAcceptanceMinWait = (%v, %t), want (100ms, true)", got, ok)
		}
		if got, ok := readDurationField(settings, "ICERelayAcceptanceMinWait"); ok {
			t.Fatalf("ICERelayAcceptanceMinWait = (%v, true), want unset", got)
		}
	})

	t.Run("ICETransportPolicyRelay leaves all acceptance waits untouched", func(t *testing.T) {
		var settings pion.SettingEngine
		ApplyDirectICEAcceptanceMinWait(&settings, pion.ICETransportPolicyRelay)

		for _, name := range []string{
			"ICEHostAcceptanceMinWait",
			"ICESrflxAcceptanceMinWait",
			"ICEPrflxAcceptanceMinWait",
			"ICERelayAcceptanceMinWait",
		} {
			if got, ok := readDurationField(settings, name); ok {
				t.Fatalf("%s = (%v, true), want unset for RelayOnly", name, got)
			}
		}
	})
}
