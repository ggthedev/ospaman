#!/usr/bin/env bash
set -euo pipefail

DIST_DIR="${1:-./dist}"
CONTAINER_ID=""

# Only ever touch a container this script created itself; never reuse a running one.
cleanup() {
  if [ -n "$CONTAINER_ID" ]; then
    docker stop "$CONTAINER_ID" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

echo "Starting a throwaway debian:bookworm-slim container (removed automatically when stopped)..."
CONTAINER_ID="$(docker run -d --rm debian:bookworm-slim sleep 300)"

ARCH="$(docker exec "$CONTAINER_ID" uname -m)"
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64" ;;
  arm64|aarch64) GOARCH="arm64" ;;
  *) echo "Unsupported container arch: $ARCH" >&2; exit 1 ;;
esac

VERSION="$(tr -d '[:space:]' < VERSION 2>/dev/null || echo "0.1.0")"
BIN_FILE="$(ls "${DIST_DIR}/ospaman-v"*"-linux-${GOARCH}" 2>/dev/null | head -n 1 || true)"
if [ -z "$BIN_FILE" ]; then
  echo "No linux-${GOARCH} binary found in ${DIST_DIR}. Run 'make build-all' first." >&2
  exit 1
fi
BIN_BASENAME="$(basename "$BIN_FILE")"
BIN_VER="${BIN_BASENAME#ospaman-v}"
BIN_VER="${BIN_VER%-linux-${GOARCH}}"

docker exec "$CONTAINER_ID" rm -rf /tmp/ospaman-smoke
docker exec "$CONTAINER_ID" mkdir -p /tmp/ospaman-smoke
docker cp "${DIST_DIR}/." "${CONTAINER_ID}:/tmp/ospaman-smoke/"
docker cp ./scripts/smoke-test.sh "${CONTAINER_ID}:/tmp/ospaman-smoke/smoke-test.sh"
docker cp ./scripts/install.sh "${CONTAINER_ID}:/tmp/ospaman-smoke/install.sh"

docker exec "$CONTAINER_ID" bash -c "
  set -euo pipefail
  cd /tmp/ospaman-smoke
  chmod +x smoke-test.sh install.sh ${BIN_BASENAME}
  grep '  ${BIN_BASENAME}\$' SHA256SUMS | sha256sum -c -
  ./smoke-test.sh ./${BIN_BASENAME}
  if command -v curl >/dev/null 2>&1; then
    BASE_URL='file:///tmp/ospaman-smoke' VERSION='${BIN_VER}' INSTALL_DIR='/tmp/ospaman-smoke/bin' ./install.sh
    /tmp/ospaman-smoke/bin/ospaman --version
  else
    echo 'curl not installed in container; skipping install.sh curl test'
  fi
"
