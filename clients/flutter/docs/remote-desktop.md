# Remote desktop: client architecture and host roadmap

Status: Phase 0 client foundation (simulated video) and Phase 1 Go host/client
cores (Pion test-pattern H.264 + input data channel). The mobile native
transport, decoder and texture are the next implementation step.

## Goal

Bring a Moonlight/UU-Remote-style low-latency desktop to AnyTTY:

- hardware screen capture and video encoding on the endpoint;
- WebRTC (or a compatible low-latency media transport) to the client;
- touch/keyboard/mouse input over a data channel;
- view-only and control permissions through the existing access layer;
- the mobile app first, while keeping the session layer reusable by a future
  desktop GUI.

The TUI stays terminal-only. It can manage/open desktop sessions, but the
graphics surface belongs to Flutter/Web.

## Client abstraction

The feature lives in `lib/src/features/desktop`:

- `domain/desktop_session.dart` — transport-independent session state, input
  events, stats and control mode.
- `domain/desktop_transport.dart` — the media/session boundary. A transport
  owns connect/close, the video surface and input delivery.
- `presentation/desktop_session_controller.dart` — the shared controller. It
  has no media policy and is reusable by a future desktop shell.
- `presentation/desktop_session_screen.dart` — the mobile screen. It supplies
  the touch/pointer/keyboard overlay and window chrome only.
- `data/fake_desktop_transport.dart` +
  `presentation/fake_desktop_video.dart` — the Phase 0 test pattern and input
  loop, used by the app preview and widget tests.

A future desktop GUI should reuse the domain, controller and transport and
replace only the screen/chrome and video surface (platform texture). Do not put
desktop-window policy in the mobile screen.

The production transport is native, not `flutter_webrtc`: the Go engine owns
the Pion peer and the decoder handoff, Flutter mounts the platform `Texture`
and renders the touch/pointer/keyboard UI. `FakeDesktopTransport` remains for
the preview and widget tests.

The preview route is `/desktop` (Settings → Remote → Remote desktop (preview)).
The endpoint-backed route will follow the existing `/terminal/:endpointId` and
`/browser/:endpointId` shape.

## Host pipeline

```
ScreenCaptureKit / Graphics Capture / PipeWire
        │  IOSurface / D3D11 / PipeWire buffers
        ▼
VideoToolbox / NVENC / AMF / VAAPI (H.264/HEVC/AV1)
        │  Annex-B / AVCC access units
        ▼
Pion WebRTC (track + data channel)  ◄── existing access/relay/TURN
        │
        ▼
Go/Pion client in AnyTTYClient → VideoToolbox/MediaCodec → Flutter Texture
```

Endpoint pieces:

1. `DesktopSession` resource: owner, permissions, view-only/control, lifecycle.
2. Capture adapter: macOS ScreenCaptureKit, Windows Graphics Capture, Linux
   PipeWire (X11 fallback).
3. Encoder adapter: VideoToolbox/NVENC/AMF/VAAPI; software fallback
   OpenH264/libvpx.
4. Pion peer: one video track, one reliable-ordered input data channel, stats,
   ICE/TURN using the existing WebRTC routes.
5. Input adapter: CGEvent / SendInput / libei+uinput.
6. Access: issue a session-scoped token, enforce control/view-only, revoke on
   pairing removal.

Phase 1 Go cores (`access/desktop`):

- `desktop.NewSession` creates the endpoint Pion peer with the H.264
  `desktop-video` track and the reliable `input` data channel.
- The host is the offerer (`Offer`); the authenticated client answers
  (`SetAnswer`). `WaitReady` gates the capture/encoder until the video track
  has a bound sender.
- Encoded access units go through `WriteSample`; client input arrives via
  `OnInput` for the platform input adapter.
- `desktop.NewClient` answers the offer, depacketizes H.264 RTP into Annex-B
  access units (`OnVideo`), and exposes the input channel
  (`WaitInputReady`/`SendInput`). The mobile engine wraps this client and
  passes samples to VideoToolbox/MediaCodec; Flutter never sees RTP.
