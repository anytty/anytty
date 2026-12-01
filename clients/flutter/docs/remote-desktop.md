# Remote desktop: client architecture and runbook

Status: iOS and Android development slices run against a real macOS screen. The
Go/Pion client owns SDP/ICE, the reliable input data channel and H.264
depacketization. iOS decodes with VideoToolbox and Android with MediaCodec into
a Flutter texture. The endpoint captures with ScreenCaptureKit (ffmpeg
avfoundation fallback) and injects pointer/keyboard/text through CGEvent.
Production signaling is a typed desktop resource on the authenticated access
session; the HTTP bearer-token host is development-only.

## Goal

Bring a low-latency remote desktop to AnyTTY:

- hardware capture and video encoding on the endpoint;
- WebRTC media and a reliable input channel between endpoint and client;
- touch, mouse and keyboard input over the data channel;
- view-only/control permissions through the existing access layer;
- mobile first, with a session layer reusable by a future desktop GUI.

The TUI remains terminal-only. It can open desktop sessions, but the graphics
surface belongs to Flutter/Web.

## Client abstraction

The feature lives in `lib/src/features/desktop`:

- `domain/desktop_session.dart` — transport-independent state, input events,
  nullable stats and control mode.
- `domain/desktop_transport.dart` — the media/session boundary. A transport
  owns connect/close, the video surface, stats and input delivery.
- `presentation/desktop_session_controller.dart` — shared controller with no
  media policy, reusable by a desktop shell.
- `presentation/desktop_session_screen.dart` — mobile touch/mouse/keyboard
  chrome, orientation-aware fitted video, immersive fullscreen, direct-touch
  and trackpad modes, on-screen left/right buttons and a two-finger scroll.
- `data/native_desktop_transport.dart` — Go/Pion signaling, stats and
  failure/retry transport.
- `data/desktop_signaling.dart` — authenticated access signaling boundary.
- `data/dev_http_desktop_signaling.dart` — explicit development HTTP harness.
- `data/endpoint_desktop_signaling.dart` — typed access-session commands.
- `data/fake_desktop_transport.dart` + `presentation/fake_desktop_video.dart` —
  local preview/test pattern.

`NativeDesktopTransport` selects the texture implementation through
`createDesktopTexturePlatform`:

- iOS/macOS: `MethodChannelDesktopTexturePlatform` + `DesktopTextureBridge.swift`
  (VideoToolbox; native start/poll/close, stats and session-ended events).
- Android: `AndroidDesktopTexturePlatform` (Dart FFI for the Go engine/input;
  method channel only for MediaCodec). A worker isolate polls
  `anytty_desktop_next_video`, sends Annex-B access units to Kotlin, and Kotlin
  owns a `TextureRegistry.SurfaceProducer` + MediaCodec decoder thread. Pointer
  input calls `anytty_desktop_send_input`; the Go/Pion data channel remains the
  only input path.

Routes:

- `/` — the normal product entry point; the device list.
- `/desktop/:endpointId` — authenticated access route, opened from the device
  action sheet. Product builds do not force a route with
  `ANYTTY_INITIAL_ROUTE`.
- `/desktop` — Phase 0 preview, or the explicit `ANYTTY_DESKTOP_HOST`
  development harness from Settings ("Remote desktop preview").

## Host pipeline

```
ScreenCaptureKit / Graphics Capture / PipeWire
        │ IOSurface / D3D11 / PipeWire buffers
        ▼
VideoToolbox / NVENC / AMF / VAAPI (H.264/HEVC/AV1)
        │ Annex-B / AVCC access units
        ▼
Pion WebRTC (video track + input data channel)
        ▼
Go/Pion client in AnyTTYClient → VideoToolbox/MediaCodec → Flutter texture
```

## Video recovery and frame quality

The mobile decoder is only useful if a lossy Wi-Fi link can recover without
leaving gray macroblocks or stale frames:

- ScreenCaptureKit forces an IDR every `fps/4` (about 250 ms at 30 fps), so a
  client can recover quickly after packet/frame loss.
- The helper emits SPS/PPS only with keyframes, not before every P frame.
  Repeating identical parameter sets on every P frame makes some Android
  MediaCodec implementations reinitialize the reference sequence.
- The Go Annex-B parser attaches SPS/PPS/SEI to the *following* VCL frame, not
  to the previous frame. This keeps timestamps and parameter sets consistent.
- The H.264 samplebuilder allows a larger reordering window (512 packets) so a
  delayed packet can be retransmitted rather than silently dropping a whole
  P-frame and corrupting every subsequent frame until the next IDR.
- Android waits for an IDR before starting MediaCodec, drops stale frames when
  a keyframe arrives, schedules the `SurfaceProducer` after every decoded
  frame, and rebuilds a stalled decoder at the next IDR.
