//go:build !android

package main

import (
	"context"
	"net"
	"syscall"

	"github.com/anytty/anytty/access/engine/binding/localprobe"
	"github.com/anytty/anytty/proto/access/bindingpb"
)

func androidRouteControl(uint64) func(network, address string, raw syscall.RawConn) error {
	return nil
}

func dialLocalDiscoveryCandidate(ctx context.Context, candidate *bindingpb.LocalDiscoveryCandidate, address string) (net.Conn, error) {
	return localprobe.DefaultDialCandidate(ctx, candidate, address)
}
