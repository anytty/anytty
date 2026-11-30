# Remote desktop: client architecture, input and runbook

Status: the Phase 1 iOS development slice runs end to end with a real macOS
screen and input. The Go/Pion client owns SDP, ICE and the input data channel;
the iOS VideoToolbox bridge decodes into a Flutter `Texture`; the dev host
captures the macOS display with ScreenCaptureKit (ffmpeg avfoundation fallback)
and injects pointer, scroll, key and unicode-text events. The device meter now
reports real decoder fps/bitrate/resolution, latency is shown as explicitly
unknown, and a peer close/failure clears the texture and offers Retry.
Access-layer signaling, Android and production packaging remain separate
vertical slices.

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
  events, nullable/real stats and control mode.
- `domain/desktop_transport.dart` — the media/session boundary. A transport
  owns connect/close, the video surface, stats and input delivery.
- `presentation/desktop_session_controller.dart` — the shared controller. It
  has no media policy and is reusable by a future desktop shell.
- `presentation/desktop_session_screen.dart` — the mobile screen. It supplies
  the touch/pointer/keyboard overlay and window chrome only.
- `data/native_desktop_transport.dart` — the Go/Pion signaling, stats and
  failure/retry transport used by the real iOS path.
- `data/fake_desktop_transport.dart` +
  `presentation/fake_desktop_video.dart` — the local test pattern and input
  loop, used by the app preview and widget tests.

A future desktop GUI should reuse the domain, controller and transport and
replace only the screen/chrome and video surface (platform texture). Do not put
desktop-window policy in the mobile screen.

The production transport is native, not `flutter_webrtc`: the Go engine owns
the Pion peer and the decoder handoff, Flutter mounts the platform `Texture`
and renders the touch/pointer/keyboard UI. `FakeDesktopTransport` remains for
the preview and widget tests.

The preview route is `/desktop` (Settings → Remote → Remote desktop (preview)).
With no dev defines it shows the fake test pattern. The endpoint-backed
`/desktop/:endpointId` route is the access-layer slice's responsibility.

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
- The engine host wakes `NextDesktopVideo` when the client peer fails,
  disconnects or closes, so the native reader can leave the connected state
  instead of holding a stale texture.
- C ABI v7 exposes `anytty_desktop_start`, `anytty_desktop_next_video`,
  `anytty_desktop_send_input` and `anytty_desktop_close`. The engine host
  answers the offer, buffers complete access units, and lets the native
  texture bridge poll them. Dart's `AnyttyClientEngine` mirrors the calls for
  tests and future desktop clients.
- `TestPatternCommand`/`StreamH264` provide a development H.264 source. On
  macOS it uses VideoToolbox; production replaces it with ScreenCaptureKit.
- `go test ./access/desktop ./access/engine/binding/enginehost` covers
  offer/answer, the input data channel, H.264 RTP, peer-close wakeup and the
  C ABI-facing engine host (the integration tests skip without ffmpeg/encoder).

The signaling path should reuse the existing access transport (authenticated
stream or a proxied WebSocket). Do not expose the host's capture/input to an
unauthenticated LAN listener. The current dev host is exactly that: a
token-protected development harness, not production signaling.

## Input protocol

`input` is a reliable, ordered data channel carrying one JSON object per
message. Coordinates are normalized to `0..1` against the captured video
rectangle, so the same event works for any client viewport and host display.

```json
{"type":"pointer","x":0.5,"y":0.5,"button":"left","down":true,"move":false}
{"type":"wheel","x":0.5,"y":0.5,"delta":120}
{"type":"key","keyCode":4,"down":true,"text":"a"}
{"type":"text","text":"héllo 世界"}
{"type":"control","mode":"viewOnly"}
```

- `pointer.button` is `left`, `middle` or `right`. Down/move/up are explicit;
  the host remembers the held button and uses it for drag and release, even if
  the client's up message carries the default button. A move without a held
  button is a cursor move, so mouse hover works.
