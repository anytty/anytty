# Remote desktop: client architecture and runbook

Status: production desktop media now uses the authenticated access
`ResourceStream` (the same route/ICE/TURN/auth path as terminal and files).
The endpoint captures and encodes; the Go client engine receives encoded access
units and hands them to MediaCodec/VideoToolbox. The old separate Pion desktop
peer remains only in the `cmd/anytty-desktop-host` HTTP development harness.
iOS/Android development slices have been validated against a real Windows
desktop over Cloud Relay. Windows uses DXGI Desktop Duplication + Intel QSV
H.264; macOS uses ScreenCaptureKit. The endpoint injects pointer/keyboard/text
through CGEvent on macOS and SendInput on Windows.
macOS screen sessions can carry a 48 kHz stereo Opus system-audio track; the
Windows stream is currently video-only.

## Goal

Bring a low-latency remote desktop to AnyTTY:

- hardware capture and video encoding on the endpoint;
- WebRTC media and a reliable input channel between endpoint and client;
- host system audio over Opus with a bounded 40-120 ms client playout buffer;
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
- `domain/desktop_audio.dart` — `DesktopAudioState` diagnostics plus the
  optional `DesktopAudioControls` mute/volume interface. It is exported from
  `desktop_transport.dart`; transports without audio simply do not implement
  the controls.
- `presentation/desktop_session_controller.dart` — shared controller with no
  media policy, reusable by a desktop shell.
- `presentation/desktop_session_screen.dart` — mobile touch/mouse/keyboard
  chrome, orientation-aware fitted video, immersive fullscreen, direct-touch
  and trackpad modes.
- `presentation/interaction/desktop_trackpad_engine.dart` — five-contact
  trackpad state machine: tap/click counts, tap-drag, scroll/inertia,
  magnify/rotate, page-edge swipes, three/four/five-finger dock swipes and
  optional three-finger drag.
- `data/native_desktop_transport.dart` — Go/Pion signaling, stats and
  failure/retry transport.
- `data/desktop_signaling.dart` — authenticated access signaling boundary.
- `data/dev_http_desktop_signaling.dart` — explicit development HTTP harness.
- `data/endpoint_desktop_signaling.dart` — typed access-session commands.
- `data/fake_desktop_transport.dart` + `presentation/fake_desktop_video.dart` —
  local preview/test pattern.

`NativeDesktopTransport` selects the video implementation through
`createDesktopTexturePlatform`:

- iOS/macOS: `MethodChannelDesktopTexturePlatform` + `DesktopTextureBridge.swift`
  (VideoToolbox; native start/poll/close, stats and session-ended events).
- Android: `AndroidDesktopTexturePlatform` (Dart FFI for the Go engine/input;
  method channel only for MediaCodec and the audio device). Kotlin's JNI reader
  pulls Annex-B access units directly from the Go queue and feeds MediaCodec
  decoding into the platform-view `SurfaceView`. A separate
  `DesktopAudioPlayer` thread pulls decoded 20 ms PCM through
  `Java_com_anytty_app_DesktopAudioPlayer_nativeNextDesktopAudio` and writes it
  to a low-latency `AudioTrack`. Pointer input calls
  `anytty_desktop_send_input`; the Go/Pion data channel remains the only input
  path.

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
        │ IOSurface / D3D11 / PipeWire buffers        │ system audio
        ▼                                             ▼
VideoToolbox / NVENC / AMF / VAAPI             48 kHz stereo s16 PCM
        │ Annex-B / AVCC access units                │ 20 ms frames on fd 3
        │                                             ▼
        │                                       Opus CELT encoder (Go)
        ▼                                             │ 96 kbps CBR
Pion WebRTC (video track + Opus track + input data channel)
        ▼
Go/Pion client in AnyTTYClient
        ├─ video → VideoToolbox/MediaCodec → native SurfaceView (Android)
        └─ audio → 40-120 ms jitter buffer + Opus decode → Android AudioTrack
