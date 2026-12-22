#!/usr/bin/env bash
set -euo pipefail

REPO="${TASKCHAMPION_GO_REPO:-zakrywilson/taskchampion-go}"
ABI_VERSION="${TASKCHAMPION_ABI_VERSION:-1}"
VERSION=""
PREFIX=""
ARCHIVE=""
CHECKSUMS=""

usage() {
  cat <<'EOF'
Usage: install-lib.sh [options]

Download and verify a prebuilt taskchampion_ffi shared library from GitHub
Releases (or install from a local release archive for testing).

Options:
  --version TAG       Release tag to download (e.g. v0.1.0; required unless --archive is set)
  --prefix DIR        Install directory (default: $XDG_CACHE_HOME/taskchampion-go/abi-v<N>)
  --archive FILE      Use a local .tar.gz or .zip archive instead of downloading
  --checksums FILE    Local SHA256SUMS.txt file (used with --archive)
  --repo OWNER/REPO   GitHub repository (default: zakrywilson/taskchampion-go)
  -h, --help          Show this help text
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      VERSION="$2"
      shift 2
      ;;
    --prefix)
      PREFIX="$2"
      shift 2
      ;;
    --archive)
      ARCHIVE="$2"
      shift 2
      ;;
    --checksums)
      CHECKSUMS="$2"
      shift 2
      ;;
    --repo)
      REPO="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

detect_platform() {
  local os arch
  case "$(uname -s)" in
    Linux*)  os="linux" ;;
    Darwin*) os="darwin" ;;
    MINGW*|MSYS*|CYGWIN*) os="windows" ;;
    *) echo "Unsupported OS: $(uname -s)" >&2; exit 1 ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch="amd64" ;;
    arm64|aarch64) arch="arm64" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
  esac
  echo "${os}-${arch}"
}

default_prefix() {
  local os base
  case "$(uname -s)" in
    Darwin*) base="${HOME}/Library/Caches" ;;
    *) base="${XDG_CACHE_HOME:-${HOME}/.cache}" ;;
  esac
  echo "${base}/taskchampion-go/abi-v${ABI_VERSION}"
}

sha256_check() {
  local file="$1"
  local sums_file="$2"
  local name expected actual
  name="$(basename "$file")"
  expected="$(awk -v target="$name" '$2 == target || $2 == "*"target { print $1; exit }' "$sums_file")"
  if [[ -z "$expected" ]]; then
    echo "Checksum entry not found for $name in $sums_file" >&2
    exit 1
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{ print $1 }')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{ print $1 }')"
  else
    echo "Neither sha256sum nor shasum found" >&2
    exit 1
  fi
  if [[ "$actual" != "$expected" ]]; then
    echo "SHA256 mismatch for $name: expected $expected, got $actual" >&2
    exit 1
  fi
  echo "Verified SHA256 for $name"
}

PREFIX="${PREFIX:-$(default_prefix)}"
TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

if [[ -n "$ARCHIVE" ]]; then
  if [[ ! -f "$ARCHIVE" ]]; then
    echo "Archive not found: $ARCHIVE" >&2
    exit 1
  fi
  if [[ -n "$CHECKSUMS" ]]; then
    sha256_check "$ARCHIVE" "$CHECKSUMS"
  fi
else
  if [[ -z "$VERSION" ]]; then
    echo "--version is required when --archive is not provided" >&2
    exit 1
  fi
  PLATFORM="$(detect_platform)"
  EXT="tar.gz"
  [[ "$PLATFORM" == windows-* ]] && EXT="zip"
  ARCHIVE_NAME="taskchampion-ffi-${VERSION}-${PLATFORM}.${EXT}"
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
  ARCHIVE="${TMPDIR}/${ARCHIVE_NAME}"
  CHECKSUMS="${TMPDIR}/SHA256SUMS.txt"

  echo "Downloading ${BASE_URL}/${ARCHIVE_NAME}"
  curl -fsSL "${BASE_URL}/${ARCHIVE_NAME}" -o "$ARCHIVE"
  curl -fsSL "${BASE_URL}/SHA256SUMS.txt" -o "$CHECKSUMS"
  sha256_check "$ARCHIVE" "$CHECKSUMS"
fi

EXTRACT_DIR="${TMPDIR}/extract"
mkdir -p "$EXTRACT_DIR"
case "$ARCHIVE" in
  *.tar.gz|*.tgz) tar -xzf "$ARCHIVE" -C "$EXTRACT_DIR" ;;
  *.zip) unzip -q "$ARCHIVE" -d "$EXTRACT_DIR" ;;
  *) echo "Unsupported archive format: $ARCHIVE" >&2; exit 1 ;;
esac

mkdir -p "$PREFIX"
FOUND=0
for pattern in "libtaskchampion_ffi.so" "libtaskchampion_ffi.dylib" "taskchampion_ffi.dll"; do
  while IFS= read -r lib; do
    cp "$lib" "$PREFIX/"
    echo "Installed $(basename "$lib") -> ${PREFIX}/"
    FOUND=1
  done < <(find "$EXTRACT_DIR" -name "$pattern" -type f)
done

if [[ "$FOUND" -eq 0 ]]; then
  echo "No taskchampion_ffi shared library found inside $ARCHIVE" >&2
  exit 1
fi