- The Android texture bridge implements `DesktopTextureMetrics`, so fps,
  bitrate and the stall watchdog are active on Android as well as iOS.

## Input protocol

The reliable ordered `input` data channel carries JSON:

- `{type:"pointer", x, y, button, down, move}` — normalized 0..1 coordinates.
- `{type:"wheel", x, y, delta}` — pixel delta.
- `{type:"key", keyCode, down, text?}` — `keyCode` is the USB HID usage.
- `{type:"text", text}` — unicode IME/paste.
- `{type:"control", mode:"control"|"viewOnly"}` — dev-host control hint.

iOS/Android send text, key and pointer events; the host maps USB HID usages to
macOS virtual key codes, tracks modifiers and releases held buttons/modifiers on
view-only or teardown. `view-only` is enforced by the endpoint (input dropped
before the platform adapter), not only by the Flutter toggle.

The Flutter input layer has two touch models plus native hardware mouse:

- **Tap** — a touch clicks at the pressed point; drag becomes a left-button
  drag, long press is a right click.
- **Trackpad** — a touch moves an absolute cursor by its delta; tap-to-click,
  long press right click, two-finger scroll, and visible L/R buttons at the
  bottom-right.
- A hardware mouse/stylus always uses absolute native pointer events, including
  hover and right/middle buttons.

Normal mode allows portrait and landscape. The fullscreen control hides the
system bars and app chrome, fits the video with letterboxing (never cropping),
and keeps a compact floating bar plus the L/R buttons visible. Leaving the
screen restores portrait and the system bars.

## Stats, failure and reconnect

- The transport polls optional `DesktopTextureMetrics` once a second.
- fps is measured from decoded frames; bitrate from received H.264 bytes;
  resolution from the decoder/endpoint. Latency is `—` until an end-to-end
  clock exists.
- An unexpected peer/decoder close hides the texture immediately and transitions
  to a retryable `failed` state; Retry starts a new offer/answer.
- A post-first-frame stall watchdog (8s by default) covers silent peers.
- The access endpoint wakes the video poller on peer failure/close, so a dead
  session cannot keep a stale "connected" texture.

## Access protocol

`proto/access/apipb/application.proto` adds:

- `desktop_session_open` — returns the endpoint SDP offer, dimensions,
  effective view-only mode and a `ResourceHandle`;
- `desktop_session_answer` — applies the client answer;
- `desktop_session_control` — changes view-only;
- `desktop_session_close` / `release_resource` — tears down capture and peer.

Commands travel on the authenticated access session. SDP/ICE/DTLS/SRTP and the
input data channel remain in the endpoint/client Pion peers. Revoking the access
grant closes the transport and every bound desktop peer.

## Runbook

Build the ScreenCaptureKit helper once:

```bash
./scripts/build-screen-capture.sh
# or: make desktop-helper
```

Start the development host:

```bash
make desktop-host
# equivalent:
# go run ./cmd/anytty-desktop-host \
#   -listen 0.0.0.0:8787 -token devtoken -source screen \
#   -width 1280 -height 720 -fps 30 -inject
```

`-source screen` uses ScreenCaptureKit; `-source ffmpeg-screen` is the
avfoundation fallback; `-source test` is deterministic test-pattern H.264.
Screen capture needs macOS Screen Recording permission; input injection needs
Accessibility permission. The host keeps the display awake with `caffeinate`.

### iOS

```bash
cd clients/flutter
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer \
flutter run -d <device-or-simulator-id> \
  --dart-define=ANYTTY_DESKTOP_HOST=http://<mac-lan-ip>:8787 \
  --dart-define=ANYTTY_DESKTOP_TOKEN=devtoken \
  --dart-define=ANYTTY_INITIAL_ROUTE=/desktop
```

### Android

```bash
./scripts/build-flutter-android-native.sh
./scripts/check-android-desktop-symbols.sh
$ANDROID_SDK_ROOT/emulator/emulator -avd anytty-android -no-window \
  -no-audio -no-boot-anim -gpu swiftshader_indirect -no-snapshot

go run ./cmd/anytty-desktop-host \
  -listen 0.0.0.0:8788 -token devtoken -source screen \
  -width 1280 -height 720 -fps 30 -inject

cd clients/flutter
# Product-shaped build: devices start at the device list; no forced route.
flutter build apk --debug --build-number=3013

# Optional on-device dev preview: no forced route either. The explicit dev
# host is reachable from Settings -> Remote desktop preview.
flutter build apk --debug --build-number=3013 \
  --dart-define=ANYTTY_DESKTOP_HOST=http://<mac-lan-ip>:8788 \
  --dart-define=ANYTTY_DESKTOP_TOKEN=devtoken

adb install -r build/app/outputs/flutter-apk/app-debug.apk
adb shell am start -n com.anytty.app/.MainActivity
```