- C ABI v7 exposes `anytty_desktop_start`, `anytty_desktop_next_video`,
  `anytty_desktop_send_input` and `anytty_desktop_close`. The engine host
  answers the offer, buffers complete access units, and lets the native
  texture bridge poll them. Dart's `AnyttyClientEngine` mirrors the calls for
  tests and future desktop clients.
- `TestPatternCommand`/`StreamH264` provide a development H.264 source. On
  macOS it uses VideoToolbox; production replaces it with ScreenCaptureKit.
- `go test ./access/desktop ./access/engine/binding/enginehost` covers
  offer/answer, the input data channel, H.264 RTP, and the C ABI-facing
  engine host (the integration tests skip without ffmpeg/encoder).

The signaling path should reuse the existing access transport (authenticated
stream or a proxied WebSocket). Do not expose the host's capture/input to an
unauthenticated LAN listener.

## Protocol sketch

- `desktop.offer` / `desktop.answer`: SDP + ICE, session id, token.
- Video: one H.264/HEVC track; 1080p60 initial target, adapt down on loss.
- Data channel `input` (ordered/reliable):
  - `{type: pointer, x, y, button, down, move}` — normalized coordinates.
  - `{type: wheel, x, y, delta}`
  - `{type: key, keyCode, down, text?}`
  - `{type: text, text}` (IME/paste)
- Stats: fps, latency, bitrate, resolution; exposed to the client toolbar.
- Clipboard/file transfer: reuse AnyTTY's file/clipboard paths, not the media
  channel.

## Security / permissions

- Desktop sessions are endpoint resources with the same pairing/revocation and
  access checks as terminals.
- `view-only` must be enforced on the host (drop input), not only in the UI.
- Never bind the capture/input service to a public interface; the agent proxies
  an authenticated peer connection.
- Per-session token, expiry, and audit of start/stop/control.

## Desktop GUI compatibility

- Domain/controller/transport are UI-framework agnostic.
- The video surface is a `Widget` today; keep the WebRTC renderer behind the
  transport so a desktop Flutter/macOS/Windows shell can mount it.
- Window chrome, menus and input mapping live outside the shared layer.
- Keep input events normalized; the host maps them to the actual screen, so a
  desktop client at any resolution uses the same protocol.

## Roadmap

1. Phase 0 (done): mobile preview screen, fake transport, input/control UI,
   tests, analyzer.
2. Phase 1 (Go cores + C ABI/FFI done): `access/desktop` Pion host/client,
   engine-host desktop session, and C ABI v7. Next: the iOS VideoToolbox
   `FlutterTexture` bridge (polls `anytty_desktop_next_video`, owns the
   decoder), the `NativeDesktopTransport`, and a dev signaling harness; then
   Android MediaCodec + SurfaceProducer and the access-layer signaling.
3. Phase 2: ScreenCaptureKit + VideoToolbox capture; real input; access
   permissions; 1080p60 target; latency stats.
4. Phase 3: Windows (Graphics Capture + NVENC/AMF), Linux (PipeWire + VAAPI);
   relay/TURN tuning; audio; gamepad; HDR/4:4:4.
5. Phase 4: optional Moonlight/GameStream compatibility or a desktop GUI shell.

## Open-source options

Preferred (permissive): Pion (MIT), GStreamer (LGPL), OpenH264/libvpx (BSD),
flutter_webrtc (MIT), PipeWire (MIT), robotgo/enigo/libei (MIT), FreeRDP
(Apache-2.0).

Reference only: Sunshine/Moonlight (GPLv3), RustDesk (AGPL-3.0), KasmVNC (GPL),
Selkies/Neko (MPL-2.0 references for the WebRTC/GStreamer pipeline). Do not
statically link GPL/AGPL code into the closed/private parts.

## Verification

- `flutter analyze`
- `flutter test test/features/desktop`
- Flutter app on an emulator/device: Settings → Remote → Remote desktop
  (preview); verify connect, test pattern, taps, view-only and disconnect.
- `go test ./access/desktop` (host/client offer/answer, input, H.264 RTP;
  the integration test skips if ffmpeg or the encoder is unavailable).
- End-to-end Phase 1: a local Go host/client loopback is covered by tests; the
  native mobile decoder/texture and latency measurement follow next.