- `wheel.delta` is the Flutter pixel delta. The host maps the cursor to `x,y`
  and posts a pixel-unit macOS scroll event with the opposite sign.
- `key.keyCode` is the **USB HID usage ID** (`PhysicalKeyboardKey.usbHidUsage`
  in Flutter), not a Flutter logical key ID. The client also sends
  `text` (the produced character) on key-down. The host sends printable text as
  unicode unless Control/Option/Command is held, in which case it sends the
  mapped macOS virtual key code with modifier flags. This gives host layouts
  and IMEs the intended unicode character while `Cmd+C`, `Ctrl+A`, `Option+…`
  and navigation/F-keys still arrive as real shortcuts.
- `text` is a complete unicode string (IME/paste path). The host splits it into
  UTF-16 batches without splitting surrogate pairs and posts it with
  `CGEventKeyboardSetUnicodeString`.
- `control` is a UI hint sent to the host; the host enforces view-only by
  dropping all non-control input and releasing any held pointer/modifier first.
  Never rely on the button state alone for enforcement.

The USB HID → macOS virtual key map currently covers ANSI letters `A-Z`,
digits, common punctuation, Return/Escape/Tab/Space/Backspace, arrows,
Home/End/Page Up/Page Down/Forward Delete/Insert, `F1-F20`, keypad keys and
left/right modifiers. Unmapped media/browser keys are ignored. The mapping is
in `cmd/anytty-desktop-host/input_protocol.go` and tested by
`input_protocol_test.go`; update the table and docs together when extending it.

Touch mapping on the mobile screen:

- tap = left click;
- touch drag past the slop threshold = left-button drag;
- long press (500 ms) = right click; a long press does not emit a stray left
  click;
- two-finger gestures are not mapped yet (no pinch/zoom or middle click);
- a hardware mouse can send left/right/middle buttons and hover.

## Stats, failure and reconnect

When the platform implements `DesktopTextureMetrics` (the iOS
`DesktopTextureBridge` does), Flutter polls `stats` once per second:

- `decodedFrames` and `receivedBytes` deltas become **decoder fps** and
  **receive bitrate**;
- the decoded `CVPixelBuffer` size becomes the displayed resolution;
- latency is **not estimated**; it stays `null` and renders as `latency —`
  until an end-to-end clock exists.

Unknown stats are rendered explicitly (`resolution —`, `fps —`,
`latency —`, `bitrate —`) rather than as invented defaults. The first poll
after connect also shows unknown fps/bitrate because a delta needs two samples.

The native bridge reports `sessionEnded` when the Go reader exits unexpectedly,
and the Go engine host now wakes `NextDesktopVideo` on peer
failed/disconnected/closed. The transport:

- immediately drops the texture id and shows a black surface, so the last
  decoded frame can never remain visible under a "connected" header;
- stops stats polling, closes the native session and deletes the dev HTTP
  session;
- transitions to `failed` with the reason and a Retry button that starts a new
  offer/answer;
- additionally fails when a decoded frame has existed but no newer frame has
  arrived for 8 seconds (watchdog for silent peers; configurable via
  `frameStallTimeout`). A host that never sends the first frame is not detected
  by this watchdog.

There is no automatic ICE restart yet. Retry starts a new session; a transient
ICE disconnect is treated as a failure and surfaced the same way.

## Protocol sketch

- `desktop.offer` / `desktop.answer`: SDP + ICE, session id, token.
- Video: one H.264/HEVC track; 1080p60 initial target, adapt down on loss.
- Data channel `input` (ordered/reliable): pointer, wheel, key, text and
  control messages as above.
- Stats: fps, latency, bitrate, resolution; exposed to the client toolbar.
- Clipboard/file transfer: reuse AnyTTY's file/clipboard paths, not the media
  channel.

## Security / permissions

- Desktop sessions are endpoint resources with the same pairing/revocation and
  access checks as terminals. View-only is enforced by the host input adapter,
  not only by the Flutter button.
