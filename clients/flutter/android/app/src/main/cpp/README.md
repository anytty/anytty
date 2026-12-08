# Android PyroWave Vulkan presenter

This directory contains the Android JNI wrapper for PyroWave plus a full-GPU
presentation path for the LAN desktop codec.

## What runs where

- `pyrowave_jni.cpp` — JNI entry points, PYW1 envelope parsing, CPU fallback.
- `pyrowave_gpu.cpp` — Vulkan instance/device/swapchain, PyroWave GPU decode
  plumbing, YUV→RGB draw, presentation, GPU timestamps.
- `shaders/present.vert`, `shaders/present.frag` — GLSL sources.
- `shaders/build_shaders.sh` — regenerates `shaders/present_shaders.h` from the
  GLSL sources using the NDK's `glslc`.
- `build_pyrowave_jni.sh` — rebuilds `jniLibs/arm64-v8a/libanytty_pyrowave.so`.
- `third_party/pyrowave/pyrowave.h` — checked-in PyroWave C API header.

### Why a custom Vulkan device

`pyrowave_create_default_device()` creates a Vulkan instance without
`VK_KHR_surface` / `VK_KHR_android_surface`, and its `VkDevice` is created
without `VK_KHR_swapchain`. It can therefore decode to CPU or to external
handles, but it cannot own the SurfaceView swapchain.

The GPU path instead creates an AnyTTY `VkInstance` + `VkDevice` with:

- `VK_KHR_surface`
- `VK_KHR_android_surface`
- `VK_KHR_swapchain`
- Vulkan 1.3 core features required by PyroWave: subgroup size control,
  `computeFullSubgroups`, `synchronization2`, `dynamicRendering`, plus
  `storageBuffer8BitAccess` / `shaderFloat16` when supported.

That device is passed to `pyrowave_create_device()`. PyroWave records its decode
passes into an AnyTTY command buffer via
`pyrowave_device_set_command_buffer()`, so decode, the YUV→RGB draw and the
swapchain present are submitted as one queue submission. There is no CPU YUV
readback and no RGBA staging buffer.

PyroWave decodes into three `VK_FORMAT_R8_UNORM` images (luma + Cb + Cr).
`present.frag` samples them and performs full-range BT.601 conversion matching
the CPU fallback, then writes directly to the swapchain image.

Two frame contexts (two plane-image sets, command pools and fences) keep the
CPU one frame ahead without reusing in-flight decoder state. The fence for a
frame context is waited on before that context is reused, which also protects
PyroWave's internal two-frame descriptor/buffer ring.

## Build

```bash
# Only needed when the GLSL sources change. The generated header is checked in.
clients/flutter/android/app/src/main/cpp/shaders/build_shaders.sh

# Rebuild the arm64-v8a JNI library.
clients/flutter/android/app/src/main/cpp/build_pyrowave_jni.sh

# Build the APK.
cd clients/flutter
flutter build apk --release
```

`build_pyrowave_jni.sh` uses NDK 28.2.13676358 by default and links libc++
statically so the APK does not need to ship `libc++_shared.so`. The library is
built for API 24 and uses 16 KB page alignment (`-Wl,-z,max-page-size=16384`).

The prebuilt `libpyrowave-shared.so` in `jniLibs/arm64-v8a` supplies the
PyroWave decoder/encoder. Other ABIs do not ship `libanytty_pyrowave.so`, so
`PyroWaveDecoder.isAvailable()` returns false there and the app uses H.264/H.265.

## Fallback and diagnostics

`nativeCreate()` first tries the Vulkan path. If any step fails (no Vulkan 1.3
GPU, missing Android-surface support, swapchain/decoder creation failure, ...)
it logs the reason and creates the existing CPU decoder. If a GPU presenter
fails during a session, the next frame is decoded by the CPU fallback.

Logcat tags:

- `AnyTTY/PyroWaveGpu` — GPU init details (device, extent, format, present mode)
  and a summary every 120 submitted frames.
- `AnyTTY/PyroWave` — backend selection and per-2-second measured
  `fps` / `codecDecUs` / `gpuMs` when the backend is active.

The HUD codec label becomes `PyroWave vulkan-fragment`, `PyroWave
vulkan-compute` or `PyroWave cpu`.

## Measured on Xiaomi 15 (Adreno 830, Android 16)

`adb logcat` from a release build connected to the `nec` endpoint:

```
AnyTTY/PyroWaveGpu: selected Vulkan GPU Adreno (TM) 830 (api 1.3) family=0
AnyTTY/PyroWaveGpu: surface caps extent=1280x720 transform=0x2
AnyTTY/PyroWaveGpu: swapchain 1280x720 images=5 format=37 mode=1
AnyTTY/PyroWave: backend=vulkan-fragment fps=20 codecDecUs=1204 gpuMs=2.37
AnyTTY/PyroWave: backend=vulkan-fragment fps=21 codecDecUs=1107 gpuMs=2.33
```

- 1280x720, about 20 fps source cadence: `codecDec` (CPU submission path)
  is typically 0.8-2.5 ms, and the Vulkan timestamp interval covering decode,
  YUV->RGB and presentation is 2.2-2.4 ms.
- Over 1800+ frames the session reported `dropped=0`.
- The endpoint currently caps the stream at 1280x720 / ~20 fps, so 60 fps
  cannot be observed end to end. The GPU interval leaves more than 14 ms of
  the 16.6 ms 60 fps budget unused at 720p. A 1080p stream has 2.25x the
  pixels; based on the measured interval the expected GPU cost is roughly
  5 ms, but it was not measured because the endpoint did not expose a 1080p
  offer during this run.

## Remaining work for true hardware zero-copy

This path already keeps decode and present on the GPU. What it does *not* do:

- It does not import an `AHardwareBuffer` / `VkImage` from a platform decoder,
  because PyroWave's Vulkan decoder writes its own R8 planes. There is no extra
  CPU copy to remove on this codec; the decoded images are sampled directly.
- It does not present from a hardware overlay plane. Rendering goes through a
  Vulkan swapchain composed by SurfaceFlinger, which is the normal zero-copy
  Android presentation path for GPU-produced frames.
- HDR / 10-bit PyroWave streams are not wired up yet; the shader assumes 8-bit
  full-range BT.601, matching the existing CPU path.
- The endpoint currently sends 1280x720 at roughly 20 fps, so end-to-end 60 fps
  cannot be observed until the host capture cadence increases. The GPU path
  itself is resolution-independent and supports 1080p plane/swapchain sizes.
