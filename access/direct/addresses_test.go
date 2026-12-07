package direct

import (
	"reflect"
	"testing"
)

func TestListenerRouteUsesExplicitLiveListenerPair(t *testing.T) {
	route, err := ListenerRoute("192.0.2.10:41120", "192.0.2.11:41121")
	if err != nil {
		t.Fatal(err)
	}
	if route.GetRouteId() != "direct" || !route.GetEnabled() || route.GetDirectWebrtcTcp() == nil {
		t.Fatalf("listener route = %+v", route)
	}
	if got, want := route.GetDirectWebrtcTcp().GetSignalingAddresses(), []string{"192.0.2.10:41120"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("signaling addresses = %v, want %v", got, want)
	}
	if got, want := route.GetDirectWebrtcTcp().GetIceTcpAddresses(), []string{"192.0.2.11:41121"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ICE-TCP addresses = %v, want %v", got, want)
	}
	if got, want := route.GetDirectWebrtcTcp().GetAdvertisedAddresses(), []string{"192.0.2.10:41120", "192.0.2.11:41121"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("advertised addresses = %v, want %v", got, want)
	}
}

func TestListenerRouteExpandsWildcardListenerToPrivateLAN(t *testing.T) {
	original := PrivateLANAddresses
	PrivateLANAddresses = func() ([]string, error) { return []string{"10.0.0.7"}, nil }
	defer func() { PrivateLANAddresses = original }()

	route, err := ListenerRoute("0.0.0.0:41120", "0.0.0.0:41120")
	if err != nil {
		t.Fatal(err)
	}
	direct := route.GetDirectWebrtcTcp()
	if got, want := direct.GetSignalingAddresses(), []string{"10.0.0.7:41120"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("wildcard signaling addresses = %v, want %v", got, want)
	}
	if got, want := direct.GetIceTcpAddresses(), []string{"10.0.0.7:41120"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("wildcard ICE-TCP addresses = %v, want %v", got, want)
	}
}

func TestListenerRouteRejectsUnavailableAddresses(t *testing.T) {
	for _, pair := range [][2]string{{"", "192.0.2.10:41120"}, {"192.0.2.10:41120", ""}, {"bad", "192.0.2.10:41120"}} {
		if _, err := ListenerRoute(pair[0], pair[1]); err == nil {
			t.Fatalf("addresses %q were accepted", pair)
		}
	}
}

func TestServerLiveAddressesHidesClosedListener(t *testing.T) {
	server := &Server{signaling: "192.0.2.10:41120", ice: "192.0.2.11:41121"}
	if signaling, ice := server.LiveAddresses(); signaling == "" || ice == "" {
		t.Fatalf("live addresses = %q %q", signaling, ice)
	}
	server.closed.Store(true)
	if signaling, ice := server.LiveAddresses(); signaling != "" || ice != "" {
		t.Fatalf("closed listener advertised %q %q", signaling, ice)
	}
}