```

## System audio

Audio is negotiated as a second `TrackLocalStaticSample` on the same Pion peer;
video and the input data channel are unchanged. Only `-source screen`
(ScreenCaptureKit) offers it. The deterministic `test` and `ffmpeg-screen`
sources stay video-only, and `endpointhost.Config.DisableAudio` can keep a
screen endpoint audio-free for diagnostics. The Android transport starts its
`AudioTrack` only when the host SDP actually contains an `m=audio` line, so a
video-only session never takes audio focus.

Host path:

- `SCStreamConfiguration.capturesAudio = true` and
  `excludesCurrentProcessAudio = true`, so the helper does not echo AnyTTY's own
  sounds back into the session.
- ScreenCaptureKit's native float/planar buffers are converted with
  `AVAudioConverter` to 48 kHz, stereo, interleaved signed-16 PCM and
  accumulated into exact 960-sample (20 ms) frames.
- Audio travels on child fd 3, not stdout. Each frame is
  `uint32 BE length | "ATAU" | uint32 BE frames | 3840 bytes PCM`. Keeping it
  separate means a slow video sender or a stalled network writer cannot delay
  audio, and vice versa.
- The Go host encodes one Opus packet per 20 ms RTP timestamp with
  `github.com/tphakala/go-opus` 1.1.0 (pure Go, cgo-free CELT encoder, BSD-3),
  CBR 96 kbps at complexity 5. A bounded six-frame queue drops the oldest frame
  instead of accumulating latency; capture/send/drop/encode-error/bitrate
  counters are logged every five seconds as `desktop audio stats`.
- A 3-second no-buffer check logs
  `audio inactive: no sample buffers received` when ScreenCaptureKit starts but
  produces no audio (the usual missing-permission symptom).

Client path:

- The Go/Pion receiver depacketizes Opus, reorders by RTP timestamp, and keeps a
  2-packet (40 ms) startup cushion. The hard bound is 6 packets (120 ms); above
  it the playout cursor skips forward to the 40 ms target. The playout deadline
  advances by exactly one 20 ms frame per play (not by the ticker wake-up
  time), so ordinary scheduler jitter cannot make playout slower than the RTP
  clock and grow the buffer. Small gaps use Opus packet-loss concealment for at
  most four frames, and a completely empty buffer stops playout instead of
  generating endless concealment.
- Decoded PCM is queued to Kotlin in 20 ms frames. `DesktopAudioPlayer` uses an
  `AudioTrack` in `PERFORMANCE_MODE_LOW_LATENCY` with a two-frame native
  buffer (about 40 ms), `USAGE_MEDIA` / `CONTENT_TYPE_MOVIE` and minimal audio
  focus handling. Focus loss pauses and flushes; focus gain resumes from the
  newest queued frame. Mute is applied with `AudioTrack.setVolume` so the queue
  keeps draining; user volume is 0..1 and ducking uses 20%.
- `DesktopAudioControls` exposes `audioState` plus `setAudioMuted` and
  `setAudioVolume`. `DesktopAudioState` reports supported/active/playing,
  track-received, bitrate, jitter depth/ms, decoded/played frames, packets
  lost/late/dropped, PLC/decode errors, engine-queue drops, write errors and
  separate `clientError`/`outputError` fields. A host that offers audio but
  never sends RTP shows `trackReceived == false` rather than pretending to play.

### macOS permissions

Screen capture and system audio are separate grants on current macOS:

1. Open **System Settings → Privacy & Security → Screen & System Audio
   Recording**.
2. Enable the app that launches the capture helper (Terminal/iTerm for
   `anytty-desktop-host`, or the installed AnyTTY endpoint app). On macOS 15+
   this pane explicitly covers system audio; on older releases the UI may call
   it **Screen Recording**, and a screen-only grant can still produce silent
   audio.
3. Quit and restart the host/helper after changing the grant. TCC permissions
   are evaluated when the capture process starts.
4. Input injection still needs **Accessibility**; screen recording does not
   imply it.

A missing audio grant is not fatal to video: the session continues, the helper
logs `audio capture: no audio buffers after 3s`, and the host logs the same
condition with its `HostAudioStats` snapshot. Check `audioTrackReceived` in the
client stats to distinguish "host never sent audio" from an Android output
failure.

## Video recovery and frame quality

The mobile decoder is only useful if a lossy Wi-Fi link can recover without
leaving gray macroblocks or stale frames:

- The stream starts with an IDR, and a reconnect starts a new helper process
  with a fresh IDR. When the Android decoder queue drops a reference frame, the
  transport sends `{"type":"keyframe"}` over the input channel; the endpoint
  writes `keyframe\n` to the helper stdin and the next encoded frame is an IDR
  with VPS/SPS/PPS. There is deliberately no periodic safety IDR: on a static
  desktop a timer-driven keyframe can be paced over hundreds of milliseconds
  and looks like a freeze. Recovery is entirely on demand.
- The helper emits VPS/SPS/PPS (HEVC) or SPS/PPS (H.264) with keyframes, not
  before every P frame. Repeating identical parameter sets on every P frame
  makes some Android MediaCodec implementations reinitialize the reference
  sequence; keyframe repetition lets a decoder recover when the first IDR was
  lost.
- `desktop_session_open.codecs` carries the client's ordered capabilities
  (`["h265","h264"]` for Auto). The endpoint intersects that list with its own
  supported codecs and returns the selected codec in the result. Legacy clients
  that send no list keep the original H.264 behavior.
- The Go Annex-B parser attaches SPS/PPS/SEI to the *following* VCL frame, not
  to the previous frame. This keeps timestamps and parameter sets consistent.
- The H.264/H.265 samplebuilder uses a 256-packet reordering window (an IDR
  plus a high-motion burst) so a delayed packet can be retransmitted rather
  than silently dropping a whole P-frame and corrupting every subsequent frame
  until the next keyframe.
- Android waits for a keyframe before starting MediaCodec, caches VPS/SPS/PPS
  (HEVC) or SPS/PPS (H.264), drops stale frames when the bounded decoder queue
  is full, schedules the native SurfaceView after every decoded frame, and
  rebuilds a stalled decoder at the next keyframe.
- The Android video bridge implements `DesktopTextureMetrics`, so fps,
  bitrate and the stall watchdog are active on Android as well as iOS.
- The desktop host enables Pion send-side GCC, the TWCC RTP header extension,
  and a bounded pacer. The default profile is 1280×832 at 30 fps / 8 Mbps.
  GCC lowers the ScreenCaptureKit encoder bitrate when TWCC feedback indicates
  congestion and never exceeds the profile selected by the user. The ffmpeg
  fallback keeps its launch bitrate; the pacer still shapes its output. The
  pacer admits at most ~80 ms of queued bytes, so a rate drop cannot turn into
  the old multi-second send backlog.

## Input protocol

The reliable ordered `input` data channel carries JSON:

- `{type:"pointer", x, y, button, down, move, clickCount}` — normalized 0..1 coordinates.
- `{type:"wheel", x, y, delta}` — physical mouse wheel pixel delta.
- `{type:"trackpad", gesture, phase, x, y, dx?, dy?, magnification?, rotation?, axis?, progress?}`
  — native trackpad frames. `gesture` is `scroll`, `magnify`, `rotate`,
  `dockSwipe`, `notificationCenter` or `lookUp`; `phase` is `began`, `changed`,
  `ended`, `cancelled`, `momentumBegan`, `momentumChanged` or `momentumEnded`.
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
- **Trackpad** — full Mac-style multi-touch. One finger moves the cursor;
  tap clicks, double/triple tap sets the native click count, long press is a
  right click, and tap-then-drag holds the left button. Two fingers scroll with
  inertia, pinch to magnify, rotate, tap for a right click, or swipe in from the
  right edge for Notification Center. Three fingers swipe for Mission Control,
  App Exposé and Spaces, or tap for Look Up; three-finger drag is an optional
  input-panel switch. Four fingers provide the same system swipes plus
  pinch/spread for Launchpad/Show Desktop. On macOS these are injected as native
  CoreGraphics scroll, magnify, rotate and dock-swipe event phases, including
  the page-swipe gesture stream Safari uses for back/forward. On Windows the
  vertical three/four-finger swipe falls back to Task View/Show Desktop
  shortcuts.
- A hardware mouse/stylus always uses absolute native pointer events, including
  hover and right/middle buttons.

Xiaomi/HyperOS consumes three-finger down as a system screenshot before the app
can see it. The setting is independent of AnyTTY and cannot be overridden by an
app. Use the equivalent four-finger system swipe, or turn off **Settings >
Additional settings > Gesture shortcuts > Take a screenshot > Slide 3 fingers
down**. A canceled three-finger touch shows a one-time hint in the session.

Normal mode allows portrait and landscape. The fullscreen control hides the
system bars and app chrome, fits the video with letterboxing (never cropping),
and keeps a compact floating bar plus the L/R buttons visible. Leaving the
screen restores portrait and the system bars.

## Multi-display

The macOS helper enumerates displays without Screen Recording permission:

```sh
.artifacts/anytty-screen-capture -list-displays
# {"displays":[{"id":1,"name":"Built-in Retina Display",...}, ...]}
```

The endpoint probes that catalog while creating the offer and returns
`displays[]` plus `selected_display_id` in `DesktopSessionOpenResult`. The
client's `DesktopSessionOpenCommand.display_id` selects a display; zero keeps
the legacy primary-display behavior. The Flutter stream panel and the advanced
settings sheet show the standalone `DesktopDisplayPicker`; applying a new
display reconnects the session (mid-session capture switching is deliberately
not attempted).

Capture, encoder aspect and input mapping all use the selected display:
`-display-id` picks the `SCContentFilter`, `ScreenVideoSizeForDisplay` derives
the video aspect from its pixel size, and `ApplyInputAt` scales normalized
coordinates into its point bounds including a non-zero origin. If the selected
display disappears, the helper keeps retrying instead of silently capturing the
main display with mismatched input coordinates.

Manual verification on a Mac with two displays:

1. Build the helper (`make desktop-helper`) and start the endpoint/dev host.
2. Open a desktop session on a phone or the Flutter test harness. The settings
   sheet must list both displays with names/resolutions.
3. Select the secondary display and apply. Video must show the secondary
   desktop, and the reported resolution/aspect must follow that display.
4. Click/tap near each corner and verify the host pointer lands at the same
   relative point on the secondary display, including a display placed above
   or left of the main one (negative origin).
5. Unplug the secondary display while connected. The last frame may remain;
   the helper log shows deferred restarts. Reconnect it and verify capture
   resumes without restarting the endpoint.
6. Send an unknown/stale display id. The endpoint must fall back to the primary
   display and still open a usable session.

## Stats, failure and reconnect

- The transport polls optional `DesktopTextureMetrics` once a second.
- fps is measured from decoded frames; bitrate from received H.264/H.265
  bytes; resolution from the decoder/endpoint. The negotiated codec (`H264` or
  `H265`) is shown in the HUD. Latency is `—` until an end-to-end clock exists.
- Audio diagnostics are exposed separately through `DesktopAudioControls`, not
  mixed into the video HUD. The Android bridge also logs an `audio=playing/muted
  abit=... adec=... aplay=... ajit=... aloss=... aerr=...` summary with each
  stats sample.
- An unexpected peer/decoder close hides the texture immediately and transitions
  to a retryable `failed` state; Retry starts a new offer/answer.
- A post-first-frame stall watchdog (8s by default) covers silent peers.
- The access endpoint wakes the video poller on peer failure/close, so a dead
  session cannot keep a stale "connected" texture.

## Access protocol

`proto/access/apipb/application.proto` adds:

- `desktop_session_open` — sends ordered codec capabilities plus an optional
  `display_id`, and returns the endpoint SDP offer, dimensions, selected
  `codec`, effective view-only mode, the display catalog/selection and a
  `ResourceHandle`;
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
#   -width 1280 -height 832 -fps 30 -bitrate 8000 -codec auto -inject \
#   -pcap /tmp/anytty-video.pcap
```

