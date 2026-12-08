package lan

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	// DefaultMTU is the default UDP payload budget (IP/UDP headers excluded).
	// 1200 bytes keeps the datagram below typical 1500-byte Ethernet MTUs even
	// with tunnelling overhead.
	DefaultMTU = 1200
	// MinMTU and MaxMTU bound negotiation. The handshake clamps a client
	// request into this range.
	MinMTU = 576
	MaxMTU = 1400
	// DefaultMaxFrameSize matches wire.MaxFrameSize. Keeping it local avoids a
	// dependency from the transport prototype back into the control protocol.
	DefaultMaxFrameSize = 4 << 20

	defaultMaxInFlightFrames = 4
	defaultMaxInFlightBytes  = 8 << 20
	defaultMaxQueuedFrames   = 4
	defaultMaxQueuedBytes    = 16 << 20
	defaultFrameTimeout      = 250 * time.Millisecond
	defaultHandshakeTimeout  = 2 * time.Second
	defaultAcceptQueue       = 8
	defaultSocketBufferBytes = 4 << 20

	// MinTokenSize is the minimum bearer secret accepted by RegisterSession and
	// Dial. Existing access grants are much longer; the floor only catches
	// accidental empty or placeholder values.
	MinTokenSize = 16
)

// Config controls one server or client transport. Zero fields use the defaults
// above. Server MTU is the maximum a client may negotiate; client MTU is the
// requested maximum.
type Config struct {
	MTU int
	// MaxFrameSize bounds one complete PYW1 frame. Frames larger than this are
	// rejected before any reassembly buffer is allocated.
	MaxFrameSize int
	// MaxInFlightFrames and MaxInFlightBytes bound incomplete-frame memory.
	// When a new frame does not fit, the oldest incomplete frame is evicted. A
	// frame that is older than every in-flight frame is dropped instead.
	MaxInFlightFrames int
	MaxInFlightBytes  int
	// MaxQueuedFrames and MaxQueuedBytes bound complete frames waiting for
	// Receive. The queue evicts its oldest entry first.
	MaxQueuedFrames int
	MaxQueuedBytes  int
	// FrameTimeout is how long a fragment set may wait for missing fragments.
	FrameTimeout time.Duration
	// HandshakeTimeout bounds Dial's HELLO retry loop.
	HandshakeTimeout time.Duration
	// AcceptQueue is the number of completed handshakes buffered for Accept.
	AcceptQueue int
	// SocketBufferBytes is a best-effort SO_RCVBUF/SO_SNDBUF request. The
	// operating system may clamp it.
	SocketBufferBytes int
	// AllowPublicNetwork disables the private/LAN address gate. Tests and
	// explicitly trusted deployments only.
	AllowPublicNetwork bool
	// Now and Rand are injection points for deterministic tests.
	Now  func() time.Time
	Rand io.Reader
}

func (config Config) normalized() Config {
	if config.MTU == 0 {
		config.MTU = DefaultMTU
	}
	if config.MTU < MinMTU {
		config.MTU = MinMTU
	}
	if config.MTU > MaxMTU {
		config.MTU = MaxMTU
	}
	if config.MaxFrameSize == 0 {
		config.MaxFrameSize = DefaultMaxFrameSize
	}
	if config.MaxInFlightFrames == 0 {
		config.MaxInFlightFrames = defaultMaxInFlightFrames
	}
	if config.MaxInFlightBytes == 0 {
		config.MaxInFlightBytes = defaultMaxInFlightBytes
	}
	if config.MaxQueuedFrames == 0 {
		config.MaxQueuedFrames = defaultMaxQueuedFrames
	}
	if config.MaxQueuedBytes == 0 {
		config.MaxQueuedBytes = defaultMaxQueuedBytes
	}
	if config.FrameTimeout == 0 {
		config.FrameTimeout = defaultFrameTimeout
	}
	if config.HandshakeTimeout == 0 {
		config.HandshakeTimeout = defaultHandshakeTimeout
	}
	if config.AcceptQueue == 0 {
		config.AcceptQueue = defaultAcceptQueue
	}
	if config.SocketBufferBytes == 0 {
		config.SocketBufferBytes = defaultSocketBufferBytes
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	if config.Rand == nil {
		config.Rand = rand.Reader
	}
	return config
}

func (config Config) validate() error {
	switch {
	case config.MTU < MinMTU || config.MTU > MaxMTU:
		return fmt.Errorf("%w: MTU %d outside [%d,%d]", ErrInvalidConfig, config.MTU, MinMTU, MaxMTU)
	case config.MaxFrameSize <= 0:
		return fmt.Errorf("%w: MaxFrameSize must be positive", ErrInvalidConfig)
	case config.MaxInFlightFrames <= 0:
		return fmt.Errorf("%w: MaxInFlightFrames must be positive", ErrInvalidConfig)
	case config.MaxInFlightBytes < config.MaxFrameSize:
		return fmt.Errorf("%w: MaxInFlightBytes must be at least MaxFrameSize", ErrInvalidConfig)
	case config.MaxQueuedFrames <= 0:
		return fmt.Errorf("%w: MaxQueuedFrames must be positive", ErrInvalidConfig)
	case config.MaxQueuedBytes < config.MaxFrameSize:
		return fmt.Errorf("%w: MaxQueuedBytes must be at least MaxFrameSize", ErrInvalidConfig)
	case config.FrameTimeout <= 0:
		return fmt.Errorf("%w: FrameTimeout must be positive", ErrInvalidConfig)
	case config.HandshakeTimeout <= 0:
		return fmt.Errorf("%w: HandshakeTimeout must be positive", ErrInvalidConfig)
	case config.AcceptQueue <= 0:
		return fmt.Errorf("%w: AcceptQueue must be positive", ErrInvalidConfig)
	case config.SocketBufferBytes < 0:
		return fmt.Errorf("%w: SocketBufferBytes must not be negative", ErrInvalidConfig)
	}
	if config.MaxFrameSize > int(^uint32(0)) {
		return fmt.Errorf("%w: MaxFrameSize does not fit the wire field", ErrInvalidConfig)
	}
	return nil
}

var (
	// ErrInvalidConfig reports a configuration that cannot be normalized into a
	// safe transport.
	ErrInvalidConfig = errors.New("lan: invalid configuration")
	// ErrClosed reports a closed Conn or Server.
	ErrClosed = errors.New("lan: transport closed")
	// ErrFrameTooLarge reports a frame that cannot fit MaxFrameSize or one
	// packet's negotiated payload budget.
	ErrFrameTooLarge = errors.New("lan: frame too large")
	// ErrNotLAN reports a peer address outside the private/LAN gate.
	ErrNotLAN = errors.New("lan: peer is not on a private LAN")
	// ErrUnauthorized reports a failed session lookup or handshake proof.
	ErrUnauthorized = errors.New("lan: session authentication failed")
	// ErrHandshakeTimeout reports that no authenticated peer answered.
	ErrHandshakeTimeout = errors.New("lan: handshake timed out")
	// ErrSessionExists reports a duplicate active registration.
	ErrSessionExists = errors.New("lan: session is already registered")
	// ErrMalformed reports a packet that does not match the wire format.
	ErrMalformed = errors.New("lan: malformed packet")
	// ErrAuthentication reports a failed per-datagram MAC.
	ErrAuthentication = errors.New("lan: packet authentication failed")
	// ErrPacketTooLarge reports a datagram larger than the negotiated MTU.
	ErrPacketTooLarge = errors.New("lan: packet exceeds negotiated MTU")
)
