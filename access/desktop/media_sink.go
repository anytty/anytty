package desktop

import (
	"context"

	"github.com/anytty/anytty/shared/transport"
)

// MediaSink is the neutral encoded-media boundary between capture/encode and
// the transport adapter. It carries complete H.264/H.265 access units (or
// future complete media frames); it never exposes RTP, SDP, DataChannel or
// Pion types. Implementations are owned by the transport adapter.
type MediaSink interface {
	// SendFrame sends one complete encoded media frame.
	SendFrame(ctx context.Context, frame transport.MediaFrame) error
	// RequestKeyframe asks the capture/encode side for a random-access frame.
	RequestKeyframe()
	// SetBitrate requests a new encoder target in bits per second.
	SetBitrate(bps int64)
	// OnTargetBitrate registers the transport target-bitrate callback.
	OnTargetBitrate(func(bps int64))
	// OnBackpressure registers the transport queue-pressure callback.
	OnBackpressure(func(congested bool))
	// Done closes when the sink is no longer usable.
	Done() <-chan struct{}
}

// OpenRequest is the authenticated access-session request for one endpoint
// desktop session. It contains capture metadata only; signaling/SDP is owned by
// the transport adapter.
type OpenRequest struct {
	ViewOnly bool
	// Optional per-session capture request. Zero fields use the endpoint
	// defaults; screen sources preserve the display aspect ratio.
	Width       int
	Height      int
	FPS         int
	BitrateKbps int
	// InitialBitrateKbps optionally caps the starting capture bitrate while
	// preserving BitrateKbps as the adaptive ceiling (e.g. starting at 5000 kbps
	// on a policed Relay link). Zero uses the endpoint's default startup cap.
	InitialBitrateKbps int
	// MaxBitrateKbps optionally enforces a transport-imposed ceiling cap in
	// kbps (e.g. 20000 kbps on a policed Relay link). Zero means no extra cap.
	MaxBitrateKbps int
	// Codecs is the client's ordered capability list (for example
	// ["h265", "h264"]). Empty is the legacy H.264-only request.
	Codecs []string
	// DisplayID selects the host display to capture. Zero keeps the legacy
	// behavior: the endpoint captures the primary display. The value is a
	// DisplayInfo.ID from a previous result.
	DisplayID uint32
}

// OpenResult is the endpoint-produced capture metadata. It deliberately has no
// SDP or signaling fields.
type OpenResult struct {
	Width    int
	Height   int
	ViewOnly bool
	// Codec is the normalized codec selected for this session.
	Codec string
	// Displays is the endpoint's display catalog at session creation time.
	// Empty means the source cannot enumerate displays (for example the test
	// pattern or an unsupported host).
	Displays []DisplayInfo
	// SelectedDisplayID is the display used by this session. Zero means the
	// source is not display-backed or the client should use the platform
	// default (legacy behavior).
	SelectedDisplayID uint32
}

// EndpointSession is the capture/encode side of one desktop session. The access
// session owns its lifetime: resource release, access revocation and session
// close must call Close.
type EndpointSession interface {
	// Start starts capture after the transport is ready. It is idempotent.
	Start(context.Context) error
	// SetViewOnly changes the endpoint-enforced input mode. An endpoint policy
	// may keep a session view-only regardless of the requested value.
	SetViewOnly(bool) error
	// Done closes when the capture pipeline has terminated.
	Done() <-chan struct{}
	// Close stops capture. It is idempotent.
	Close() error
}

// EndpointService creates capture/encode sessions for the access server.
// Implementations own capture, encoding and the platform input adapter; they
// do not own signaling or SDP.
type EndpointService interface {
	Open(context.Context, OpenRequest, MediaSink) (EndpointSession, OpenResult, error)
}
