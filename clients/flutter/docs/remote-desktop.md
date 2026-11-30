# Remote desktop: client architecture and host roadmap

Status: the Phase 1 iOS and Android development slices run end to end against
the macOS dev host. The Go/Pion client owns SDP, ICE and the input data channel;
iOS decodes with VideoToolbox and Android decodes with MediaCodec into a Flutter
`SurfaceProducer`; the dev host captures the macOS display with ScreenCaptureKit
(ffmpeg avfoundation fallback) and injects pointer/text events. Access-layer
signaling and first-version input/quality polish are next.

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

`NativeDesktopTransport` selects the platform implementation through
`createDesktopTexturePlatform`:

- iOS/macOS: `MethodChannelDesktopTexturePlatform` + `DesktopTextureBridge.swift`
  (VideoToolbox, native start/poll/close).
- Android: `AndroidDesktopTexturePlatform` (Dart FFI for the Go engine and
  input, method channel only for MediaCodec). A worker isolate polls
  `anytty_desktop_next_video` with a 50 ms timeout and sends Annex-B access
  units to Kotlin. Kotlin owns a `TextureRegistry.SurfaceProducer` and a
  MediaCodec decoder thread; rendering to the producer surface updates the
  Flutter texture without per-frame JNI. Pointer input calls
  `anytty_desktop_send_input` directly, so the Go/Pion data channel remains the
  only input path.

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

## Phase 1 iOS development run

Build the ScreenCaptureKit helper once:

```bash
./scripts/build-screen-capture.sh
```

Then start the dev signaling host on the Mac:

```bash
go run ./cmd/anytty-desktop-host \
  -listen 0.0.0.0:8787 \
  -token devtoken \
  -source screen \
  -width 1280 -height 720 -fps 30 \
  -inject
```

`-source screen` uses the native ScreenCaptureKit helper. Use
`-source ffmpeg-screen` for the previous ffmpeg avfoundation capture, or
`-source test` for the synthetic test pattern. Screen capture needs macOS
Screen Recording permission for the helper; input injection needs
Accessibility permission for the host process. The host keeps the display
awake with `caffeinate` while it runs.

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

The native path is:

- `desktop.NewClient` (Go/Pion) answers the endpoint offer and depacketizes
  H.264 RTP.
- C ABI `anytty_desktop_start/next_video/send_input/close` exposes the session
  to `DesktopTextureBridge.swift`.
- VideoToolbox decodes Annex-B access units into `CVPixelBuffer`s and publishes
  them through `FlutterTexture`; Dart only renders `Texture(textureId:)`.
- Pointer/keyboard events go Dart → method channel → C ABI → Pion data
  channel → Go host.

## Android development run

The Android native libraries are gitignored build products. Rebuild them (Go
c-shared ABI 7 + Ghostty terminal input) and verify the desktop exports:

```bash
./scripts/build-flutter-android-native.sh
./scripts/check-android-desktop-symbols.sh
```

The build script also runs the symbol check at the end, so a stale ABI 6
`libanytty_client.so` fails the Gradle `preBuild` instead of shipping. The
debug APK's cleartext HTTP allowance lives only in
`android/app/src/debug/AndroidManifest.xml`; release builds keep the production
(non-cleartext) policy.

Create an emulator (the development Mac is Apple Silicon, so use the arm64
image) and start it headless:

```bash
$ANDROID_SDK_ROOT/cmdline-tools/latest/bin/avdmanager create avd   -n anytty-android -k 'system-images;android-35;default;arm64-v8a' -d pixel_6
$ANDROID_SDK_ROOT/emulator/emulator -avd anytty-android -no-window   -no-audio -no-boot-anim -gpu swiftshader_indirect -no-snapshot
```

Run the dev host on a port that is free (the iOS slice usually uses 8787):

```bash
go run ./cmd/anytty-desktop-host   -listen 0.0.0.0:8788 -token devtoken -source screen   -width 1280 -height 720 -fps 30 -inject
```

Build and install an APK pointed at the host. Inside the emulator the Mac is
`10.0.2.2`; a physical device uses the Mac's LAN address:

```bash
cd clients/flutter
flutter build apk --debug   --dart-define=ANYTTY_DESKTOP_HOST=http://10.0.2.2:8788   --dart-define=ANYTTY_DESKTOP_TOKEN=devtoken   --dart-define=ANYTTY_INITIAL_ROUTE=/desktop
adb install -r build/app/outputs/flutter-apk/app-debug.apk
adb shell am start -n com.anytty.app/.MainActivity
```

If the emulator's NAT blocks a P2P ICE pair, the HTTP offer/answer succeeds but
video never starts; check `adb logcat -s AnyTTYDesktopDecoder
AnyTTYDesktopTexture flutter` and the host log for `answer accepted` plus ICE
state. The decoder/UI slice can still be exercised by pointing the client at
`-source test` (ffmpeg synthetic H.264) or by injecting synthetic Annex-B
frames through the same `decodeFrame` channel.

Current limitations: capture uses the main display's aspect (for example
1280×832 on the development Mac); multi-display and per-display scaling are not
done. The ffmpeg avfoundation path remains as a fallback. Signaling is the
token-protected dev HTTP harness; production signaling must run inside the
access layer. Android decoding currently targets the negotiated surface size
and does not handle mid-session resolution changes or secure surfaces.

## Roadmap

1. Phase 0 (done): mobile preview screen, fake transport, input/control UI,
   tests, analyzer.
2. Phase 1 (iOS dev slice done): `access/desktop` Pion host/client, engine-host
   desktop session, C ABI v7, iOS VideoToolbox `FlutterTexture` bridge,
   `NativeDesktopTransport`, dev HTTP signaling, macOS screen capture and
   CGEvent input. Next: access-layer signaling and Android MediaCodec +
   SurfaceProducer.
3. Phase 2: native ScreenCaptureKit and aspect-correct input mapping are in the
   dev host; add multi-display/per-display scaling, 1080p60 and latency stats.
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
- Flutter app on an iOS simulator/device with the dev host: verify the macOS
  screen renders through `Texture`, the header shows connected, and
  pointer/keyboard input moves the Mac cursor / inserts text.
- Flutter app on an Android emulator/device with the dev host: verify the live
  screen renders through the `SurfaceProducer` texture, the decoder logs a
  continuous output format, and a tap/pointer event appears in the Go host log
  (`desktop input: {"type":"pointer",...}`) and moves the Mac cursor.
- `./scripts/check-android-desktop-symbols.sh` (ABI 7
  `anytty_desktop_start/next_video/send_input/close` exported for arm64-v8a,
  armeabi-v7a and x86_64).
- `go test ./access/desktop ./access/engine/binding/enginehost ./cmd/anytty-desktop-host`
  (host/client offer/answer, data channel, H.264 RTP, dev signaling; the
  integration tests skip if ffmpeg or the encoder is unavailable).
- Live screen capture tests (macOS + Screen Recording permission, helper built):
  `ANYTTY_TEST_SCREEN_CAPTURE=1 go test ./cmd/anytty-desktop-host -run 'TestHost(Native)?ScreenSourceProducesVideo'`.
- Verified on the iOS 26.3 simulator: the live macOS screen rendered at
  1280×832, pointer down/up reached the Go host with normalized coordinates,
  CGEvent injection moved the Mac cursor, and the fitted-video input test
  covers letterboxed mapping.
