#!/usr/bin/env bash
# Cross-build the Windows DXGI + Intel QSV capture helper.
#
# The helper is deliberately a small standalone executable: the Go access
# process owns transport and input, while this process owns Desktop Duplication
# and hardware HEVC/H.264 encoding. Zig provides the Windows headers and import
# libraries, so the build works from macOS/Linux without Visual Studio.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:-$repo_root/.artifacts/bin/anytty-screen-capture-windows.exe}"
mkdir -p "$(dirname "$out")"

if ! command -v zig >/dev/null 2>&1; then
  echo "zig is required to build the Windows native screen capture helper" >&2
  exit 1
fi

zig c++ \
  -target x86_64-windows-gnu \
  -O2 \
  -std=c++17 \
  -I"$repo_root/cmd/anytty-screen-capture-windows/third_party/onevpl" \
  "$repo_root/cmd/anytty-screen-capture-windows/main.cpp" \
  -o "$out" \
  -ld3d11 -ldxgi -lole32 -luuid -lkernel32

echo "built $out"
