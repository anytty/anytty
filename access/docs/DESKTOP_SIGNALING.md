# Desktop signaling through the access session

Status: design for SIG-1 (2026-12-01). The implementation in this branch is the
smallest authenticated vertical slice: typed desktop commands on the existing
access session, one endpoint-owned Pion desktop peer, and the existing iOS
VideoToolbox texture path.

## What already exists

The access client and endpoint already have one authenticated session boundary
for terminal, file and browser resources:

1. `access/engine/binding` opens a route through `access/engine/runtime`
   (`SessionOwner`) and publishes an `ApplicationReadyPeerSession`. The client
   owns a single `internal/protocol` wire connection.
2. `access/remote.SessionAcceptor` terminates remoteauth on a DataChannel
   (DeviceHello + capability grant + optional pairing) and only then calls
   `access/server.Server.ServeTransport`. Local unix sessions are trusted by
   socket permissions; remote sessions must complete this handshake first.
3. `access/server.session` reads wire frames. Channel 0 carries typed
   `apipb.CommandEnvelope` requests; non-zero channels carry resource streams.
   `familyOfCommand` routes terminal, file, browser-proxy, storage and auth
   families. Commands that create a resource allocate an access-owned channel
   and opaque token in a `streamBinding`; `release_resource`, provider loss or
   the end of the access session retires the binding and closes the resource.
4. Terminal attach, file transfer and browser proxy are the reference resource
   paths. Client UI code addresses an endpoint by ID
   (`/terminal/:endpointId`, `EndpointSessionClient.execute`) and never opens a
   second unauthenticated listener.

The dev host (`cmd/anytty-desktop-host`) is intentionally outside this path. It
is an HTTP + bearer-token bring-up harness. Its capture/input code is useful,
but its listener must not become the production route.

## Chosen seam

Desktop is a first-class access command family, not a new protocol:

```
Flutter endpoint session
   │  apipb desktop_session_open / answer / control / close
   ▼
Go client engine (authenticated access wire, same session as terminal)
   │
   ▼
access/server.session ──► desktop.EndpointService (endpoint host)
                              │
                              ├─ desktop.Session (Pion, offerer)
                              └─ ScreenCaptureKit/ffmpeg/test capture + input
   ▲                                      │
   │  SDP offer / answer over access      │ DTLS/SRTP video + reliable input DC
   │                                      ▼
Go client engine desktop.Client (Pion, answerer) ──► VideoToolbox ──► Flutter texture
```

- SDP offer/answer, view-only control and session close travel as typed access
  commands on the authenticated access session. No bearer token is accepted by
  the production route.
- The media peer is a separate Pion peer owned by `access/desktop` on both
  sides, so SDP/ICE/DTLS/SRTP and the `input` data channel stay in Go. Flutter
  only mounts the platform texture and sends native input.
- The access `ResourceHandle` is the desktop session identity. `release_resource`
  closes it, and ending/revoking the access session closes every bound desktop
  peer through `releaseAllStreams`.
- View-only is a host-side state on the endpoint desktop session. The endpoint
  drops pointer/key/text before the input adapter; the UI toggle and the access
  control command cannot bypass the endpoint policy. The desktop host also has
  an operator `ViewOnly` policy that forces view-only for every session.

Rejected alternatives:

- A second WebSocket/HTTP signaling listener would duplicate authentication and
  resource lifecycle, and is exactly the dev-path risk this task removes.
- Sending media on the existing access DataChannel would put H.264 RTP inside
  the command/stream mux and break the existing flow-control/backpressure rules.
  A separate Pion peer keeps media and input semantics unchanged.
- An unauthenticated LAN listener is not acceptable even with a short-lived
  token; pairing/revocation must stay on the access session.

## Protocol

`proto/access/apipb/application.proto` adds:

- `desktop_session_open` → `desktop_session_open` (SDP offer, dimensions,
  effective view-only, `ResourceHandle`)
- `desktop_session_answer` → acknowledge
- `desktop_session_control` → acknowledge (request view-only/control)
- `desktop_session_close` → acknowledge

`ResourceKind` adds `RESOURCE_KIND_DESKTOP_SESSION`; `ApiCapability` adds
`API_CAPABILITY_DESKTOP`. The access request path validates the envelope and
resource handle with the same `api_mapping` rules as other resources.

## Endpoint adapter

`access/desktop/endpointhost` owns one active desktop peer per endpoint:

- `Open` creates `desktop.Session`, gathers the offer, and reports the capture
  dimensions/effective view-only.
- `SetAnswer` applies the client answer and starts the configured capture
  command only after `WaitReady`.
- `SetViewOnly` applies the authenticated control command; an operator policy
  can force view-only.
- input frames are dropped in `handleInput` when view-only, otherwise passed to
  the platform adapter (CGEvent on macOS; no-op elsewhere).
- `Close` stops capture and the Pion peer; peer failure/close also wakes the
  access binding so the token cannot keep a dead session alive.

The endpoint host is wired from `accessrun` only when `--desktop-source` is
set. The default access process is unchanged.

## Deliberate limits

- One active desktop session per endpoint for the first release.
- The desktop Pion peer uses the shared Pion defaults. The access route's
  Cloud/relay ICE configuration is not yet projected onto the media peer, so a
  direct/LAN route is verified and a Cloud-only endpoint needs TURN wiring.
- View-only is an endpoint session mode plus an operator policy, not yet a
  per-grant scope bit. Adding a grant scope is a separate remoteauth/schema
  change and is tracked as the next access-layer follow-up.
- Android reuses the same Go client and access commands; it is outside this
  worktree's verification.
