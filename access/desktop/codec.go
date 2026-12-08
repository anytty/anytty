package desktop

import "strings"

const (
	// VideoCodecH264 is the universally supported fallback. Every desktop
	// client and endpoint must support it.
	VideoCodecH264 = "h264"
	// VideoCodecH265 is the preferred codec when both the endpoint encoder and
	// the client decoder expose hardware support.
	VideoCodecH265 = "h265"
	// VideoCodecPyroWave is the experimental intra-only LAN codec. It is not a
	// standard RTP codec; the access media session carries its complete frames.
	VideoCodecPyroWave = "pyrowave"
)

// NormalizeVideoCodec maps the spellings used by flags, SDP and client
// capability strings onto the two stable wire values. An unknown value is
// returned as an empty string so callers can reject it instead of silently
// selecting a codec the peer did not request.
func NormalizeVideoCodec(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "h264", "h.264", "avc", "avc1", "video/h264":
		return VideoCodecH264
	case "h265", "h.265", "hevc", "hvc1", "hev1", "video/h265", "video/hevc":
		return VideoCodecH265
	case "pyrowave", "pyro", "video/pyrowave":
		return VideoCodecPyroWave
	default:
		return ""
	}
}

// SelectVideoCodec negotiates one codec from the endpoint's supported list and
// the client's ordered preference list.
//
// An empty preference list is the legacy client contract: it asked for the
// original H.264 desktop stream, so keep that behavior. Otherwise the client's
// order wins (Auto sends H.265 first), and H.264 remains the final fallback if
// the endpoint has it. This is deliberately a per-session choice: changing
// codecs on a live transport track would require renegotiation and a new decoder.
func SelectVideoCodec(supported, requested []string) string {
	available := make(map[string]bool, len(supported))
	var order []string
	for _, value := range supported {
		codec := NormalizeVideoCodec(value)
		if codec == "" || available[codec] {
			continue
		}
		available[codec] = true
		order = append(order, codec)
	}
	if len(order) == 0 {
		return ""
	}
	if len(requested) == 0 {
		if available[VideoCodecH264] {
			return VideoCodecH264
		}
		return order[0]
	}
	for _, value := range requested {
		codec := NormalizeVideoCodec(value)
		if codec != "" && available[codec] {
			return codec
		}
	}
	// A client that only listed H.265 still has the baseline H.264 decoder in
	// every shipped build; falling back is safer than failing the session.
	if available[VideoCodecH264] {
		return VideoCodecH264
	}
	return order[0]
}
