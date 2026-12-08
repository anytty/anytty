#!/usr/bin/env bash
# Rebuilds libanytty_pyrowave.so (arm64-v8a) from the sources in this
# directory. The Flutter Gradle build only rebuilds the Go/terminal libraries;
# libanytty_pyrowave.so is checked in under jniLibs, so run this after changing
# pyrowave_jni.cpp, pyrowave_gpu.cpp or the shaders.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${here}/../../../../../../.." && pwd)"
sdk_root="${ANDROID_SDK_ROOT:-${HOME}/Library/Android/sdk}"
ndk_version="${ANYTTY_ANDROID_NDK_VERSION:-28.2.13676358}"
ndk_root="${ANDROID_NDK_ROOT:-${sdk_root}/ndk/${ndk_version}}"
api="${ANYTTY_ANDROID_API:-24}"

case "$(uname -s)" in
  Darwin) host_tag="darwin-x86_64" ;;
  Linux) host_tag="linux-x86_64" ;;
  *) echo "unsupported Android build host: $(uname -s)" >&2; exit 1 ;;
esac

cxx="${ndk_root}/toolchains/llvm/prebuilt/${host_tag}/bin/aarch64-linux-android${api}-clang++"
if [[ ! -x "${cxx}" ]]; then
  echo "Android clang++ not found at ${cxx}" >&2
  exit 1
fi

jni_libs="${repo_root}/clients/flutter/android/app/src/main/jniLibs/arm64-v8a"
output="${1:-${jni_libs}/libanytty_pyrowave.so}"
if [[ ! -f "${jni_libs}/libpyrowave-shared.so" ]]; then
  echo "libpyrowave-shared.so is missing from ${jni_libs}" >&2
  exit 1
fi

# The shader header is checked in. Regenerate it with:
#   clients/flutter/android/app/src/main/cpp/shaders/build_shaders.sh
"${cxx}" \
  -std=c++17 -O2 -fPIC -shared \
  -Wall -Wextra \
  -static-libstdc++ \
  -I"${here}" \
  -I"${here}/third_party/pyrowave" \
  "${here}/pyrowave_jni.cpp" \
  "${here}/pyrowave_gpu.cpp" \
  -L"${jni_libs}" -lpyrowave-shared \
  -landroid -llog -ldl -lm \
  -Wl,-soname,libanytty_pyrowave.so \
  -Wl,-z,max-page-size=16384 \
  -Wl,--no-undefined \
  -o "${output}"

echo "built ${output}"
