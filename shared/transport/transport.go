package transport

import (
	"context"
	"errors"
)

var ErrListenerClosed = errors.New("transport: listener closed")

type Transport interface {
	Send(frame []byte) error
	Recv() ([]byte, error)
	Close() error
	Done() <-chan struct{}
}

// OutboundBufferReporter 是支持底层发送队列观测的可选能力。批量传输可以据此主动让出队列空间，
// 但控制协议不能依赖该值判断传输是否成功。
type OutboundBufferReporter interface {
	OutboundBufferedAmount() uint64
}

// BitrateCapHint is an optional capability implemented by transport sessions
// that traverse a rate-limited path (such as a policed Cloud UDP relay).
// Returning 0 for either method means no transport-imposed cap (LAN/P2P).
type BitrateCapHint interface {
	InitialBitrateCapBPS() int64
	MaxBitrateCapBPS() int64
}

// RelayPolicyHint is an optional capability implemented by transport sessions
// traversing a policy-gated official Cloud relay. Sessions over LAN Direct,
// P2P Direct (quic-punch-v1), or a self-hosted relay report
// RelayRestricted() == false (or do not implement RelayPolicyHint) and remain
// 100% unrestricted.
type RelayPolicyHint interface {
	RelayRestricted() bool
	AllowDesktop() bool
	AllowFileTransfer() bool
}

// MediaChannel is an optional, lossy/unordered message channel attached to the
// same authenticated peer as the reliable protocol transport. It is used for
// real-time video where retransmission and head-of-line ordering would add
// visible latency. Implementations must never silently turn it into a reliable
// second connection.
type MediaChannel interface {
	SetMessageHandler(func([]byte))
	SetCloseHandler(func())
	BufferedAmount() uint64
	Send([]byte) error
	Close() error
}

type Listener interface {
	Accept(ctx context.Context) (Transport, error)
	Close() error
	Addr() string
}
