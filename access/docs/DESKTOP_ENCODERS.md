# Desktop encoder backends and multi-GPU selection

Status: design note. The current Windows production path is the native Intel
DXGI + QSV helper. The backend abstraction is intentionally not wired yet.

## Why not one universal zero-copy library?

There is no single library that captures DXGI, selects an arbitrary
NVIDIA/AMD/Intel adapter, and performs zero-copy hardware encode on every
vendor.

- Intel oneVPL / Media SDK: Intel only.
- NVIDIA Video Codec SDK (NVENC): NVIDIA only. Direct D3D11 input requires a
  D3D11/CUDA interop step.
- AMD AMF: AMD only, but accepts D3D11 textures directly.
- Microsoft Media Foundation: the OS-level generic abstraction. NVIDIA NVENC,
  Intel Quick Sync and AMD AMF all install hardware encoder MFTs. This is the
  best cross-vendor zero-copy path on Windows when the driver provides the
  requested codec.
- FFmpeg/libavcodec: a practical command/encoding layer, but its capture to
  vendor-encoder interop is less uniform than Media Foundation on Windows.
  Keep it as a development/fallback path, not the primary multi-GPU design.
- GStreamer: a complete cross-vendor pipeline exists through the D3D11,
  QSV, NVENC/AMF and Media Foundation plugins, but it adds a large runtime
  and makes per-frame latency and queue control less direct.

## Reference implementation: Airhand

The MIT-licensed Airhand project has a working Windows design worth following:

- `client/src-tauri/src/host/encoder/mf.rs`: Media Foundation hardware MFT
  encoder for NVENC, Quick Sync and AMF.
- `client/src-tauri/src/host/capture/dxgi.rs`: per-display DXGI capture on the
  adapter that actually owns the output; D3D11 video processor scaling,
  rotation and BGRA→NV12.
- `client/src-tauri/src/host/capture/dxgi/hybrid.rs`: hybrid-GPU handling,
  including the undocumented DXGI GPU-preference query hook.

Key details:

- Enumerate with `MFTEnumEx(MFT_CATEGORY_VIDEO_ENCODER,
  MFT_ENUM_FLAG_HARDWARE, ...)`; only advertise a codec whose hardware MFT
  actually passes a smoke test.
- Match encoder and capture adapter with `MFT_ENUM_ADAPTER_LUID` and the
  capture `IDXGIAdapter` LUID.
- GPU zero-copy: `ID3D11VideoProcessor` → NV12 texture →
  `MFCreateDXGISurfaceBuffer` → `IMFDXGIDeviceManager` → encoder MFT. No
  vendor SDK and no CPU readback.
- Set `MF_LOW_LATENCY`, `CODECAPI_AVLowLatencyMode`, low-delay VBR (or CBR),
  zero B pictures and a long GOP.
- Fall back from the requested hardware codec to hardware H.264, then to
  software OpenH264. H.264 is the universal floor.
- Capture only when the desktop changed (`LastPresentTime`), not at a fixed
  30/60 fps; draw the cursor as a separate overlay only when requested.
- On hybrid systems, prevent DXGI from moving outputs according to the
  process GPU preference. Airhand hooks
  `NtGdiDdDDIGetCachedHybridQueryValue` (the same approach as Sunshine) so
  each output stays under the adapter that physically drives it.

## Intended backend order

The endpoint should probe actual capability at startup, not infer it from the
GPU marketing name.

1. Media Foundation hardware MFT for the requested codec, matched to the
   capture adapter LUID.
2. Native Intel QSV: keep as the Intel HEVC fast path because some Gen9
   drivers expose HEVC through Media SDK but not as an HEVC MFT.
3. Media Foundation hardware H.264.
4. Native Intel QSV H.264 (or current FFmpeg QSV fallback).
5. Software H.264 (OpenH264/libx264); H.265 software only as a last resort.

## Multi-GPU selection

Windows exposes adapters as DXGI adapter LUIDs and outputs as DXGI output
indices. A multi-GPU machine may have:

- integrated Intel GPU driving the display, discrete NVIDIA GPU idle;
- discrete GPU driving all outputs;
- one output per adapter;
- a virtual display adapter (for example GameViewer) in the adapter list.

The selection model should be:

```text
--desktop-adapter auto | <luid> | <adapter-index>
--desktop-output <dxgi-output-index>
```

`auto` chooses the adapter that owns the requested output and meets the
selected encoder's requirements. An explicit LUID is stable across reboots;
an adapter index is not. The helper should report the adapter LUID, vendor,
name, and output rectangle in its display catalog.

Per-backend notes:

- Media Foundation: use an `IMFDXGIDeviceManager` created from the chosen
  D3D11 device, then filter MFTs by `MFT_ENUM_ADAPTER_LUID`. This is the
  preferred zero-copy path for NVIDIA/AMD.
- QSV: `MFXInit`/oneVPL must use the same Intel adapter's D3D11 device.
- AMF/NVENC directly: only needed if Media Foundation does not expose the
  desired codec or quality; use the vendor SDK and match the adapter LUID.
- FFmpeg: use `-init_hw_device` with the selected device and verify the
  encoder smoke test; NVENC also has `-gpu` selection.

An explicit encoder adapter can differ from the adapter driving the display.
That requires a cross-adapter copy or a shared texture. The default should
therefore be "the adapter that owns the selected output"; an explicit encoder
adapter is an advanced option with a documented cost.

## Media Foundation vs direct vendor SDK

Media Foundation hardware encoders are normally vendor MFTs wrapping the same
hardware encode block as NVENC/AMF/QSV. The encode cost is therefore close to a
direct SDK; the differences are pipeline overhead and control:

