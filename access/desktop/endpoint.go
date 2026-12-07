package desktop

import (
	"context"
	"errors"
)

var (
	// ErrEndpointBusy means the endpoint already owns an active desktop peer.
	// The first release intentionally allows one capture/input session.
	ErrEndpointBusy = errors.New("desktop: endpoint already has an active desktop session")
	// ErrEndpointUnavailable means the endpoint desktop service is not configured
	// or cannot start the requested capture source.
	ErrEndpointUnavailable = errors.New("desktop: endpoint desktop service is unavailable")
)

// DisplayInfo describes one capturable host display. ID is a platform display
// identifier (CGDirectDisplayID on macOS); zero means "let the endpoint choose
// the primary display". Width/Height are point bounds used for input mapping;
// PixelWidth/PixelHeight are the capture aspect used for the video size.
type DisplayInfo struct {
	ID          uint32  `json:"id"`
	Name        string  `json:"name"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	PixelWidth  int     `json:"pixelWidth"`
	PixelHeight int     `json:"pixelHeight"`
	Primary     bool    `json:"primary"`
	Scale       float64 `json:"scale"`
}

// StreamSink is the access-session media sink for the unified desktop stream.
// The endpoint owns capture/encode and writes encoded access units to the same
// authenticated transport used by terminal/file resources.
type StreamSink interface {
	// SendVideo sends one encoded Annex-B access unit (H.264/H.265).
	SendVideo([]byte) error
	// SendControl sends a host-to-client desktop control message (for example
	// cursor artwork). It shares the same stream as video.
	SendControl([]byte) error
	// SendAudio sends one encoded/audio payload. Current Windows capture is
	// video-only; implementations may drop this when audio is disabled.
	SendAudio([]byte) error
	// Done closes when the access session/resource is no longer usable.
	Done() <-chan struct{}
}

// EndpointOpenRequest is the authenticated access-session request for one
// endpoint desktop peer. ViewOnly is the client's initial UI mode; the
// endpoint may force it to view-only.
type EndpointOpenRequest struct {
	ViewOnly bool
	// StreamSink enables the access-session media path. When set, the endpoint
	// does not create a second WebRTC peer; it writes encoded video to this sink.
	StreamSink StreamSink
	// Optional per-session capture request. Zero fields use the endpoint
	// defaults; screen sources preserve the display aspect ratio.
	Width       int
	Height      int
	FPS         int
	BitrateKbps int
	// Codecs is the client's ordered capability list (for example
	// ["h265", "h264"]). Empty is the legacy H.264-only request.
	Codecs []string
	// DisplayID selects the host display to capture. Zero keeps the legacy
	// behavior: the endpoint captures the primary display. The value is a
	// DisplayInfo.ID from a previous offer.
	DisplayID uint32
}

// EndpointOffer is the endpoint-produced SDP offer and capture metadata.
type EndpointOffer struct {
	SDP      string
	Width    int
	Height   int
	ViewOnly bool
	// Codec is the normalized codec selected for this SDP offer.
	Codec string
	// Displays is the endpoint's display catalog at offer creation time.
	// Empty means the source cannot enumerate displays (for example the test
	// pattern or an unsupported host).
	Displays []DisplayInfo
	// SelectedDisplayID is the display used by this offer. Zero means the
	// source is not display-backed or the client should use the platform
	// default (legacy behavior).
	SelectedDisplayID uint32
}

// EndpointSession is the endpoint side of one desktop peer. The access session
// owns its lifetime: resource release, access revocation and session close must
// call Close.
type EndpointSession interface {
	// SetAnswer applies the client SDP answer and starts capture after the peer
	// has a bound video sender.
	SetAnswer(context.Context, string) error
	// SetViewOnly changes the endpoint-enforced input mode. An endpoint policy
	// may keep a session view-only regardless of the requested value.
	SetViewOnly(bool) error
	// Done closes when the peer or capture pipeline has terminated.
	Done() <-chan struct{}
	// Close stops capture and tears down the Pion peer. It is idempotent.
	Close() error
}

// EndpointInput is implemented by stream-backed endpoint sessions. The access
// resource forwards reverse input frames through this method.
type EndpointInput interface {
	HandleInput([]byte)
}

// EndpointCongestion is optionally implemented by stream-backed endpoint
// sessions so the access transport can request recovery keyframes and signal
// SCTP/DataChannel send backpressure for dynamic bitrate adaptation.
type EndpointCongestion interface {
	RequestKeyframe()
	ReportTransportBackpressure(congested bool)
}

// EndpointService creates desktop peers for the access server. Implementations
// own capture, encoding and the platform input adapter.
type EndpointService interface {
	Open(context.Context, EndpointOpenRequest) (EndpointSession, EndpointOffer, error)
}
