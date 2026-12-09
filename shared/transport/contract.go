package transport

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Stable errors returned by the Session/MessageStream contract. Adapters may
// wrap them; callers must use errors.Is.
var (
	ErrSessionClosed         = errors.New("transport: session closed")
	ErrStreamClosed          = errors.New("transport: stream closed")
	ErrStreamReset           = errors.New("transport: stream reset")
	ErrFrameTooLarge         = errors.New("transport: frame too large")
	ErrMediaUnsupported      = errors.New("transport: media unsupported")
	ErrBackpressure          = errors.New("transport: send backpressure timeout")
	ErrReceiveQueueExhausted = errors.New("transport: receive queue exhausted")
)

// Priority classifies outbound wire frames so control traffic never waits
// behind bulk transfers or droppable media frames.
type Priority int

const (
	PriorityControl Priority = iota
	PriorityNormal
	PriorityBulk
	PriorityMedia
)

// CloseReason is the stable reason carried by Session.CloseWithReason and
// access TypeSessionClose. It is intentionally transport-neutral.
type CloseReason uint8

const (
	// CloseReasonUnspecified is the zero value while the Session is open or
	// when a peer vanished without a reason. It is not a terminal reason.
	CloseReasonUnspecified CloseReason = iota
	CloseReasonNormal
	CloseReasonAuthRevoked
	CloseReasonAuthExpired
	CloseReasonEphemeralEnded
	CloseReasonHostDenied
)

// String returns the stable diagnostic label.
func (reason CloseReason) String() string {
	switch reason {
	case CloseReasonNormal:
		return "normal"
	case CloseReasonAuthRevoked:
		return "auth_revoked"
	case CloseReasonAuthExpired:
		return "auth_expired"
	case CloseReasonEphemeralEnded:
		return "ephemeral_ended"
	case CloseReasonHostDenied:
		return "host_denied"
	default:
		return "unspecified"
	}
}

// Terminal reports whether a client must not auto-reconnect after this reason.
func (reason CloseReason) Terminal() bool {
	switch reason {
	case CloseReasonAuthRevoked, CloseReasonAuthExpired, CloseReasonEphemeralEnded, CloseReasonHostDenied:
		return true
	default:
		return false
	}
}

// ChannelBinding is the adapter's proof of the actual secure channel. It is
// converted to shared/remoteauth.ChannelBinding at the auth boundary; no
// SDP/ICE/Cloud type may construct it.
type ChannelBinding struct {
	Kind ChannelBindingKind
	Hash [32]byte
}

type ChannelBindingKind string

const (
	ChannelBindingDTLSCertSHA256 ChannelBindingKind = "dtls-cert-sha256"
	ChannelBindingTLSExporter    ChannelBindingKind = "tls-exporter"
	ChannelBindingSSHHostKey     ChannelBindingKind = "ssh-host-key"
	ChannelBindingLocalUnix      ChannelBindingKind = "local-unix"
)

// Validate rejects an empty or unknown kind and an all-zero hash.
func (binding ChannelBinding) Validate() error {
	switch binding.Kind {
	case ChannelBindingDTLSCertSHA256, ChannelBindingTLSExporter, ChannelBindingSSHHostKey, ChannelBindingLocalUnix:
	default:
		return fmt.Errorf("transport: invalid channel binding kind %q", binding.Kind)
	}
	if binding.Hash == ([32]byte{}) {
		return errors.New("transport: channel binding hash is zero")
	}
	return nil
}

type Capabilities struct {
	ProtocolVersion uint16

	ReliableStreams bool
	UnreliableMedia bool
	Datagrams       bool
	HalfClose       bool
	Relay           bool
	WebTransport    bool

	MaxFrameBytes      int
	MaxMediaFrameBytes int
	MaxBitrateBPS      int64

	// Diagnostic only; must not drive business branches.
	TransportKind string
}

type StreamSpec struct {
	StreamID     string
	ResourceKind string
	OpaqueToken  []byte
	Priority     int
	Metadata     map[string]string
}

type MediaSpec struct {
	Track         MediaTrack
	Codec         string
	MaxFrameBytes int
	BitrateBPS    int64
}

