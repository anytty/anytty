//go:build cgo

package main

import "testing"

func TestIOSProductionHostStartsCleanly(t *testing.T) {
	host, err := newIOSProductionHost()
	if err != nil {
		t.Fatal(err)
	}
	defer host.close()
}
