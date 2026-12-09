//go:build cgo

package main

import "testing"

func TestAndroidProductionHostStartsWhileNetworkIsOffline(t *testing.T) {
	host, err := newAndroidProductionHost()
	if err != nil {
		t.Fatal(err)
	}
	defer host.close()
}
