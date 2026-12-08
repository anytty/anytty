package webrtc

import (
	"github.com/anytty/anytty/access/desktop"
	pion "github.com/pion/webrtc/v4"
)

// desktopVideoCodecMime maps the neutral desktop codec metadata to the Pion
// MIME type. This is the only place that knows the WebRTC codec spelling.
func desktopVideoCodecMime(codec string) string {
	switch desktop.NormalizeVideoCodec(codec) {
	case desktop.VideoCodecH265, desktop.VideoCodecPyroWave:
		return pion.MimeTypeH265
	default:
		return pion.MimeTypeH264
	}
}
