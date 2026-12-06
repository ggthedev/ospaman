#!/usr/bin/env bash
set -euo pipefail

REPO="${REPO:-ggthedev/ospaman}"
BIN_NAME="ospaman"

# Detect OS
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  darwin|linux) ;;
  *) echo "Unsupported OS: $OS" >&2; exit 1 ;;
esac

# Detect arch
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

# Resolve version (arg > VERSION env > latest GitHub release)
VERSION="${1:-${VERSION:-}}"
if [ -z "$VERSION" ]; then
  VERSION="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    | grep '"tag_name":' \
    | sed -E 's/.*"v?([^"]+)".*/\1/')"
fi
VERSION="${VERSION#v}"

if [ -z "$VERSION" ]; then
  echo "Failed to resolve latest release version for ${REPO}" >&2
  exit 1
fi

ASSET="${BIN_NAME}-v${VERSION}-${OS}-${ARCH}"
BASE_URL="${BASE_URL:-https://github.com/${REPO}/releases/download/v${VERSION}}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Downloading ${ASSET}..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
curl -fsSL "${BASE_URL}/SHA256SUMS" -o "${TMP_DIR}/SHA256SUMS"

echo "Verifying SHA256 checksum..."
(
  cd "$TMP_DIR"
  if command -v shasum >/dev/null 2>&1; then
    grep "  ${ASSET}$" SHA256SUMS | shasum -a 256 -c -
  elif command -v sha256sum >/dev/null 2>&1; then
    grep "  ${ASSET}$" SHA256SUMS | sha256sum -c -
  else
    echo "Neither shasum nor sha256sum found" >&2
    exit 1
  fi
)

# Determine standard user binary directory
if [ -n "${INSTALL_DIR:-}" ]; then
  TARGET_DIR="$INSTALL_DIR"
elif [ -w "/usr/local/bin" ]; then
  TARGET_DIR="/usr/local/bin"
else
  TARGET_DIR="${HOME}/.local/bin"
fi

mkdir -p "$TARGET_DIR"
chmod +x "${TMP_DIR}/${ASSET}"
mv "${TMP_DIR}/${ASSET}" "${TARGET_DIR}/${BIN_NAME}"

echo "Moved ${ASSET} -> ${TARGET_DIR}/${BIN_NAME}"

case ":${PATH}:" in
  *":${TARGET_DIR}:"*)
    echo "${BIN_NAME} is ready to use."
    ;;
  *)
    echo ""
    echo "Note: ${TARGET_DIR} is not in your \$PATH."
    echo "Add it to your shell profile for universal access:"
    echo "  export PATH=\"${TARGET_DIR}:\$PATH\""
    ;;
esac
