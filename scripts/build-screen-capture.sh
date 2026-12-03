#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
output="${1:-${repo_root}/.artifacts/anytty-screen-capture}"
source_file="${repo_root}/cmd/anytty-screen-capture/Capture.swift"

mkdir -p "$(dirname "${output}")"
swiftc -O -parse-as-library \
  -o "${output}" \
  "${source_file}" \
  -framework ScreenCaptureKit \
  -framework VideoToolbox \
  -framework AVFoundation \
  -framework CoreMedia \
  -framework CoreVideo \
  -framework CoreGraphics \
  -framework AppKit \
  -framework Foundation

echo "built ${output}"
