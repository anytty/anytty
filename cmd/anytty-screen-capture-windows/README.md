# Windows native screen capture helper

`anytty-screen-capture-windows.exe` captures one display with DXGI Desktop
Duplication and encodes H.264/H.265 with Intel QSV. It is launched by the Go
endpoint host and writes either Annex-B or `ATF1` framed access units to stdout.

## H.264/H.265 path

The zero-copy path keeps the duplicated BGRA texture on the D3D11 device,
converts/scales it to NV12 with `ID3D11VideoProcessor`, and feeds the NV12
texture to the Intel Media SDK/QSV encoder. The encoder input pool uses D3D11
surfaces, so no captured frame is read back to the CPU. The only GPU copy is
the video-processor output to an encoder-target texture; this is required on
Gen9 because the video processor and encoder expose different D3D11 bind flags.

## PyroWave path

`-codec pyrowave` has a capability-gated GPU path plus two CPU fallbacks:

1. **R8 plane-split GPU path (default when available).** The duplicated BGRA
   texture is converted/scaled to exact-size NV12 by the D3D11 video processor,
   then a D3D11 compute shader copies the NV12 luma and chroma planes into
   three shared R8 textures. PyroWave imports those R8 textures into Vulkan
   (`VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D11_TEXTURE_BIT`) and encodes them with
   `pyrowave_encoder_encode_gpu`. No captured frame is read back to the CPU.
2. **NV12 staging fallback.** If GPU import or the compute path is unavailable,
   the NV12 texture is copied to a staging texture and mapped directly as
   PyroWave's `PYROWAVE_CPU_BUFFER_FORMAT_NV12` input. This still avoids the
   BGRA readback and per-pixel BGRA -> NV12 conversion.
3. **BGRA CPU fallback.** If D3D11 video processing is unavailable, the old
   BGRA readback plus full-range BT.601 CPU conversion remains available.

At startup the helper probes, and logs, the Vulkan external-memory features that
the path depends on:

- D3D11 NV12 and R8 external image importability
- optional D3D12 NV12 resource importability for a future D3D12 capture source
- D3D11 shared-fence creation and D3D12-fence semaphore importability
- `VK_KHR_external_memory_win32` / `VK_KHR_external_semaphore_win32`

The GPU path uses a D3D11 fence exported as a Vulkan timeline semaphore when the
driver supports `VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_D3D12_FENCE_BIT`. Otherwise
it uses an explicit D3D11 event wait. The R8 path needs no host-visible Vulkan
memory; the staging fallback relies on D3D11's staging/map implementation.

### Direct NV12 import (opt-in)

`-pyro-direct-nv12` attempts to import the NV12 video-processor texture directly
instead of splitting it into R8 planes. It is restricted to discrete GPUs and
is not the default because Intel's UHD 630 Windows Vulkan driver (31.0.101.2127,
Vulkan 1.3.215) advertises NV12 D3D11 import but crashes with an access
violation in `vkBindImageMemory`. A raw-Vulkan probe created the image and
imported/allocated its memory successfully for every usage/flag variant tested,
then crashed in `vkBindImageMemory`, so this is a driver issue rather than a
PyroWave wrapper issue. The opt-in path is intended for NVIDIA/AMD/Intel Arc
validation on newer drivers.

The same host reports `d3d12-fence-sem=0`, so D3D11 fences cannot be imported as
Vulkan timeline semaphores and the GPU path uses an explicit D3D11 event wait.
The probe also reports `d3d12-nv12=0`; a future D3D12 capture path can reuse
`PyroWaveGpuEncoder::ImportSharedImage()` with
`VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D12_RESOURCE_BIT` once a D3D12 capture source
is added. That is the remaining D3D12 integration TODO.

### Capability probe output on the UHD 630 validation host

```text
GPU probe device="Intel(R) UHD Graphics 630" driver="Intel Corporation" type=1 vendor=0x8086
  d3d11-nv12=1 d3d11-r8=1 d3d11-bgra=1 d3d12-nv12=0
  d3d11-fence=1 d3d12-fence-sem=0 opaque-sem=1
GPU probe extensions external_memory_win32=1 external_semaphore_win32=1
```

### PyroWave runtime flags

- `-pyro-cpu` disables GPU import and uses the NV12 staging fallback.
- `-pyro-bgra` forces the legacy BGRA readback + CPU conversion path.
- `-pyro-direct-nv12` enables the opt-in direct NV12 import on discrete GPUs.
- `-framed` writes `ATF1` + big-endian length-prefixed access units.
- stdin line `keyframe` forces the next frame to be an IDR.

### Measured on the UHD 630 validation host

The 2026-12-06 R8 plane-split run used the Intel UHD 630 with driver
31.0.101.2127. `encode_us` includes the explicit D3D11 GPU wait, the R8 split
dispatch, PyroWave GPU encode, packetization, and output write:

- 1280x720: `encode_us` roughly 5.9-9.5 ms/frame
- 1920x1080: `encode_us` roughly 12.8-17.7 ms/frame

Frame rate on a static desktop is heartbeat-limited (~1 fps), so those numbers
are encode capability, not a desktop-change throughput result. Earlier runs with
a changing desktop produced ~20 fps at 720p on this host.

The Android client consumes `PYW1` packets from `ATF1`; this framing contract and
the H.264/H.265 output are unchanged.

## SEI timing

The helper prepends an unregistered SEI timing payload
(`AnyTTYDESKTOP01\0` + big-endian capture/encode wall-clock microseconds) to
every H.264/H.265 access unit. The Android HUD uses it to report
capture/encode/transport latency without a stopwatch.

## Build

```bash
scripts/build-windows-screen-capture.sh
```

The output is written to `.artifacts/bin/anytty-screen-capture-windows.exe` by
default. Zig is used for Windows cross-compilation; Visual Studio is not
required. The bundled oneVPL headers are MIT licensed.

## Runtime

- `-width`, `-height`, `-fps`, `-bitrate`, `-codec h264|hevc|pyrowave`
- `-framed` writes `ATF1` + big-endian length-prefixed access units
- `-display-id N` selects the Nth DXGI output (the helper reports id 1 for the
  primary output through `-list-displays`)
- `-duration N` stops after N seconds (used for smoke tests)

The helper requires a logged-in interactive desktop. DXGI Desktop Duplication
cannot run in Windows session 0.