`-source screen` uses ScreenCaptureKit; `-source ffmpeg-screen` is the
avfoundation fallback; `-source test` is the deterministic test pattern.

### Windows development host (first slice)

Windows uses the `ffmpeg-screen` source with DXGI Desktop Duplication
(`ddagrab`) and Intel QSV. H.264 keeps captured D3D11 frames on the GPU through
`vpp_qsv`. Intel Gen9 HEVC requires the older oneVPL/QSV runtime and a
system-memory handoff; install that build as `ffmpeg-h265.exe` beside the
anytty binary (or set `ANYTTY_DESKTOP_FFMPEG_H265`). H.264 falls back to the
normal `ffmpeg` on `PATH`. Build the host on macOS/Linux with:

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -o anytty-desktop-host.exe ./cmd/anytty-desktop-host
```

On Windows, install an ffmpeg build that contains `ddagrab` and QSV, then run:

```powershell
.\anytty-desktop-host.exe -listen 0.0.0.0:8788 -source ffmpeg-screen `
  -codec auto -inject -width 1280 -height 720 -fps 30 -bitrate 8000 `
  -token devtoken
```

The current first slice is intentionally narrow: primary display only, hardware
H.264/H.265 encoding, pointer/wheel/text/key injection through `SendInput`, and
no system audio. WASAPI loopback and multi-display are follow-up work. Input
into elevated foreground windows can be rejected by Windows UIPI.
For a one-way test network, `ANYTTY_ICE_UDP_PORT` and `ANYTTY_ICE_NAT_IP` can
advertise a development UDP relay; do not use those overrides in production.
`-codec auto` prefers H.265 and falls back to H.264; `-codec h264` forces the
compatibility path. The desktop settings expose 4/6/8/16/24/30 Mbps with
30 fps / 8 Mbps as the default; the endpoint clamps the request to 30 Mbps.
The host starts ScreenCaptureKit at the selected bitrate and GCC can reduce it
at runtime through the helper stdin `bitrate <kbps>` control path.
Screen capture needs macOS Screen & System Audio Recording permission (screen
recording alone may not include audio); input injection needs Accessibility
permission. The dev host keeps the display awake with
`caffeinate`; the capture helper additionally holds
`PreventUserIdleDisplaySleep`, `PreventUserIdleSystemSleep` and
`PreventSystemSleep` assertions and periodically declares user activity. This
prevents an idle display-sleep timer from locking the session during a long
remote view, and wakes a sleeping display when capture is opened. The helper
checks the lock and display state once a second, and rebuilds `SCStream` on a
lock/unlock or sleep/wake transition instead of waiting for the old surface to
resume. The helper's assertions are released when the capture process exits.
`-pcap` writes paced outgoing RTP packets (pre-SRTP) to a classic pcap file; no
VPN or PCAPdroid capture is needed. Summarize it with:

```bash
python3 scripts/analyze-desktop-pcap.py /tmp/anytty-video.pcap \
  --codec h265 --start 10 --duration 15 --json