- The dev host binds `0.0.0.0:8787` by default for device testing and requires a
  bearer token on every offer/answer/session request (or `?token=`). Treat it
  as a LAN development service: use a fresh token, do not port-forward it, and
  prefer `-listen 127.0.0.1:8787` with a tunnel when possible.
- The production route must run signaling inside the authenticated access
  layer. `ANYTTY_DESKTOP_HOST`/`ANYTTY_DESKTOP_TOKEN` are development-only
  compile-time defines; there is no production signaling path in this slice.
- Screen capture needs macOS **Screen Recording** permission for the
  ScreenCaptureKit helper (`.artifacts/anytty-screen-capture`), or for the
  terminal/ffmpeg process on the avfoundation fallback.
- Input injection needs macOS **Accessibility** permission for the process
  that runs `anytty-desktop-host` (usually Terminal/iTerm). The host checks
  `CGPreflightPostEventAccess`/`CGRequestPostEventAccess` at startup and logs a
  warning if input will not be injected.
- The dev host keeps the display awake with `caffeinate -d -i -u -w <pid>`
  while it runs; macOS may still sleep if the lid is closed.

## Phase 1 iOS development run

Build the ScreenCaptureKit helper and start the dev host with one command
(`DESKTOP_TOKEN`, `DESKTOP_LISTEN`, `DESKTOP_SOURCE`, `DESKTOP_FPS` are
overridable Make variables):

```bash
make desktop-host
# equivalent to:
# make desktop-helper            # scripts/build-screen-capture.sh
# GOWORK=off go run ./cmd/anytty-desktop-host \
#   -listen 0.0.0.0:8787 -token devtoken -source screen -fps 30 -inject
```

`-source screen` uses the native ScreenCaptureKit helper. Use
`-source ffmpeg-screen` for the previous ffmpeg avfoundation capture, or
`-source test` for the synthetic test pattern. Run the helper once normally
and approve the Screen Recording prompt; run the host once and approve
Accessibility for the terminal. A newly rebuilt helper may need Screen
Recording approval again if its signature changes.

Run the app against it (the Mac and device/simulator must reach the same LAN;
the current `xcode-select` on the development machine points at
CommandLineTools, so set `DEVELOPER_DIR` for Flutter/Xcode):

```bash
cd clients/flutter
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer \
flutter run -d <device-or-simulator-id> \
  --dart-define=ANYTTY_DESKTOP_HOST=http://<mac-lan-ip>:8787 \
  --dart-define=ANYTTY_DESKTOP_TOKEN=devtoken \
  --dart-define=ANYTTY_INITIAL_ROUTE=/desktop
```

Build the iOS native libraries first when the XCFrameworks are absent (they
are not checked in):

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer \
  ../../scripts/build-flutter-ios-native.sh
cd clients/flutter
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer \
  flutter build ios --simulator --debug --no-codesign
```

The native path is:

- `desktop.NewClient` (Go/Pion) answers the endpoint offer and depacketizes
  H.264 RTP.
- C ABI `anytty_desktop_start/next_video/send_input/close` exposes the session
  to `DesktopTextureBridge.swift`.
- VideoToolbox decodes Annex-B access units into `CVPixelBuffer`s and publishes
  them through `FlutterTexture`; Dart only renders `Texture(textureId:)`.
- Pointer/keyboard/scroll events go Dart → method channel → C ABI → Pion data
  channel → Go host.
- The bridge answers `stats` and pushes `sessionEnded` back to Dart.

Android: this client slice does not include an Android texture/input
implementation. The Android worktree adds MediaCodec + SurfaceProducer and the
Dart platform selection; keep the shared `DesktopTexturePlatform` interface
intact so that work can merge. If an Android platform only implements the
basic interface, Flutter shows unknown stats and has no native close event (the
8-second stall watchdog still applies).

Build/run the Android app shell (desktop native bridge pending):

```bash
cd clients/flutter
flutter build apk --debug
flutter run -d <android-device-or-emulator> \
  --dart-define=ANYTTY_DESKTOP_HOST=http://<mac-lan-ip>:8787 \
  --dart-define=ANYTTY_DESKTOP_TOKEN=devtoken \
  --dart-define=ANYTTY_INITIAL_ROUTE=/desktop
