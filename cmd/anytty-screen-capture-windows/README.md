# Windows native screen capture helper

`anytty-screen-capture-windows.exe` captures one display with DXGI Desktop
Duplication and encodes H.264/H.265 with Intel QSV. It is launched by the Go
endpoint host and writes either Annex-B or `ATF1` framed access units to stdout.

The zero-copy path keeps the duplicated BGRA texture on the D3D11 device,
converts/scales it to NV12 with `ID3D11VideoProcessor`, and feeds the NV12
texture to the Intel Media SDK/QSV encoder. The encoder input pool uses D3D11
surfaces, so no captured frame is read back to the CPU. The only GPU copy is
the video-processor output to an encoder-target texture; this is required on
Gen9 because the video processor and encoder expose different D3D11 bind flags.

The helper also prepends an unregistered SEI timing payload
(`AnyTTYDESKTOP01\0` + big-endian capture/encode wall-clock microseconds) to
every access unit. The Android HUD uses it to report capture/encode/transport
latency without a stopwatch.

## Build

```bash
scripts/build-windows-screen-capture.sh
```

The output is written to `.artifacts/bin/anytty-screen-capture-windows.exe` by
default. Zig is used for Windows cross-compilation; Visual Studio is not
required. The bundled oneVPL headers are MIT licensed.

## Runtime

- `-width`, `-height`, `-fps`, `-bitrate`, `-codec h264|hevc`
- `-framed` writes `ATF1` + big-endian length-prefixed access units
- `-display-id N` selects the Nth DXGI output (the helper reports id 1 for the
  primary output through `-list-displays`)
- stdin line `keyframe` forces the next frame to be an IDR

The helper requires a logged-in interactive desktop. DXGI Desktop Duplication
cannot run in Windows session 0.