```

The helper holds the latest ScreenCaptureKit image and emits a low-bitrate
20 fps residual heartbeat while the display is unchanged. It deliberately does
not drop to 1 fps: the client's sample builder flushes incomplete frames after
200 ms, so a 1 fps heartbeat caused repeated recovery-IDR storms. It does not
use a periodic GOP either: the stream starts with an IDR and creates a new IDR
only when the client reports a lost reference/dropped decoder frame. The client
throttles those requests to one per 1.5 s and flushes an incomplete keyframe
only after 600 ms. A 60 fps profile is available; the 30 fps / 8 Mbps profile
remains the default.

`SCStreamConfiguration.queueDepth` is 7, not 2. VideoToolbox keeps captured
sample buffers alive asynchronously while it encodes; with a depth of two the
compositor can run out of free buffers after an idle period and then stops
calling the stream output entirely. The pool is capacity, not a queue of
delay: the helper keeps only the latest frame, encodes it as soon as the
capture callback arrives, and the timer supplies just the idle heartbeat.
Measured on a 1280x832 H.265 session, capture-callback to encoder submission
is p50 0.1 ms / p95 6 ms at 30 fps (p50 0.6-4.8 ms / p95 9-15 ms at 60 fps),
and callback to compressed sample is p50 6 ms / p95 10 ms at 30 fps. Seven
frames would be 117-233 ms; nothing close is observed. The pool costs about
11 MB of IOSurface memory at this resolution, not latency.

The raw-frame path is zero-copy. ScreenCaptureKit hands over an
IOSurface-backed `CVPixelBuffer`; the helper passes that same buffer to
`VTCompressionSessionEncodeFrame` with no scaling, pixel-format conversion, or
`CVPixelBuffer` copy. The only copy is the compressed bitstream (tens of KB)
into `Data` so the helper can prepend VPS/SPS/PPS and the timing SEI;
eliminating it would save microseconds, not milliseconds. A complete sample is
never discarded by a sampled pixel hash: `Complete` is the only signal
ScreenCaptureKit gives that the display changed, and a small terminal line or
scrollbar can fall between hash samples. Static mode is inferred from the
absence of complete samples; the encoder timer supplies the residual
heartbeat. The screenshot watchdog remains a last-resort fallback for a stream
that has already gone silent.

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
  -width 1280 -height 832 -fps 30 -bitrate 8000 -inject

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

The emulator command above uses `-no-audio`, so use a physical Android phone
for playback verification.

#### Manual system-audio check (Mac host + Android phone)

1. Build and re-sign nothing: run `./scripts/build-screen-capture.sh` so the
   helper contains the audio path, then grant the host terminal/AnyTTY endpoint
   **Screen & System Audio Recording** and **Accessibility** permissions and
   restart it.
2. Start `go run ./cmd/anytty-desktop-host -listen 0.0.0.0:8788 -token devtoken
   -source screen -width 1280 -height 832 -fps 30 -bitrate 8000 -inject`, open
   the desktop in the phone app, and confirm video still connects.
3. Play music or a video **on the Mac**. The phone should hear it within roughly
   40-140 ms. Confirm the host logs `desktop audio encoder ready`,
   `audio capture active format=...`, and `desktop audio stats` with
   `frames_sent` increasing. The phone's `adb logcat -s AnyTTYDesktopAudio`
   should show `audio output started` and the bridge stats should show
   `audioTrackReceived=true`, `audioFramesDecoded`/`audioFramesPlayed`
   increasing and `audioJitterMs` mostly 20-60.
4. Use a `DesktopAudioControls` implementation (or temporary debug buttons) to
   mute/unmute and change volume; verify mute silences the phone while
   `audioFramesPlayed` keeps increasing (the queue must keep draining).
5. Start a call or another media app to steal audio focus: playback should pause;
   when focus returns it should resume from the newest frame, not replay old
   audio. On a permission failure, video must continue and the logs must show
   the explicit no-audio warning instead of a supposedly-working silent track.

#### Manual trackpad check (Mac host + Android phone)

1. Select **Trackpad**, **macOS**, and close the input panel.
2. One finger: move the cursor; tap a target; double-tap to open it; long press
   for a right click; tap then immediately drag to drag a window.
3. Two fingers: scroll a long page and check inertia; pinch a map/photo; rotate
   a photo; tap for a right click; swipe in from the right edge to open
   Notification Center.
4. Three fingers up/down: Mission Control / App Exposé. Left/right: Spaces.
   The gesture must not click or scroll the remote. Three-finger tap should
   trigger Look Up in a supporting app. If the downward gesture is ignored,
   enable **System Settings > Mission Control > App Exposé**; macOS treats it
   as a no-op while that option is off.
5. Four fingers: repeat up/down/left/right; pinch in for Launchpad and spread
   out for Show Desktop.
6. On Xiaomi/HyperOS, if three-finger down takes a screenshot instead, use the
   four-finger equivalent or open **Settings > Additional settings > Gesture
   shortcuts > Take a screenshot** and turn off **Slide 3 fingers down**.
7. Toggle **Three-finger drag** in the input panel and verify three fingers move
   the cursor while holding the left button; system three-finger swipes are
   disabled while this is on.
8. The anchor is tap-for-menu and drag-to-move only; it no longer has a
   long-press local-view mode. Use direct-touch pinch for local zoom or the
   Reset control in the Input tab.

### Troubleshooting FAQ

- **Why does a three-finger swipe take a screenshot or open an OEM panel
  instead of reaching macOS?** Android vendors handle some global gestures in
  system services before any app receives the touch stream. AnyTTY cannot
  disable those gestures with public Android APIs, and an overlay or
  accessibility service cannot reliably consume them. Use the four-finger
  equivalent, or turn off the vendor gesture in Settings. The app does not add
  per-ROM gesture hacks; the semantic trackpad protocol is shared across
  devices.
- **Where is the vendor setting?** The path differs by ROM and version. Search
  Settings for "three-finger" or "gesture shortcuts", or look under
  **Additional settings > Gesture shortcuts**. For MIUI/HyperOS, the
  screenshot entry is usually **Settings > Additional settings > Gesture
  shortcuts > Take a screenshot > Slide 3 fingers down**.
- **Why is pan not moving at 1×?** The fitted video has no overflow at 1×, so
  there is nothing to pan. Zoom in first; the pan is clamped to the scaled
  content bounds.
- **Why do I see two cursors on Windows?** The Windows host captures the real
  cursor in the video. The client-side **Local cursor** overlay is only needed
  when the host hides its captured cursor, and it can drift from the Windows
  pointer. Selecting **Windows** as the remote OS turns the local overlay off
  by default; use the desktop-settings switch only if the host does not
  capture its cursor.

For throughput/latency benchmarks the initial offer can be changed at build
time without changing the production default:

```bash
flutter build apk --debug --build-number=3013 \
  --dart-define=ANYTTY_DESKTOP_HOST=http://<mac-lan-ip>:8788 \
  --dart-define=ANYTTY_DESKTOP_TOKEN=devtoken \
  --dart-define=ANYTTY_DESKTOP_FPS=60 \
  --dart-define=ANYTTY_DESKTOP_BITRATE_KBPS=16000
