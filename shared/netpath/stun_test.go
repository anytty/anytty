package netpath

import (
	"net/netip"
	"testing"
)

func TestSTUNBindingRoundTripIPv4AndIPv6(t *testing.T) {
	req, txID, err := BuildSTUNBindingRequest()
	if err != nil {
		t.Fatal(err)
	}
	parsedTx, ok := ParseSTUNBindingRequest(req)
	if !ok || parsedTx != txID {
		t.Fatalf("ParseSTUNBindingRequest ok=%v txID=%x want %x", ok, parsedTx, txID)
	}

	for _, want := range []netip.AddrPort{
		netip.MustParseAddrPort("203.0.113.42:45678"),
		netip.MustParseAddrPort("[2001:db8::cafe:1234]:51234"),
	} {
		resp, err := BuildSTUNBindingSuccess(txID, want)
		if err != nil {
			t.Fatalf("BuildSTUNBindingSuccess(%s): %v", want, err)
		}
		gotTx, gotAddr, ok := ParseSTUNBindingSuccess(resp)
		if !ok || gotTx != txID || gotAddr != want {
			t.Fatalf("ParseSTUNBindingSuccess(%s) ok=%v tx=%x addr=%s", want, ok, gotTx, gotAddr)
		}
	}
}
