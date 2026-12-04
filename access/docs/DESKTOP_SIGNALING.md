# Desktop media through the access resource stream

Status: unified transfer (2026-12-04). Desktop capture uses the same
authenticated access session and `ResourceStream` abstraction as terminal,
file and browser resources. There is no second production WebRTC peer.

## Why

Terminal, file and browser already share one route selection, ICE/TURN lease,
authentication, generation fence and reconnect policy. A separate desktop
PeerConnection duplicated those concerns and failed whenever terminal worked
through Cloud Relay but desktop had no matching TURN path. Desktop needs its
own encoder/decoder, not its own connection stack.

## Flow

```
Flutter endpoint session
   │  apipb desktop_session_open
   ▼
Go client engine (authenticated access wire, same session as terminal)
   │  DesktopSessionOpenResult.Resource
   ▼
access/server.session ──► desktop.EndpointService (endpoint host)
                              │
                              ├─ capture + H.264/H.265 encoder
                              └─ platform input adapter
   ▲                                      │
   │  ResourceStream frames:               │
   │    desktop video / control   ◄────────┘
   │    desktop input / ready     ────────►
   │
Go client engine desktop stream reader ──► MediaCodec/VideoToolbox ──► Flutter texture
```

- `desktop_session_open` allocates an access-owned `ResourceHandle` and returns
  the capture dimensions/view-only/codec metadata. The SDP offer field is empty.
- The client opens that resource through the existing `OpenResourceStream`
  path and sends `desktop_ready`; the endpoint starts capture only after that.
- Encoded access units are `desktop_video` frames. Reverse input is
  `desktop_input`; cursor/control messages use `desktop_control`. The ready,
  close and error/lifecycle rules are the same as other resource streams.
- The stream is reliable and ordered. Encoder backpressure is bounded by the
  access transport; desktop frames are dropped/woken by the same generation
  and resource lifecycle as the rest of the session.

## Protocol

`proto/access/apipb/application.proto` keeps the command family:

- `desktop_session_open` → `ResourceHandle`, dimensions, effective view-only,
  codec, display catalog
- `desktop_session_control` → acknowledge (view-only/control)
- `desktop_session_close` → acknowledge
- `desktop_session_answer` remains for the dev-only Pion harness but is not
  used by the production resource-stream route.

`ResourceKind.RESOURCE_KIND_DESKTOP_SESSION` is the resource identity.
`proto/access/wire/frame.go` defines the desktop frame types. The binding
`ResourceStreamFrameType` maps them for the existing Go/Pion/native bridge.

## Endpoint adapter

`access/desktop/endpointhost` owns one active capture per endpoint:

- `Open` receives a `desktop.StreamSink`; it does not create a Pion peer.
- `SetAnswer` with an empty answer is the capture-start signal; the access
  resource sends it on `desktop_ready`.
- input frames are dropped in `handleInput` when view-only, otherwise passed to
  the platform adapter (CGEvent on macOS, SendInput on Windows).
- `Close` stops capture; peer/resource/session loss closes the binding through
  the normal stream lifecycle.

The endpoint host is wired from `accessrun` only when `--desktop-source` is
set. `cmd/anytty-desktop-host` remains a separate HTTP dev harness and still
uses the Pion client; it is not the production route.

## Deliberate limits

- One active desktop session per endpoint for the first release.
- The reliable resource stream favors simplicity and reuse over lossy media
  semantics. If measured head-of-line blocking becomes user-visible, add an
  unordered media channel to the **same** PeerConnection; do not create a
  second route or a desktop-only TURN lease.
- Audio capture is not yet carried on the desktop stream (Windows capture is
  video-only). The existing Opus/Pion audio path remains available to the dev
  harness only.
- View-only is an endpoint session mode plus an operator policy, not yet a
  per-grant scope bit.
