package desktop

import "errors"

var (
	// ErrEndpointBusy means the endpoint already owns an active desktop session.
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

// EndpointInput is implemented by stream-backed endpoint sessions. The access
// resource forwards reverse input frames through this method.
type EndpointInput interface {
	HandleInput([]byte)
}

// EndpointCongestion is optionally implemented by endpoint sessions so the
// access transport can request recovery keyframes and signal transport
// backpressure for dynamic bitrate adaptation.
type EndpointCongestion interface {
	RequestKeyframe()
	ReportTransportBackpressure(congested bool)
}