```

The default remains 30 fps / 8 Mbps. The Android decoder prefers a hardware
`*.low_latency` codec when the vendor exposes one and releases output frames
immediately; the old Choreographer presentation queue is only a fallback for
devices that cannot keep up.

Debug cleartext HTTP is allowed only in the debug manifest. A physical device
uses the Mac's LAN address instead of `10.0.2.2`. The old beta.15 APK is kept in
`backups/anytty-beta15-arm64-release.apk`; both APKs use the debug signing key, so
`adb install -r` preserves app data and `adb install -r -d` restores the backup.

### Authenticated access route

```bash
anytty access run --route 0.0.0.0:7331 \
  --desktop-source screen --desktop-width 1280 --desktop-fps 30 \
  --desktop-codec auto --desktop-bitrate 8000
# optional: --desktop-view-only, --desktop-inject
```

Enable the endpoint desktop source explicitly. The device action sheet opens
`/desktop/:endpointId`; Flutter issues typed commands through the Go engine's
authenticated `EndpointSessionClient` and mounts the same texture.
`--desktop-view-only` forces every endpoint session to view-only.

On macOS, the managed access process auto-enables the `screen` source when the
ScreenCaptureKit helper is installed beside the `anytty` executable, or one
directory above it (the development `.artifacts/bin` layout):

```bash
make desktop-helper
cp .artifacts/anytty-screen-capture ~/.local/bin/
anytty access restart
```

`ANYTTY_DESKTOP_SOURCE=test` selects another source, `ANYTTY_DESKTOP_SOURCE=off`
disables the managed endpoint, and `ANYTTY_DESKTOP_SCREEN_HELPER` points at a
helper outside the binary directory. Upgrading the access binary and running
`anytty access restart` is also required when an older host returns
`Command is unsupported or missing`; rebuilding only the Android client is not
enough.


### Frame-pacing diagnostics

The desktop settings sheet exposes a small, objective measurement instead of
relying on "it feels smooth":

- `p95 frame` — 95th percentile interval between decoded frames presented on
  the platform thread (recent 120-frame window).
- `max` — largest interval in that window.
- `jank` — number of intervals above 50 ms.
- `drop` — decoder-queue drops; each one triggers an on-demand keyframe.
- Bitrate is the average encoded payload received in the last stats interval,
  not the configured encoder cap. A static page can legitimately show well
  under 0.1 Mbps; motion fills the cap. The HUD labels a low-rate residual
  stream as `idle` instead of presenting its spacing as full-rate jank.

For a 30 fps source, `p95` should be near 33 ms; for 60 fps, near 17 ms. A
periodic spike (for example once per keyframe) shows up as a high `max` and
`jank` even when average fps looks fine. The client also logs source/decoded
fps and the Android bridge logs the selected hardware codec. Compare a static
window, a scrolling page and a locally playing video; use `-source test` on the
dev host for a deterministic moving pattern.

The 30 fps Bilibili content cannot become true 60 fps. A 1280×832 60 fps
ScreenCaptureKit stream was verified on the physical phone at `p95 21 ms /
max 28 ms / jank 0`, about `7.6 Mbps`, using the vendor low-latency decoder.
Higher-resolution 60 fps and a native surface/overlay presentation path remain
future work; the 30 fps / 8 Mbps profile is still the default.

## Known limitations

- The access Cloud/relay ICE/TURN configuration is not projected onto the
  desktop media peer; direct/LAN routes are verified.
- Per-grant desktop view-only is not a remoteauth scope yet; operator policy
  and session control exist.
- iOS `/desktop/:endpointId` has automated coverage but no on-device run yet.
- The integrated release APK is installed on physical Android test phones.
  The authenticated access route selected H.265 (`codec=h265`) and decoded on
  the first phone at `p95 26–34 ms / max 41–45 ms / jank 0` on the earlier
  1280×832 60 fps profile. That observation predates the 30 fps / 8 Mbps
default and the sender GCC/pacer changes.
  The second phone uses the H.265 dev route and reports decoder drops; the
  keyframe-request path was verified in the dev-host log
  (`desktop capture keyframe requested`) while moving the remote pointer.
  The emulator has no hardware HEVC and advertises only H.264, which exercises
  the client fallback path.
- iOS currently advertises H.264 only and therefore falls back from the
  endpoint's H.265 preference. The iOS HEVC VideoToolbox path is not implemented
  in this slice.
- macOS display selection is implemented. Windows has a native DXGI/QSV helper;
  Linux has an x11grab software-encode path. Linux has no input backend yet, so
  Linux sessions are forced view-only.
- Latency is not measured; fps/bitrate are client decoder/receive values.
- Native trackpad gestures use private CoreGraphics event fields (validated on
  macOS 15). A future macOS may require the IOHIDEvent path; the public
  `CGEvent` API alone cannot create a virtual multi-touch device.
- Notification Center opens by clicking the captured display's menu-bar clock;
  unusual menu-bar layouts may need a different target.
- Three-finger Look Up is sent as Cmd+Ctrl+D rather than a force-click event.
  Smart Zoom (two-finger double tap) is not implemented yet.
- Xiaomi/HyperOS users may need the four-finger alternate or must disable the
  system three-finger screenshot gesture; Android offers no app-level override.
- Keyboard mapping targets ANSI/listed keys; dead keys, layout remapping and
  media keys are unsupported.
- Android does not handle mid-session resolution changes or secure surfaces.
- System audio is implemented for macOS ScreenCaptureKit + Android AudioTrack;
  Windows capture is implemented, and Linux X11 capture is implemented without
  audio or input injection. iOS has no audio sink yet.
- The audio focus/mute/volume API and diagnostics are wired into
  `NativeDesktopTransport`; the stream panel exposes mute, volume and the
  playing/jitter/error status through `DesktopAudioControls`.
- Audio captures the system mix, not per-application streams. The endpoint's
  own process audio is excluded to prevent feedback.
- No clipboard, file transfer, true virtual ViGEm/XInput gamepad, Linux input
  injection, or HDR/4:4:4 in this slice.

## Verification

- `flutter analyze`
- `flutter test test/features/desktop` (includes the native transport audio
  state/control and video-only-offer tests)
- `go test ./access/desktop ./access/desktop/endpointhost ./access/engine/binding/enginehost ./access/engine/binding/cabi/androidlib ./cmd/anytty-desktop-host`
- `go test ./access/desktop -run 'Audio|Opus' -v` (host encode/decode, Opus
  offer, audio E2E over Pion, jitter/PLC/underrun)
- `go test ./access/desktop/endpointhost -run Audio -v` (fd 3 framing and
  malformed/truncated input)
- `go test ./access/desktop -run TestSessionStreamsH265Pattern` (Pion H.265 track/depacketizer)
- `go test ./access/desktop/endpointhost -run TestEndpointStreamsH265TestPattern`
- `./scripts/build-screen-capture.sh` (Swift helper with AVFoundation)
- `./scripts/check-android-desktop-symbols.sh`
- `cd clients/flutter/android && ./gradlew :app:compileDebugKotlin -x buildAnyttyNative`
  (Kotlin compile only; the full APK build needs the Ghostty submodule)
- `flutter build apk --debug` when `third_party/ghostty` is initialized
- iOS simulator dev build of the integration branch; Android API 35 arm64
  emulator showed the live macOS screen, fullscreen/rotation and pointer input.
- System audio was verified end-to-end on JAD-AL00 (Android 12): the dev host
  logged `desktop audio stats capture_active=true frames_sent=218
  frames_dropped=0 encode_errors=0 bitrate_kbps=95`; the phone logged
  `audio output started ... lowLatency=true` and stats showed
  `audioTrackReceived=true`, `audioFramesDecoded`/`audioFramesPlayed` increasing
  at 50 frames/s, `audioBitrateKbps≈95`, and `audioJitterMs` settling at
  20-60 ms with zero packet loss. A direct helper run on the Mac wrote 430
  valid `ATAU` frames (154 non-silent while a system sound played). The APK was
  assembled locally from the arm64 Go JNI library plus the previous terminal
  library because `third_party/ghostty` is not initialized in this worktree;
  the normal `scripts/build-flutter-android-native.sh` path still requires that
  submodule.
- High-motion screen content and H.265 were verified on the physical Android
  phone through the authenticated access route. The HUD reported `H265`,
  `enc 5–7 ms`, `dec 9–10 ms`, and the pacing above after reconnecting with
  parameter sets on keyframes. The emulator (software HEVC, filtered by the
  capability probe) verifies the H.264 fallback path.
- On JAD-AL00 the vendor `c2.qti.hevc.decoder.low_latency` codec with immediate
  output release measured `dec 11–16 ms` at 60 fps and `p95 21–24 ms / jank 0`;
  the 30 fps profile measured `p95 37–42 ms / jank 0`. A simulated display sleep
  caused the expected ScreenCaptureKit stop; the helper deferred the restart
  until wake, rebuilt the stream, and the phone resumed a live frame without a
  host restart.
- `ANYTTY_TEST_SCREEN_CAPTURE=1 go test ./cmd/anytty-desktop-host -run 'TestHost(Native)?ScreenSourceProducesVideo'`.

## Android direct SurfaceView and native overlay layers

Android video uses a native `SurfaceView` as the only path. MediaCodec renders
directly into that surface; Flutter does not composite decoded video through a
`SurfaceProducer`. The legacy Android texture path and its Dart frame pump have
been removed.

Above Flutter, Android runs two native windows:

- a transparent, non-touchable HUD window that draws gamepad controls, mouse
  rails, the semi-transparent anchor, the right-side menu button, edit handles
  and the local cursor;
- a touchable native session-menu window opened from the HUD menu button. It
  owns its row hit-testing and reports the selected action back to Flutter.

Flutter remains the owner of control hit-testing, bindings, the touchpad and
the settings sheets. On Android the old Flutter menu is not rendered; it is
only a fallback for platforms without a native HUD.

## Control overlay architecture

The old anchor/petal/gamepad/settings widgets were removed rather than patched
further. The desktop UI is now built from:

- `controls/desktop_control_config.dart`: serializable actions, buttons,
  sticks, profiles, rail positions and visibility.
- `controls/desktop_control_profiles.dart`: named recipes. A profile stores the
  complete layout, bindings and visibility, so an office recipe can contain
  only shortcut buttons and a game recipe can contain sticks and D-pads.
- `controls/desktop_control_overlay.dart`: one transparent full-screen control
  layer containing the anchor and menu hit targets, add-control menu, controls,
  inline binder and mouse rails. Android paints the session-menu panel in the
  native `DesktopHudMenuView` instead of this Dart fallback.
- `controls/desktop_settings_sheet.dart`: the Stream / Input / Display sheet,
  mounted above the video stack and anchored to the physical phone edge. It
  deliberately has no control-binding list or control editor.

Empty areas of the overlay do not consume pointers. The anchor is the only
entry point: tapping it opens the control menu; drag it to move. Controls are
hidden by default and are enabled from the menu or by adding one, so game icons
do not remain on screen. The mouse rails default to the landscape side rails
and are draggable in layout mode; they use mouse glyphs, not 左/右 text.

Edit mode is entered from the session menu. It freezes remote pointer/keyboard
input with a full-screen barrier. Tapping a control opens a small type-specific
binder; dragging the control moves it and dragging any of its four corner
handles resizes it. Drag deltas accumulate from the gesture start, so a control
does not jump between the finger and its start position. There are no
shape/type conversion or size sliders. The binder can be dragged from its
header or blank background and is clamped inside the physical phone surface,
including the side letterbox rails. Control centers are clamped using their
rendered width/height, so a partially off-screen control is pulled fully back
onto the phone. Selected controls are raised above overlapping controls, and
custom controls are drawn above the side mouse rails. Selecting a different
control replaces the binder. Hiding the gamepad immediately removes all custom
buttons/sticks even while editing; mouse rails have their own visibility
toggle in the same menu.

Controls have fixed types at creation:

- circular key and rectangular key: key/mouse action, label and geometry;
- keyboard stick: four direction bindings (key or mouse), dead zone,
  hysteresis and resize;
- D-pad: four discrete direction zones, direction bindings and resize; no
  dead-zone or look settings;
- mouse-look stick: dead zone, sensitivity and invert X/Y only. It deliberately
  has no keyboard direction bindings and emits relative mouse movement every
  animation frame while held.

Keyboard binding uses physical-key capture, not a grid of click-to-bind keys.
The D-pad flow is: choose a direction, press a key (or choose a mouse button).
There is no long-press binding in normal play mode, because long-press belongs
to game actions. The old full-screen binding editor was removed.

Profiles are saved from the session menu. Switching a profile swaps the whole
layout and bindings. Changing controls updates the active profile. The host
still receives HID keyboard/mouse events; a true virtual XInput/ViGEm device
remains a separate host-driver follow-up.

### Frame-rate support

The desktop settings expose 30, 60, 90 and 120 fps. Android queries
`Display.getSupportedModes()` and only shows rates the panel advertises (plus
30/60 for compatibility). The selected rate is passed to the Windows helper,
which clamps requests to 1–120 fps, and the SurfaceView asks SurfaceFlinger for
the 90/120 Hz cadence when applicable. 30 fps remains the default; 90/120 are
for supported panels and high-motion sessions. The host is change-driven, so a
static desktop still collapses to the 1 fps heartbeat.

Android also runs a decoder watchdog. If the surface is still valid but no
frames have been decoded for several seconds, it restarts the MediaCodec reader
and requests a keyframe. Surface re-creation, activity resume and configuration
changes force a fresh decoder start; this recovers the black-screen state where
the host keeps producing frames but the client reader has stopped, which also
restarts the cursor-style poller.

Cursor artwork is carried as a host control message rather than being baked into
the video path. The host now includes its captured desktop dimensions with the
artwork; the client scales the image and hotspot by `videoWidth/desktopWidth`
before drawing it, so a downscaled 1280-wide stream does not show a cursor at
the host's larger native pixel size. Existing hosts that omit the dimensions
fall back to the old 1:1 size.

The direct SurfaceView uses a single Choreographer callback for `present`
(the next compositor vsync). On the test phone it reported `present 0–8 ms`.
This is still a compositor-timing measurement, not a camera-based glass-to-glass
measurement; use `cap`/`transport` for host-side attribution.

## Unified desktop settings

The sheet has three tabs and is mounted as a root overlay, not inside the video
stack:

- **Stream**: host display, codec, resolution, frame rate, bitrate and audio.
- **Input**: touchpad/direct touch, remote OS, gestures, three-finger drag and
  remote control.
- **Display**: orientation, fit/crop, fullscreen, debug overlay and local cursor.

Control visibility, layout editing and recipes live in the session menu, not in
settings. This keeps the office touchpad path separate from the optional game
controls.

`DesktopTouchMode` defaults to Touchpad, and the labels are `Direct touch` /
`Touchpad` (zh: 直接点击 / 触摸板). The keyboard menu item opens the system
keyboard and streams typing live; there is no separate Send button or one-shot
"send text" dialog. The mouse rail buttons send normal pointer down/up events
at the current cursor; their width/height and shape are configurable, so a rail
can be a large rectangular hit target covering most of a side.

Settings is a root overlay anchored to the physical phone right edge. Android
hides the system bars and uses layout-in-display-cutout mode; the sheet's
interactive content uses a responsive right inset so the close button and all
three tabs remain reachable even when the firmware reserves a side band.

## Linux X11 source

On Linux, `-source ffmpeg-screen` now uses `x11grab` from `$DISPLAY` (default
`:0.0`) with the requested resolution/cadence and a software H.264/H.265
encoder. It is the portable X11 bring-up path; VA-API/NVENC probing is a
follow-up so the first implementation does not silently select a missing
device. macOS/Windows command construction is unchanged. Cursor mode commands
are forwarded to the helper; the Windows direct-GPU path relies on the local
cursor artwork overlay, while the CPU fallback draws the captured cursor.
## Roadmap

1. Phase 0 (done): preview, fake transport, input/control UI, tests.
2. Phase 1 (done): Go/Pion host/client, C ABI v7, iOS H.264 VideoToolbox,
   Android H.264/H.265 MediaCodec with a native SurfaceView and native HUD/menu,
   authenticated access signaling, ScreenCaptureKit, input and metrics/retry.
   H.265 Auto/fallback, on-demand keyframe recovery and the physical Android
   access route are verified. Next: adopt shared control tokens, add native
   accessibility/tests, and continue iOS HEVC.
3. Phase 2: macOS system audio (done in this slice), in-place display switching
   without reconnect, per-display scaling controls, 1080p60, end-to-end
   latency, secure surfaces.
4. Phase 3: Linux input injection and VA-API/NVENC probing, iOS audio output,
   ViGEm gamepad, HDR/4:4:4, TURN tuning.
5. Phase 4: optional Moonlight/GameStream compatibility or a desktop GUI shell.

## Open-source options

Preferred (permissive): Pion (MIT), GStreamer (LGPL), OpenH264/libvpx (BSD),
flutter_webrtc (MIT), PipeWire (MIT), robotgo/enigo/libei (MIT), FreeRDP
(Apache-2.0).

Reference only: Sunshine/Moonlight (GPLv3), RustDesk (AGPL-3.0), KasmVNC (GPL),
Selkies/Neko (MPL-2.0 references). Do not statically link GPL/AGPL code into the
closed/private parts.

### Airhand design reference

[Airhand](https://github.com/sqlpxc/airhand) 0.4.1 is MIT-licensed and was
reviewed while building this desktop path. We compared its latest-frame-only
policy, locally drawn pointer, timestamped input expiry, capture-time video
pacing, power assertions, ScreenCaptureKit buffer depth, and lock-state stream
rebuild against the AnyTTY implementation. Those ideas are reflected in the
existing backpressure/input/cursor behavior where the WebRTC transport allows
them; no Airhand source code is vendored or copied. AnyTTY continues to use
Pion/WebRTC plus the native Android decoder and screen-capture helper.

## Trackpad implementation references

macOS does not expose a public API for creating a virtual multi-touch device:
`IOHIDUserDevice` digitizers are gated behind an Apple-issued entitlement. The
shipping path is therefore the same one used by other remote-trackpad projects:
recognize touches on the client, then synthesize the private CoreGraphics
gesture events a real trackpad would send. The host needs Accessibility
permission, but no additional entitlement.

Public projects studied for event layout and gesture arbitration:

- [`theofanisv/touch-bridge`](https://github.com/theofanisv/touch-bridge)
  (MIT) — trackpad recognizer, scroll/pinch/rotate phases, dock-swipe and
  page-swipe CoreGraphics fields.
- [`oomol-lab/dockswipe`](https://github.com/oomol-lab/dockswipe) (MIT) —
  standalone DockControl/companion event pair for Mission Control, Spaces,
  Launchpad and Show Desktop.
- [`Gojaehyeon/trackphone`](https://github.com/Gojaehyeon/trackphone) —
  iPhone-to-Mac touch stream, gesture engine and event injector.
- [`Kyome22/OpenMultitouchSupport`](https://github.com/Kyome22/OpenMultitouchSupport)
  (MIT) — reading raw built-in trackpad contacts through the private
  `MultitouchSupport` framework; useful for future host-side diagnostics.
- [`koshi545/HIDTouch`](https://github.com/koshi545/HIDTouch) — documents why a
  virtual HID digitizer is blocked without an Apple entitlement, and why the
  CGEvent gesture path is the practical one.

The implementation here is independent; the projects above are references for
event field numbers and recognizer behavior.
