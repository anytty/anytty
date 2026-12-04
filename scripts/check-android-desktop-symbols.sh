#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
sdk_root="${ANDROID_SDK_ROOT:-${HOME}/Library/Android/sdk}"
ndk_version="${ANYTTY_ANDROID_NDK_VERSION:-28.2.13676358}"
ndk_root="${ANDROID_NDK_ROOT:-${sdk_root}/ndk/${ndk_version}}"
output_root="${1:-${repo_root}/clients/flutter/android/app/src/main/jniLibs}"

case "$(uname -s)" in
  Darwin) host_tag="darwin-x86_64" ;;
  Linux) host_tag="linux-x86_64" ;;
  *) echo "unsupported Android build host: $(uname -s)" >&2; exit 1 ;;
esac

toolchain="${ndk_root}/toolchains/llvm/prebuilt/${host_tag}/bin"
nm="${toolchain}/llvm-nm"
header="${repo_root}/access/engine/binding/cabi/anytty_client.h"

if [[ ! -x "${nm}" ]]; then
  echo "llvm-nm is unavailable at ${nm}" >&2
  exit 1
fi
if ! grep -q 'ANYTTY_CLIENT_ABI_VERSION 7u' "${header}"; then
  echo "C ABI header is not version 7: ${header}" >&2
  exit 1
fi

symbols=(
  anytty_client_abi_version
  anytty_desktop_start
  anytty_engine_start_desktop_stream
  anytty_desktop_next_video
  anytty_desktop_send_input
  anytty_desktop_close
)

for abi in arm64-v8a armeabi-v7a x86_64; do
  library="${output_root}/${abi}/libanytty_client.so"
  if [[ ! -f "${library}" ]]; then
    echo "missing ${library}; run scripts/build-flutter-android-native.sh" >&2
    exit 1
  fi
  exported="$("${nm}" -D --defined-only "${library}" | awk '{print $3}')"
  for symbol in "${symbols[@]}"; do
    if ! grep -qx "${symbol}" <<<"${exported}"; then
      echo "${abi}: ${symbol} is not exported by ${library}" >&2
      exit 1
    fi
  done
  echo "${abi}: ABI 7 desktop symbols exported"
done