Debug cleartext HTTP is allowed only in the debug manifest. A physical device
uses the Mac's LAN address instead of `10.0.2.2`. The old beta.15 APK is kept in
`backups/anytty-beta15-arm64-release.apk`; both APKs use the debug signing key, so
`adb install -r` preserves app data and `adb install -r -d` restores the backup.

### Authenticated access route

```bash
anytty access run --route 0.0.0.0:7331 \
  --desktop-source screen --desktop-width 1280 --desktop-fps 30
# optional: --desktop-view-only, --desktop-inject
```

Enable the endpoint desktop source explicitly. The device action sheet opens
`/desktop/:endpointId`; Flutter issues typed commands through the Go engine's
authenticated `EndpointSessionClient` and mounts the same texture.
`--desktop-view-only` forces every endpoint session to view-only.


### Frame-pacing diagnostics

The desktop settings sheet exposes a small, objective measurement instead of
relying on "it feels smooth":

- `p95 frame` — 95th percentile interval between decoded frames presented on
  the platform thread (recent 120-frame window).
- `max` — largest interval in that window.
- `jank` — number of intervals above 50 ms.

For a 30 fps source, `p95` should be near 33 ms; for 60 fps, near 17 ms. A
periodic spike (for example once per keyframe) shows up as a high `max` and
`jank` even when average fps looks fine. The client also logs source/decoded
fps and the Android bridge logs the selected hardware codec. Compare a static
window, a scrolling page and a locally playing video; use `-source test` on the
dev host for a deterministic moving pattern.

The 30 fps Bilibili content cannot become true 60 fps. The remaining 60 fps
work is native surface/overlay presentation, not the H.264 transport.

## Known limitations

- The access Cloud/relay ICE/TURN configuration is not projected onto the
  desktop media peer; direct/LAN routes are verified.
- Per-grant desktop view-only is not a remoteauth scope yet; operator policy
  and session control exist.
- iOS `/desktop/:endpointId` has automated coverage but no on-device run yet.
- The integrated debug APK (versionCode 3013) is installed on the physical
  Android phone with existing app data preserved; the on-device video/access
  route check is still pending. The emulator and the real phone's hardware
  decoder are different code paths.
- Capture uses the main display's aspect (e.g. 1280×832); multi-display and
  per-display scaling are not done.
- Latency is not measured; fps/bitrate are client decoder/receive values.
- No pinch/zoom, middle-click touch, or momentum scrolling.
- Keyboard mapping targets ANSI/listed keys; dead keys, layout remapping and
  media keys are unsupported.
- Android does not handle mid-session resolution changes or secure surfaces.
- No clipboard, file transfer, audio, gamepad, HDR/4:4:4 or Windows/Linux host
  capture in this slice.

## Verification

- `flutter analyze`
- `flutter test test/features/desktop` (24 tests in the integrated branch)
- `go test ./access/desktop ./access/desktop/endpointhost ./access/server ./access/engine/binding/enginehost ./cmd/anytty-desktop-host`
- `./scripts/check-android-desktop-symbols.sh`
- `flutter build apk --debug`
- iOS simulator dev build of the integration branch; Android API 35 arm64
  emulator showed the live macOS screen, fullscreen/rotation and pointer input.
- High-motion screen content was verified on the emulator after the keyframe,
  parameter-set, parser and samplebuilder fixes; the Android debug APK with the
  existing device list was installed on the phone (versionCode 3013).
- `ANYTTY_TEST_SCREEN_CAPTURE=1 go test ./cmd/anytty-desktop-host -run 'TestHost(Native)?ScreenSourceProducesVideo'`.

## Roadmap

1. Phase 0 (done): preview, fake transport, input/control UI, tests.
2. Phase 1 (dev slices done): Go/Pion host/client, C ABI v7, iOS
   VideoToolbox, Android MediaCodec/SurfaceProducer, authenticated access
   signaling, ScreenCaptureKit, input and metrics/retry. Next: Cloud TURN,
   on-device access-route and physical Android verification.
3. Phase 2: multi-display/per-display scaling, 1080p60, end-to-end latency,
   secure surfaces.
4. Phase 3: Windows/Linux host capture, audio, gamepad, HDR/4:4:4, TURN tuning.
5. Phase 4: optional Moonlight/GameStream compatibility or a desktop GUI shell.

## Open-source options

Preferred (permissive): Pion (MIT), GStreamer (LGPL), OpenH264/libvpx (BSD),
flutter_webrtc (MIT), PipeWire (MIT), robotgo/enigo/libei (MIT), FreeRDP
(Apache-2.0).

Reference only: Sunshine/Moonlight (GPLv3), RustDesk (AGPL-3.0), KasmVNC (GPL),
Selkies/Neko (MPL-2.0 references). Do not statically link GPL/AGPL code into the
closed/private parts.
