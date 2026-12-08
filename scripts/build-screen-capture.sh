#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
output="${1:-${repo_root}/.artifacts/anytty-screen-capture}"
source_file="${repo_root}/cmd/anytty-screen-capture/Capture.swift"
pyrowave_out="${repo_root}/.artifacts/pyrowave-metal"

# Capture.swift always imports the PyroWave bridge, so the dylib/header are a
# build dependency rather than an optional add-on. Build it on demand so the
# documented single-command build works from a clean checkout.
if [ ! -f "${pyrowave_out}/lib/libpyrowave-metal.dylib" ]; then
  "${repo_root}/scripts/build-pyrowave-metal.sh"
fi
if [ ! -f "${pyrowave_out}/lib/libpyrowave-metal.dylib" ]; then
  echo "PyroWave Metal build did not produce ${pyrowave_out}/lib/libpyrowave-metal.dylib" >&2
  exit 1
fi

mkdir -p "$(dirname "${output}")"
pyrowave_args=(
  -Xcc "-I${pyrowave_out}/include"
  -import-objc-header "${repo_root}/cmd/anytty-screen-capture/PyroWaveBridge.h"
  -L"${pyrowave_out}/lib"
  -lpyrowave-metal
  -framework Metal
  -framework IOSurface
  -Xlinker -rpath -Xlinker @executable_path
)
cp -f "${pyrowave_out}/lib/libpyrowave-metal.1.dylib" "$(dirname "${output}")/"
swiftc -O -parse-as-library \
  -o "${output}" \
  "${source_file}" \
  "${pyrowave_args[@]}" \
  -framework ScreenCaptureKit \
  -framework VideoToolbox \
  -framework AVFoundation \
  -framework CoreMedia \
  -framework CoreVideo \
  -framework CoreGraphics \
  -framework AppKit \
  -framework Foundation

echo "built ${output}"