```

Those defines are the intended transport interface, but until the Android
MediaCodec/input bridge lands the native `desktop-texture` channel is missing
and the desktop route will report a start failure. Use the Android worktree's
APK/emulator verification for that slice.

## Known limitations

- Signaling is the token-protected dev HTTP harness. It is not authenticated
  access-layer signaling, has no pairing/revocation lifecycle, and is not
  suitable for production or the public internet.
- iOS is the only native texture implementation verified here. The checked-in
  iOS XCFrameworks are absent; rebuilding them requires full Xcode and the
  ghostty submodule.
- Android MediaCodec/SurfaceProducer is not implemented in this slice.
- Latency is not measured (shown as `latency —`); fps/bitrate are client-side
  decoder/receive values, not capture/encoder metrics. The first stats sample
  after connect is unknown.
- Multi-display and per-display scaling are not done; capture uses the main
  display's aspect (for example 1280×832 on the development Mac). The ffmpeg
  avfoundation path remains as a fallback.
- Touch supports tap, drag and long-press-right; there is no pinch/zoom,
  two-finger scroll, middle-click touch gesture or momentum scrolling.
- Keyboard mapping targets an ANSI layout and only the listed keys; dead
  keys/layout remapping and media keys are not supported. Text through the
  "Keyboard" sheet is unicode and does not need a layout.
- No automatic reconnect/ICE restart; Retry opens a new session. The video
  watchdog is 8 seconds by default.
- No clipboard, file transfer, audio, gamepad, HDR/4:4:4, multi-display or
  Windows/Linux host capture in this slice.

## Verification

- `flutter analyze`
- `flutter test test/features/desktop`
- `go test ./access/desktop ./access/engine/binding/enginehost ./cmd/anytty-desktop-host`
  (host/client offer/answer, data channel, H.264 RTP, peer-close wakeup,
  key/pointer/scroll/unicode mapping, dev signaling; integration tests skip if
  ffmpeg or the encoder is unavailable).
- Live screen capture tests (macOS + Screen Recording permission, helper built):
  `ANYTTY_TEST_SCREEN_CAPTURE=1 go test ./cmd/anytty-desktop-host -run 'TestHost(Native)?ScreenSourceProducesVideo'`.
- Manually verified on the iOS 26.3 simulator (baseline slice): the live macOS
  screen rendered at 1280×832, pointer down/up reached the Go host with
  normalized coordinates, CGEvent injection moved the Mac cursor, and the
  fitted-video input test covers letterboxed mapping.
- This polish slice adds automated coverage for: unicode text, hardware
  keyboard USB-HID shortcuts, right/middle/drag/hover, touch tap/drag/long
  press, pixel scroll, host view-only input dropping, real decoder stats,
  unknown-stat rendering, peer-close failure, texture hiding and retry. The
  live iOS screen + keyboard path still needs a device/simulator run with the
  rebuilt XCFramework and macOS permissions.

## Roadmap

1. Phase 0 (done): mobile preview screen, fake transport, input/control UI,
   tests, analyzer.
2. Phase 1 (iOS dev slice done, polish in progress): `access/desktop` Pion
   host/client, engine-host desktop session, C ABI v7, iOS VideoToolbox
   `FlutterTexture` bridge, `NativeDesktopTransport`, dev HTTP signaling,
   macOS screen capture and CGEvent input, real decoder stats and retry UX.
3. Phase 2: access-layer signaling, Android MediaCodec + SurfaceProducer,
   multi-display/per-display scaling, 1080p60 and end-to-end latency stats.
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
