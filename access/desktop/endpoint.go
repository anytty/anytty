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

// EndpointOpenRequest is the authenticated access-session request for one
// endpoint desktop peer. ViewOnly is the client's initial UI mode; the
// endpoint may force it to view-only.
type EndpointOpenRequest struct {
	ViewOnly bool
	// Optional per-session capture request. Zero fields use the endpoint
	// defaults; screen sources preserve the display aspect ratio.
	Width       int
	Height      int
	FPS         int
	BitrateKbps int
	// Codecs is the client's ordered capability list (for example
	// ["h265", "h264"]). Empty is the legacy H.264-only request.
	Codecs []string
}

// EndpointOffer is the endpoint-produced SDP offer and capture metadata.
type EndpointOffer struct {
	SDP      string
	Width    int
	Height   int
	ViewOnly bool
	// Codec is the normalized codec selected for this SDP offer.
	Codec string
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

// EndpointService creates desktop peers for the access server. Implementations
// own capture, encoding and the platform input adapter.
type EndpointService interface {
	Open(context.Context, EndpointOpenRequest) (EndpointSession, EndpointOffer, error)
}
