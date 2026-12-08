package udppunch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"

	"github.com/pion/stun/v3"
)

const (
	// DefaultMaxLowPortRetries is the default number of replacement UDP sockets
	// opened when a CGNAT assigns a mapped port < 1024 (e.g. China Telecom 5G
	// CGNAT low-port blackhole).
	DefaultMaxLowPortRetries = 3

	defaultSTUNAttemptTimeout   = 1500 * time.Millisecond
	defaultSTUNRetransmitPeriod = 250 * time.Millisecond
)

// ErrLowMappedPort is returned when every STUN socket attempt receives a
// mapped UDP port < 1024 after exhausting maxLowPortRetries.
var ErrLowMappedPort = errors.New("udppunch: CGNAT assigned mapped port < 1024")

// STUNSocketResult contains a UDP PacketConn together with its STUN-discovered
// reflexive external address.
type STUNSocketResult struct {
	Conn       net.PacketConn
	MappedAddr netip.AddrPort
	RTT        time.Duration
	Attempts   int
}

// GatherSTUNSocket opens a UDP socket via openFn, queries STUN servers in
// stunAddrs to discover the external mapped address, and if mapped.Port() < 1024
// closes the bad socket and retries with a fresh socket up to maxLowPortRetries
// times (defaulting to DefaultMaxLowPortRetries = 3 when <= 0).
func GatherSTUNSocket(
	ctx context.Context,
	openFn func() (net.PacketConn, error),
	stunAddrs []*net.UDPAddr,
	maxLowPortRetries int,
) (STUNSocketResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if openFn == nil {
		return STUNSocketResult{}, errors.New("udppunch: openFn is required")
	}
	if len(stunAddrs) == 0 {
		return STUNSocketResult{}, errors.New("udppunch: at least one STUN server address is required")
	}
	if maxLowPortRetries <= 0 {
		maxLowPortRetries = DefaultMaxLowPortRetries
	}

	var lastLowPort uint16
	totalAttempts := 1 + maxLowPortRetries
	for attempt := 0; attempt < totalAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return STUNSocketResult{}, err
		}
		pc, err := openFn()
		if err != nil {
			return STUNSocketResult{}, fmt.Errorf("udppunch: open socket (attempt %d): %w", attempt+1, err)
		}

		mapped, rtt, err := querySTUNOnce(ctx, pc, stunAddrs)
		if err != nil {
			_ = pc.Close()
			return STUNSocketResult{}, err
		}

		if mapped.Port() >= 1024 {
			_ = pc.SetReadDeadline(time.Time{})
			return STUNSocketResult{
				Conn:       pc,
				MappedAddr: mapped,
				RTT:        rtt,
				Attempts:   attempt + 1,
			}, nil
		}

		lastLowPort = mapped.Port()
		_ = pc.Close()
	}

	return STUNSocketResult{}, fmt.Errorf("%w (last port=%d after %d attempts)", ErrLowMappedPort, lastLowPort, totalAttempts)
}

func querySTUNOnce(ctx context.Context, pc net.PacketConn, stunAddrs []*net.UDPAddr) (netip.AddrPort, time.Duration, error) {
	req, err := stun.Build(stun.TransactionID, stun.BindingRequest)
	if err != nil {
		return netip.AddrPort{}, 0, fmt.Errorf("udppunch: build STUN request: %w", err)
	}

	deadline := time.Now().Add(defaultSTUNAttemptTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	// Ensure context cancellation immediately interrupts any blocked ReadFrom,
	// waiting for the callback to finish before clearing the read deadline.
	watchDone := make(chan struct{})
	stopWatch := context.AfterFunc(ctx, func() {
		defer close(watchDone)
		_ = pc.SetReadDeadline(time.Unix(1, 0))
	})
	defer func() {
		if !stopWatch() {
			<-watchDone
		}
		_ = pc.SetReadDeadline(time.Time{})
	}()

	sendAll := func() error {
		var sent int
		var lastErr error
		for _, addr := range stunAddrs {
			if addr == nil {
				continue
			}
			if _, werr := pc.WriteTo(req.Raw, addr); werr != nil {
				lastErr = werr
				continue
			}
			sent++
		}
		if sent == 0 {
			if lastErr != nil {
				return fmt.Errorf("udppunch: send STUN request: %w", lastErr)
			}
			return errors.New("udppunch: no valid STUN server addresses")
		}
		return nil
	}

	sentAt := time.Now()
	if err := sendAll(); err != nil {
		return netip.AddrPort{}, 0, err
	}
	nextRetransmit := sentAt.Add(defaultSTUNRetransmitPeriod)

	buf := make([]byte, readBufferSize)
	for {
		if err := ctx.Err(); err != nil {
			return netip.AddrPort{}, 0, err
		}
		now := time.Now()
		if !now.Before(deadline) {
			return netip.AddrPort{}, 0, context.DeadlineExceeded
		}
		stepDeadline := deadline
		if nextRetransmit.Before(stepDeadline) {
			stepDeadline = nextRetransmit
		}
		if err := pc.SetReadDeadline(stepDeadline); err != nil {
			return netip.AddrPort{}, 0, err
		}

		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return netip.AddrPort{}, 0, ctxErr
			}
			if isTransientReadError(err) {
				continue
			}
			var netErr net.Error
			if errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
				now = time.Now()
				if !now.Before(deadline) {
					return netip.AddrPort{}, 0, context.DeadlineExceeded
				}
				if !now.Before(nextRetransmit) {
					sentAt = now
					_ = sendAll()
					nextRetransmit = now.Add(defaultSTUNRetransmitPeriod)
				}
				continue
			}
			return netip.AddrPort{}, 0, fmt.Errorf("udppunch: read STUN response: %w", err)
		}

		mapped, ok := parseSTUNBindingSuccess(buf[:n], req.TransactionID)
		if !ok {
			continue
		}
		rtt := time.Since(sentAt)
		if rtt < 0 {
			rtt = 0
		}
		return mapped, rtt, nil
	}
}

func parseSTUNBindingSuccess(raw []byte, txID [stun.TransactionIDSize]byte) (netip.AddrPort, bool) {
	if len(raw) < 20 {
		return netip.AddrPort{}, false
	}
	msg := &stun.Message{Raw: append([]byte(nil), raw...)}
	if err := msg.Decode(); err != nil {
		return netip.AddrPort{}, false
	}
	if msg.Type != stun.BindingSuccess || msg.TransactionID != txID {
		return netip.AddrPort{}, false
	}
	var xorAddr stun.XORMappedAddress
	if err := xorAddr.GetFrom(msg); err == nil {
		if ip, ok := netip.AddrFromSlice(xorAddr.IP); ok && xorAddr.Port > 0 && xorAddr.Port <= 65535 {
			return netip.AddrPortFrom(ip.Unmap(), uint16(xorAddr.Port)), true
		}
	}
	var mappedAddr stun.MappedAddress
	if err := mappedAddr.GetFrom(msg); err == nil {
		if ip, ok := netip.AddrFromSlice(mappedAddr.IP); ok && mappedAddr.Port > 0 && mappedAddr.Port <= 65535 {
			return netip.AddrPortFrom(ip.Unmap(), uint16(mappedAddr.Port)), true
		}
	}
	return netip.AddrPort{}, false
}
