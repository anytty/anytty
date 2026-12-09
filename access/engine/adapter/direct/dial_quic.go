//go:build !js && !wasm

package direct

import (
	"context"
	"errors"
	"net"
	"sync"
	"syscall"
	"time"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
)

const defaultDirectQUICDialTimeout = 750 * time.Millisecond

func supportsDirectQUIC() bool { return true }

func dialFirstDirectQUIC(
	ctx context.Context,
	addrs []string,
	control func(network, address string, raw syscall.RawConn) error,
) (transport.Session, string, error) {
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type dialResult struct {
		sess *quictransport.Session
		addr string
		err  error
	}
	results := make(chan dialResult, len(addrs))
	var wg sync.WaitGroup
	for _, addr := range addrs {
		addr := addr
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := quictransport.DialEphemeralWithControlContext(raceCtx, addr, nil, control)
			results <- dialResult{sess: s, addr: addr, err: err}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	var lastErr error
	for res := range results {
		if res.err == nil && res.sess != nil {
			cancel()
			go func() {
				for late := range results {
					if late.sess != nil {
						_ = late.sess.Close()
					}
				}
			}()
			return res.sess, res.addr, nil
		}
		if res.err != nil {
			lastErr = res.err
		}
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", errors.New("no reachable direct QUIC address")
}

func fillQUICConnectionSnapshot(dst *clientruntime.ConnectionSnapshot, ts transport.Session) bool {
	qs, ok := ts.(*quictransport.Session)
	if !ok || qs == nil || dst == nil {
		return false
	}
	stats := qs.ConnectionStats()
	dst.LocalProtocol = "quic"
	dst.RemoteProtocol = "quic"
	dst.LocalCandidateType = "host"
	dst.RemoteCandidateType = "host"
	dst.RoundTrip = stats.SmoothedRTT
	dst.BytesSent = stats.BytesSent
	dst.BytesReceived = stats.BytesReceived
	dst.PacketsSent = stats.PacketsSent
	dst.LossEvents = stats.PacketsLost
	if la, ok := qs.LocalAddr().(*net.UDPAddr); ok && la != nil {
		dst.LocalAddress = la.IP.String()
		dst.LocalPort = uint16(la.Port)
	}
	if ra, ok := qs.RemoteAddr().(*net.UDPAddr); ok && ra != nil {
		dst.RemoteAddress = ra.IP.String()
		dst.RemotePort = uint16(ra.Port)
	}
	return true
}
