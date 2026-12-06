#!/usr/bin/env bash
# Imports one base64-encoded .p12 certificate (with its private key) into the keychain in $KEYCHAIN.
# It is used by the release workflow and says which secret is wrong when the import fails.
#
#   P12_B64=<base64 .p12> P12_PASSWORD=<its password> KEYCHAIN=<keychain path> \
#     scripts/import-p12.sh <name of the .p12 secret> <name of the password secret>
#
# The two names are only used in messages, for example MACOS_CERT_P12 and MACOS_CERT_PASSWORD.
# A password pasted into a form often carries a trailing newline or carriage return; one is stripped.
set -euo pipefail

p12_name="${1:?usage: import-p12.sh <p12 secret name> <password secret name>}"
pw_name="${2:?usage: import-p12.sh <p12 secret name> <password secret name>}"
: "${P12_B64:?P12_B64 is not set}" "${P12_PASSWORD?P12_PASSWORD is not set}" "${KEYCHAIN:?KEYCHAIN is not set}"

work="$(mktemp -d)"
trap 'rm -rf "${work:?}"' EXIT

password="$P12_PASSWORD"
password="${password%$'\n'}"
password="${password%$'\r'}"

if ! printf '%s' "$P12_B64" | base64 --decode > "$work/cert.p12" 2>/dev/null || [ ! -s "$work/cert.p12" ]; then
  echo "::error title=Certificate secret is not valid::$p12_name is not valid base64. Re-create it with: base64 -i <file>.p12 | gh secret set $p12_name -e release"
  exit 1
fi

if ! security import "$work/cert.p12" -P "$password" -A -t cert -f pkcs12 -k "$KEYCHAIN" > /dev/null 2> "$work/err"; then
  reason="$(tr '\n' ' ' < "$work/err")"
  echo "::error title=Certificate import failed::$p12_name could not be opened with $pw_name ($reason). Check that $pw_name is the password set when that .p12 was exported (no extra space or newline), and that $p12_name is that same file."
  exit 1
fi
echo "Imported the certificate from $p12_name"