- MF adds COM/media-sample/event handling. A synchronous vendor SDK can be
  slightly faster and can expose more per-frame controls.
- MF can still be zero-copy on Windows through
  `IMFDXGIDeviceManager` + `MFCreateDXGISurfaceBuffer`, so there is no inherent
  GPU readback penalty.
- Driver MFTs may add their own one-frame async buffering or quality defaults.
  `MF_LOW_LATENCY`, low-delay rate control, no B frames and a smoke test are
  required to keep them honest.
- The expected difference between MF and a vendor SDK is on the order of a few
  milliseconds, not the dominant cost. Breadth and LUID matching usually win
  over hand-written NVENC/AMF/QSV paths.

Keep the native Intel QSV path where Media Foundation does not expose the
requested codec (notably HEVC on this Gen9 machine). Use MF as the primary
cross-vendor path.

## Pure Go implementation

A pure-Go DXGI + D3D11 + Media Foundation encoder is technically possible
through `syscall`/`x/sys/windows` and manually defined COM vtables, but it is
not a good trade-off:

- D3D11, DXGI, Media Foundation and CodecAPI expose a large COM surface. Every
  interface, GUID, packed struct, HRESULT and callback would need to be
  hand-maintained.
- GPU driver bugs/crashes would occur inside the long-lived Go access process.
  A separate helper process isolates them.
- Debugging vtable/ABI mistakes is much harder than in the C++ helper.
- Existing Go COM libraries cover OLE/COM basics, not a complete
  D3D11/Media Foundation encoder stack.

The practical split is: native C++ helper for capture/encode, pure Go for
transport, negotiation, adapter/backend probing and process supervision. If
the native language is the concern, Rust with the `windows` crate is also
viable (Airhand), but it is still a native helper, not pure Go.

If a pure-Go path is required later, restrict it to the capability probe
(DXGI adapter/output enumeration and MFT enumeration) while keeping encode in
the native helper.

## Safe fallback behavior

- Never advertise a codec/backend until a short encode probe succeeds.
- Keep H.264 as the universal fallback.
- If the native helper is Intel-only and the machine is not Intel, the managed
  access process must select the FFmpeg backend instead of starting the helper
  and producing a black desktop.
- Cache the probe result per GPU/driver change; probing every session adds
  startup latency.

## Measured latency budget (Windows QSV → Android)

The unified access stream now runs the same NTP-style clock exchange over the
reliable desktop control stream as the legacy Pion path. This makes the HUD
values attributable instead of guessed:

- `hostEnc`: host capture timestamp → encode completion (`encodeWallUs - captureWallUs`).
- `transport`: encode completion → Android decoder output callback.
- `captureToLocal` (`cap`): host capture timestamp → Android decoder output callback.
- `decode`: feeder input → decoder output callback; `codecDec` is the
  MediaCodec-only portion.
- `present`: decoder output callback → the next committed vsync (Choreographer,
  measured with `System.nanoTime`).

Measured on the Intel UHD630 host at 1280×720 H.265, 30 fps change-only capture,
Android Qualcomm `c2.qti.hevc.decoder.low_latency`:

| Stage | Observed |
| --- | --- |
| Host encode | 7–9 ms |
| Network + client queue + decode (`transport`) | 12–27 ms |
| Decode total / MediaCodec | 8–18 / 6–13 ms |
| Presentation handoff (`present`) | 9–16 ms |
| Capture → decoder callback (`cap`) | 20–35 ms |
| Pair RTT | 4–8 ms |

The external ~32 ms glass-to-glass measurement is therefore consistent with
roughly `captureToLocal + present`. The remaining ~10 ms is primarily Android
display handoff through the Flutter `SurfaceProducer` texture, not encoder or
decoder work. A 60 fps offer was also tested: QSV encode rose to ~8.3 ms p50 and
presentation did not fall, so 30 fps remains the default; 60 fps is still
selectable for motion-heavy sessions.

The Android client now uses a direct native `SurfaceView` output instead of the
Flutter `SurfaceProducer` texture. The platform view is intentionally placed
under Flutter overlays (HUD, petals, editable gamepad and shortcut widgets);
pointer input remains in Dart. The direct path uses one Choreographer handoff
callback (`present 0–8 ms` on the test phone) instead of the texture path's
two callbacks (`9–16 ms`). The gamepad layer currently emits HID keyboard
usages; true virtual XInput needs a host ViGEm/driver backend.

## Linux X11 source

`source=ffmpeg-screen` on Linux launches `ffmpeg -f x11grab` with the requested
size/rate/bitrate and `libx264` (or `libx265` for H.265). This is a portable
software-encode bring-up path that works without assuming VA-API/NVENC device
nodes. Hardware probing is a follow-up: it should enumerate `/dev/dri` and
`ffmpeg -encoders`, then fall back to software without breaking the session.
The capture helper receives `cursor on/off` on stdin; X11 grab includes the
mouse by default, while Windows direct GPU uses ATCU cursor artwork and the
local client cursor overlay. Linux sessions are forced view-only because no
XTest/uinput input backend is implemented yet; H.265 is advertised only when
`ffmpeg -h encoder=libx265` succeeds.

## TODO

- [ ] Add `-probe`/display catalog with adapter LUID and vendor to the native
      helper.
- [ ] Add a backend interface in the Go endpoint host.
- [ ] Wire FFmpeg NVENC/AMF/MF fallback and codec advertisement.
- [ ] Add explicit adapter/output selection to the Windows access config.
- [ ] Evaluate direct D3D11 interop for AMF and NVENC; measure the cost of the
      fallback readback path.
