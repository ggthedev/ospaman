#!/usr/bin/env bash
set -euo pipefail

BIN="${1:-./bin/ospaman}"

if [ ! -x "$BIN" ]; then
  echo "smoke-test: binary not executable: $BIN" >&2
  exit 1
fi

echo "Running smoke tests against $BIN..."

ver="$("$BIN" --version)"
if [ -z "$ver" ]; then
  echo "smoke-test: --version returned empty output" >&2
  exit 1
fi
echo "  [OK] --version: $ver"

"$BIN" --help >/dev/null 2>&1
echo "  [OK] --help"

for sh in zsh bash; do
  init_out="$("$BIN" init "$sh")"
  if ! grep -q "ospaman" <<< "$init_out"; then
    echo "smoke-test: init $sh output unexpected" >&2
    exit 1
  fi
  echo "  [OK] init $sh"
done

audit_json="$("$BIN" --audit --no-trace --json)"
if ! grep -q '"entries"' <<< "$audit_json"; then
  echo "smoke-test: --audit --no-trace --json missing entries" >&2
  exit 1
fi
echo "  [OK] --audit --no-trace --json"

echo "All smoke tests passed."
