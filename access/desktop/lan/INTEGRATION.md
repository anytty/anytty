# Direct LAN media prototype — integration notes (experimental)

**Status: not wired, not the primary path.** The production desktop media path
remains the authenticated WebRTC media DataChannel. This package was built as an
isolated experiment for PyroWave (intra-only PYW1 frames) and is retained only
as a framing/authentication/bounded-reassembly reference. Do not enable it in
the UI until the DataChannel benchmark in
`access/docs/PYROWAVE_MEDIA_DATACHANNEL.md` says a different transport is
required and a separate security review accepts plaintext UDP on the LAN.

## API

```go
// Server side: one UDP socket per access server.
server, err := lan.Listen("0.0.0.0:0", lan.Config{})
defer server.Close()
id, _ := lan.NewSessionID()
token := random32Bytes()             // delivered over the authenticated control channel
server.RegisterSession(id, token)
conn, err := server.Accept(ctx)      // after the client handshakes
defer conn.Close()

// Client side: only after the plan selects TransportLAN.
conn, err := lan.Dial(ctx, server.Addr(), id, token, lan.Config{
    HandshakeTimeout: 750 * time.Millisecond,
})
defer conn.Close()

err = conn.SendFrame(pyw1Frame)      // one complete PYW1 frame
frame, err := conn.Receive(ctx)      // one complete PYW1 frame
stats := conn.Stats()
server.UnregisterSession(id)         // revoke on desktop close/grant revoke
```

`lan.Select(lan.Capabilities{...})` returns `TransportLAN` only for
`pyrowave` + client capability + running listener + both endpoints on a
private/link-local/loopback address. Every other case returns
`TransportAccessStream`; a failed `Dial` must also fall back, never fail the
session.

## Wire/behavior summary

- Handshake: `PYWL/1` HELLO carries a 128-bit session ID, 128-bit client nonce,
  requested MTU and an HMAC-SHA256 proof over the session token. ACK adds a
  server nonce and an authenticated MTU. The token never crosses the wire. Data
  datagrams carry a key-derived 64-bit tag and a truncated HMAC-SHA256.
- Frame: one PYW1 frame is split into fixed-size fragments (`MTU - 58` bytes;
  default MTU 1200). Each datagram carries frame ID, datagram sequence, total
  length, fragment index/count and length.
- Receiver: bounded in-flight frames/bytes, fixed fragment geometry validation,
  replay/duplicate sequence window (2048), frame timeout (250 ms), stale-frame
  drop, and a bounded complete-frame queue that evicts oldest first.
- PyroWave is intra-only: an incomplete frame is simply dropped; the next
  complete frame is decodable. No keyframe request is needed.
- No encryption or NAT traversal: private/LAN addresses only. This is why the
  production DataChannel remains the default.

## Exact integration points if it is ever promoted

1. `access/server/desktop.go`
   - Own one `lan.Server` at access-server startup; register a session in
     `openDesktop` after `service.Open` returns `offer.Codec == "pyrowave"` and
     `lan.Select` returns `TransportLAN`.
   - Add the session ID/token/UDP address to the authenticated
     `DesktopSessionOpenResult` (preferred) or a `TypeDesktopControl` JSON
     message. Do not put them in discovery or SDP.
   - In `desktopResource.SendVideo`, try `lanConn.SendFrame(payload)` before the
     `useMedia` branch. On any error, close/clear the LAN conn and continue with
     the existing `media.Send`/reliable stream fallback. PyroWave frames are
     all independently decodable, so a failed send only loses one frame.
   - In `desktopResource.Close`/`HandleFrame(TypeClosed)`, call
     `server.UnregisterSession(id)`; call it on grant revocation too.
   - Do not use the LAN conn when `offer.Codec != "pyrowave"` or the peer is not
     private.
2. `access/desktop/endpointhost` capture path
   - No change: it already writes complete PYW1 frames through
     `desktop.StreamSink.SendVideo`.
3. Client
   - After the desktop open result, if the capability gate passes, call
     `lan.Dial` with a short deadline (e.g. 500–750 ms) before sending the
     answer/ready message. Feed `conn.Receive` frames into the existing PYW1
     decoder. On timeout/error, keep using `TypeDesktopVideo` from the media
     DataChannel. Close the LAN conn on desktop close.
4. QoS/fallback
   - Never retry the LAN path mid-frame. A dropped frame is normal. Do not
     request a keyframe on LAN loss.
   - If the LAN path stalls (no complete frame for e.g. 500 ms) or the UDP
     sender reports errors, switch back to the authenticated DataChannel for
     the rest of the session; do not tear down input/control.
5. Security
   - Session ID/token must be generated per desktop resource and be
     single-use/expiring. Bind them to the access grant and desktop generation.
   - Plain UDP is integrity/authentication only, not confidentiality. Treat
     that as an explicit product decision before enabling.
   - The HMAC per datagram is CPU cost; at 500 Mbps / 1200 B that is ~54k
     HMACs/s. The prototype benchmarks this path but does not replace the
     measured DataChannel ceiling.
