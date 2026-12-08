// Package lan implements an experimental direct LAN video transport for
// PyroWave desktop streams.
//
// Status: experimental and deliberately not wired into the production desktop
// path. Production keeps the authenticated WebRTC media DataChannel as the
// default; measurements in access/docs/PYROWAVE_MEDIA_DATACHANNEL.md show that
// Pion's SCTP DataChannel tops out around 50 Mbps on the current loopback
// harness, so this package remains a framing/authentication/bounded-reassembly
// reference rather than a proposed primary transport.
//
// The production desktop media path currently carries complete PYW1 frames as
// lossy DataChannel messages on the authenticated WebRTC peer. That path is
// fine for H.264/H.265 and moderate bitrates, but a 200-500 Mbps intra-only
// PyroWave stream should not depend on SCTP/DataChannel or a cloud relay. This
// package is a self-contained UDP prototype:
//
//   - PYW1 frames are split into MTU-sized fragments. Every fragment carries a
//     frame ID, a datagram sequence number, fragment index/count and the total
//     frame length. The last fragment may be shorter than the MTU payload.
//   - A bounded reassembler reassembles complete frames. Incomplete frames are
//     dropped on timeout or when the in-flight budget is exhausted. Because
//     PyroWave is intra-only, the next complete frame is independently
//     decodable; recovery never waits for a keyframe.
//   - Complete frames enter a bounded receive queue. When the queue is full the
//     oldest frame is evicted so latency does not grow without bound.
//   - A token-authenticated handshake binds one UDP 4-tuple to a session ID
//     supplied by the authenticated AnyTTY access session. Every video datagram
//     carries a truncated HMAC-SHA256 tag, so a host on the same LAN cannot
//     inject video without the session token.
//   - Dial, Listen and Select reject non-private/link-local/loopback peers
//     unless AllowPublicNetwork is explicitly enabled for tests. Select is the
//     capability gate that keeps the new transport off WAN paths and falls back
//     to the existing access media stream.
//
// The package deliberately does not replace or modify the existing media
// DataChannel. See INTEGRATION.md for the exact hook points.
package lan
