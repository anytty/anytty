#!/usr/bin/env sh

set -eu

repository="${ANYTTY_REPOSITORY:-anytty/anytty}"
version="${ANYTTY_VERSION:-}"
install_dir="${ANYTTY_INSTALL_DIR:-${HOME}/.local/bin}"

usage() {
  cat <<'EOF'
Install the AnyTTY CLI and recommended TUI configuration from GitHub Releases.

Usage: install.sh [--version VERSION] [--bin-dir DIRECTORY]

Environment:
  ANYTTY_VERSION           Release tag, for example v0.0.1-beta.0
  ANYTTY_INSTALL_DIR       Installation directory (default: ~/.local/bin)
  ANYTTY_REPOSITORY        GitHub owner/repository (default: anytty/anytty)
  ANYTTY_RELEASE_BASE_URL  Override the release download base URL
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      [ "$#" -ge 2 ] || { echo "--version requires a value" >&2; exit 2; }
      version="$2"
      shift 2
      ;;
    --bin-dir)
      [ "$#" -ge 2 ] || { echo "--bin-dir requires a value" >&2; exit 2; }
      install_dir="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

command -v curl >/dev/null 2>&1 || { echo "curl is required" >&2; exit 1; }

if [ -z "$version" ]; then
  version="$(curl -fsSL "https://raw.githubusercontent.com/${repository}/main/VERSION")"
fi
version="$(printf '%s' "$version" | tr -d '[:space:]')"
version="${version%%+*}"
case "$version" in
  v*) ;;
  *) version="v$version" ;;
esac

case "$(uname -s)" in
  Darwin) os="darwin" ;;
  Linux) os="linux" ;;
  *) echo "unsupported operating system: $(uname -s)" >&2; exit 1 ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

archive_base="anytty-${version}-${os}-${arch}"
archive_name="${archive_base}.tar.gz"
release_base="${ANYTTY_RELEASE_BASE_URL:-https://github.com/${repository}/releases/download/${version}}"
work_dir="$(mktemp -d "${TMPDIR:-/tmp}/anytty-install.XXXXXX")"
install_candidate=""
cleanup() {
  [ -z "$install_candidate" ] || rm -f "$install_candidate"
  rm -rf "$work_dir"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

curl -fL --retry 3 --retry-delay 1 -o "$work_dir/$archive_name" "$release_base/$archive_name"
curl -fL --retry 3 --retry-delay 1 -o "$work_dir/SHA256SUMS" "$release_base/SHA256SUMS"

expected="$(awk -v name="$archive_name" '$2 == name { print $1; exit }' "$work_dir/SHA256SUMS")"
[ -n "$expected" ] || { echo "checksum not found for $archive_name" >&2; exit 1; }
if command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "$work_dir/$archive_name" | awk '{print $1}')"
elif command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$work_dir/$archive_name" | awk '{print $1}')"
else
  echo "shasum or sha256sum is required" >&2
  exit 1
fi
[ "$actual" = "$expected" ] || { echo "checksum verification failed for $archive_name" >&2; exit 1; }

tar -xzf "$work_dir/$archive_name" -C "$work_dir"
for binary in anytty tui2 tui2-shell; do
  [ -f "$work_dir/$archive_base/$binary" ] || { echo "release archive does not contain $binary" >&2; exit 1; }
done
[ -f "$work_dir/$archive_base/tui-v3.yaml" ] || { echo "release archive does not contain tui-v3.yaml" >&2; exit 1; }
mkdir -p "$install_dir"
for binary in anytty tui2 tui2-shell; do
  install_candidate="$(mktemp "$install_dir/.anytty-install.XXXXXX")"
  cp "$work_dir/$archive_base/$binary" "$install_candidate"
  chmod 0755 "$install_candidate"
  if [ "$os" = "darwin" ]; then
    command -v codesign >/dev/null 2>&1 || { echo "codesign is required on macOS" >&2; exit 1; }
    codesign --force --sign - --identifier "com.anytty.$binary" "$install_candidate"
    codesign --verify --strict "$install_candidate"
  fi
  mv -f "$install_candidate" "$install_dir/$binary"
  install_candidate=""
done

config_home="${XDG_CONFIG_HOME:-}"
case "$config_home" in
  *[![:space:]]*) ;;
  *) config_home="${HOME}/.config" ;;
esac
config_dir="$config_home/anytty"
config_path="$config_dir/tui-v3.yaml"
if [ -e "$config_path" ]; then
  config_status="Preserved existing AnyTTY configuration at $config_path"
else
  mkdir -p "$config_dir"
  cp "$work_dir/$archive_base/tui-v3.yaml" "$config_path"
  chmod 0600 "$config_path"
  config_status="Installed recommended AnyTTY configuration to $config_path"
fi

printf 'Installed AnyTTY %s to %s/ (anytty, tui2, tui2-shell)\n' "$version" "$install_dir"
printf '%s\n' "$config_status"
case ":${PATH:-}:" in
  *":$install_dir:"*) ;;
  *) printf 'Add %s to PATH to run anytty from any directory.\n' "$install_dir" ;;
esac
