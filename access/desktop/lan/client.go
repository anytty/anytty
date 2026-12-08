package lan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const handshakeRetryInterval = 250 * time.Millisecond

// Dial authenticates a UDP media session against a LAN listener. The server
// address, session ID and token come from the authenticated AnyTTY control
// channel. Dial never sends the token itself; it proves possession with HMACs.
func Dial(ctx context.Context, serverAddress string, id SessionID, token []byte, cfg Config) (*Conn, error) {
	cfg = cfg.normalized()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if err := validateSessionID(id); err != nil {
		return nil, err
	}
	if err := validateToken(token); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	remote, err := net.ResolveUDPAddr("udp", serverAddress)
	if err != nil {
		return nil, fmt.Errorf("lan: resolve server address %q: %w", serverAddress, err)
	}
	if !cfg.AllowPublicNetwork && !IsLANIP(remote.IP) {
		return nil, fmt.Errorf("%w: %s", ErrNotLAN, remote.IP)
	}
	network := "udp6"
	if remote.IP.To4() != nil {
		network = "udp4"
	}
	pc, err := net.ListenUDP(network, nil)
	if err != nil {
		return nil, fmt.Errorf("lan: open local UDP socket: %w", err)
	}
	if cfg.SocketBufferBytes > 0 {
		_ = pc.SetReadBuffer(cfg.SocketBufferBytes)
		_ = pc.SetWriteBuffer(cfg.SocketBufferBytes)
	}

	keys, mtu, err := clientHandshake(ctx, pc, remote, id, token, cfg)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	_ = pc.SetReadDeadline(time.Time{})
	conn := newConn(cfg, pc, remote, mtu, keys, keys.C2S, keys.S2C, true, nil)
	conn.readWG.Add(1)
	go conn.readLoop()
	return conn, nil
}

func clientHandshake(
	ctx context.Context,
	pc *net.UDPConn,
	remote *net.UDPAddr,
	id SessionID,
	token []byte,
	cfg Config,
) (sessionKeys, int, error) {
	var zero sessionKeys
	var clientNonce [16]byte
	if _, err := io.ReadFull(cfg.Rand, clientNonce[:]); err != nil {
		return zero, 0, fmt.Errorf("lan: generate client nonce: %w", err)
	}
	hello := helloPacket{ID: id, ClientNonce: clientNonce, MTU: cfg.MTU}
	packet := appendHello(nil, hello, token)
	deadline := time.Now().Add(cfg.HandshakeTimeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	buffer := make([]byte, 2048)

	for {
		if err := ctx.Err(); err != nil {
			return zero, 0, err
		}
		now := time.Now()
		if !now.Before(deadline) {
			return zero, 0, ErrHandshakeTimeout
		}
		wait := handshakeRetryInterval
		if remaining := deadline.Sub(now); remaining < wait {
			wait = remaining
		}
		if wait <= 0 {
			return zero, 0, ErrHandshakeTimeout
		}
		_ = pc.SetReadDeadline(now.Add(wait))
		if _, err := pc.WriteTo(packet, remote); err != nil {
			if errors.Is(err, net.ErrClosed) {
				return zero, 0, ErrClosed
			}
		}

		for {
			n, from, err := pc.ReadFrom(buffer)
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return zero, 0, ErrClosed
				}
				if networkErr, ok := err.(net.Error); ok && networkErr.Timeout() {
					break
				}
				break
			}
			if from.String() != remote.String() {
				continue
			}
			received := buffer[:n]
			typ, err := packetType(received)
			if err != nil {
				continue
			}
			switch typ {
			case packetHelloAck:
				ack, err := parseHelloAck(received)
				if err != nil || ack.ID != id || ack.ClientNonce != clientNonce {
					continue
				}
				if !verifyHelloAck(ack, token) {
					continue
				}
				if ack.MTU < MinMTU || ack.MTU > cfg.MTU {
					continue
				}
				return deriveSessionKeys(token, id, clientNonce, ack.ServerNonce), ack.MTU, nil
			case packetReject:
				rejectID, rejectNonce, reason, err := parseReject(received)
				if err != nil || rejectID != id || rejectNonce != clientNonce {
					continue
				}
				return zero, 0, fmt.Errorf("%w: %s", ErrUnauthorized, rejectReason(reason))
			}
		}
		if !time.Now().Before(deadline) {
			return zero, 0, ErrHandshakeTimeout
		}
	}
}