type DialSpec struct {
	Network   string
	Address   string
	Transport string
	Metadata  map[string]string
}

type ListenSpec struct {
	Network   string
	Address   string
	Transport string
	Metadata  map[string]string
}

type Adapter interface {
	Dial(ctx context.Context, spec DialSpec) (Session, error)
	Listen(ctx context.Context, spec ListenSpec) (SessionListener, error)
}

// SessionListener is new; the existing Listener stays for legacy Transport.
type SessionListener interface {
	AcceptSession(ctx context.Context) (Session, error)
	Addr() string
	Close() error
}

// Session is the transport-neutral, multiplexed connection contract. It is
// intentionally NOT a Transport: the legacy raw Transport and the new Session
// are mutually exclusive on one connection, and Session must not expose a
// competing raw Send/Recv reader.
type Session interface {
	Capabilities() Capabilities

	OpenStream(ctx context.Context, spec StreamSpec) (MessageStream, error)
	AcceptStream(ctx context.Context) (MessageStream, error)

	OpenMedia(ctx context.Context, spec MediaSpec) (MediaSession, error)
	AcceptMedia(ctx context.Context) (MediaSession, error)

	PeerBinding() (ChannelBinding, error)
	Stats() Stats

	// CloseWithReason terminates the whole session, all streams and media.
	CloseWithReason(reason CloseReason) error

	// Close is equivalent to CloseWithReason(CloseReasonNormal), satisfying
	// io.Closer for lifecycle owners. It must be idempotent.
	Close() error

	// CloseReason returns Unspecified while open and the terminal reason after
	// Done() fires. It never invents a reason for an ungraceful peer vanish.
	CloseReason() CloseReason

	// Done closes after the session is fully terminated.
	Done() <-chan struct{}
}

// ReasonedCloser lets legacy transports opt into reason-aware close without
// changing the Transport interface.
type ReasonedCloser interface {
	CloseWithReason(reason CloseReason) error
}

type MessageStream interface {
	// Spec returns the immutable StreamSpec supplied by the opener, including
	// OpaqueToken and ResourceKind recovered from the stream open frame.
	Spec() StreamSpec

	// Send/Recv transport 100% opaque application messages. No wire header,
	// uint16 channel, SDP, ICE, DataChannel or QUIC type is visible here.
	Send(ctx context.Context, frame []byte) error
	Recv(ctx context.Context) ([]byte, error)

	// CloseWrite half-closes the logical stream; the peer drains already-sent
	// frames then observes EOF. It must not close other streams or the Session.
	CloseWrite() error

	// Reset aborts this logical stream with ErrStreamReset (or a wrapped stable
	// error); it must not look like a normal EOF.
	Reset(error) error

	Close() error
}

type MediaTrack uint8

const (
	MediaTrackVideo MediaTrack = iota + 1
	MediaTrackAudio
	MediaTrackCursor
)

type MediaFrame struct {
	Track      MediaTrack
	FrameID    uint64
	Codec      string
	IsKeyframe bool
	Flags      uint32
	Timestamp  time.Time
	Data       []byte // complete PYW1 or complete Annex-B access unit
}

type MediaSession interface {
	SendFrame(ctx context.Context, frame MediaFrame) error
	RecvFrame(ctx context.Context) (MediaFrame, error)

	RequestKeyframe()
	SetBitrate(bps int64)
	OnTargetBitrate(func(bps int64))
	OnBackpressure(func(congested bool))

	Stats() MediaStats
	Close() error
}

type Stats struct {
	Route      string
	Transport  string
	RTT        time.Duration
	Loss       float64
	BitrateBPS int64
	FPS        float64
	EncodeMS   float64
	DecodeMS   float64
	QueueBytes uint64
	Reason     string // last fallback/close diagnostic
}

type MediaStats struct {
	FramesSent       uint64
	FramesDropped    uint64
	KeyframesSent    uint64
	KeyframesRecv    uint64
	QueueBytes       uint64
	TargetBitrateBPS int64
	LastFrameID      uint64
}
