#!/usr/bin/env bash
# Submits one file (.zip, .pkg or .dmg) to Apple's notary service, waits for the verdict and fails
# unless it is "Accepted". On rejection it prints Apple's log so the reason shows in the CI output.
#
# Needs in the environment: NOTARY_KEY (path to the App Store Connect API key, a .p8 file),
# NOTARY_KEY_ID and NOTARY_ISSUER. Needs macOS (xcrun notarytool) and jq.
set -euo pipefail

file="${1:?usage: notarize.sh <file.zip|file.pkg|file.dmg>}"
: "${NOTARY_KEY:?NOTARY_KEY is not set}" "${NOTARY_KEY_ID:?NOTARY_KEY_ID is not set}" "${NOTARY_ISSUER:?NOTARY_ISSUER is not set}"

auth=(--key "$NOTARY_KEY" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER")
name="$(basename "$file")"

# notarytool may exit non-zero on a rejection, so keep its output either way and judge by the status.
out="$(xcrun notarytool submit "$file" "${auth[@]}" --wait --timeout 30m --output-format json)" || true
echo "$out"

status="$(printf '%s' "$out" | jq -r '.status // ""' 2>/dev/null || true)"
if [ "$status" != "Accepted" ]; then
  id="$(printf '%s' "$out" | jq -r '.id // ""' 2>/dev/null || true)"
  echo "::error::Notarization of $name finished with status '${status:-unknown}'."
  if [ -n "$id" ]; then
    xcrun notarytool log "$id" "${auth[@]}" || true
  fi
  exit 1
fi
echo "Notarized $name"
