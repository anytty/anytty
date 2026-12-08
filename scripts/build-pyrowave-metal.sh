#!/usr/bin/env bash
# Build the MIT-licensed PyroWave Metal encoder/decoder used by the macOS
# capture helper. The codec is intentionally vendored because the upstream
# Vulkan implementation needs Granite, while the Metal port is self-contained.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source_dir="$repo_root/cmd/anytty-screen-capture/PyroWave"
build_dir="$repo_root/.artifacts/pyrowave-metal-build"
out_dir="$repo_root/.artifacts/pyrowave-metal"

if ! command -v cmake >/dev/null 2>&1; then
  echo "cmake is required to build PyroWave Metal" >&2
  exit 1
fi

cmake -S "$source_dir" -B "$build_dir" -G Ninja \
  -DCMAKE_BUILD_TYPE=Release
cmake --build "$build_dir" -j

mkdir -p "$out_dir/include" "$out_dir/lib"
cp "$source_dir/pyrowave_metal.h" "$out_dir/include/"
# CMake's Metal target uses a SOVERSIONed install name. Keep the stable
# symlink next to it so Swift's -l lookup and @rpath loading both work.
cp -f "$build_dir"/libpyrowave-metal*.dylib "$out_dir/lib/"
ln -sfn "libpyrowave-metal.1.dylib" "$out_dir/lib/libpyrowave-metal.dylib"
echo "built PyroWave Metal in $out_dir"
