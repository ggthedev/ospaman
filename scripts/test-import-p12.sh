#!/usr/bin/env bash
# Tests scripts/import-p12.sh against a throwaway certificate and throwaway keychains. It never touches
# the login keychain or the keychain search list. Needs macOS (the `security` tool); elsewhere it skips.
set -u
cd "$(dirname "$0")/.."

if [ "$(uname -s)" != "Darwin" ] || ! command -v security >/dev/null 2>&1; then
  echo "test-import-p12: skipped (needs macOS)"
  exit 0
fi

work="$(mktemp -d)"
trap 'rm -rf "${work:?}"' EXIT

/usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -subj "/CN=ospaman-test" \
  -keyout "$work/k.pem" -out "$work/c.pem" -days 1 > /dev/null 2>&1
/usr/bin/openssl pkcs12 -export -inkey "$work/k.pem" -in "$work/c.pem" -out "$work/t.p12" \
  -passout pass:'S3cret!pw' > /dev/null 2>&1
b64="$(base64 -i "$work/t.p12")"

failures=0
n=0
# check <description> <password> <base64> <expected exit status> <text the output must contain>
check() {
  n=$((n + 1))
  local kc="$work/kc$n.keychain-db" out rc
  security create-keychain -p x "$kc" > /dev/null 2>&1
  security unlock-keychain -p x "$kc" > /dev/null 2>&1
  out="$(P12_B64="$3" P12_PASSWORD="$2" KEYCHAIN="$kc" bash scripts/import-p12.sh TEST_P12 TEST_PASSWORD 2>&1)"
  rc=$?
  security delete-keychain "$kc" > /dev/null 2>&1
  if [ "$rc" = "$4" ] && printf '%s' "$out" | grep -q -F -- "$5"; then
    echo "  ok   $1"
  else
    echo "  FAIL $1 (exit $rc, wanted $4): $out"
    failures=$((failures + 1))
  fi
}

echo "import-p12.sh:"
check "correct password"                         'S3cret!pw'        "$b64" 0 "Imported the certificate from TEST_P12"
check "password with a trailing newline"         $'S3cret!pw\n'     "$b64" 0 "Imported"
check "password with a trailing CR LF"           $'S3cret!pw\r\n'   "$b64" 0 "Imported"
check "wrong password names both secrets"        'nope'             "$b64" 1 "TEST_P12 could not be opened with TEST_PASSWORD"
check "a trailing space is not silently dropped" 'S3cret!pw '       "$b64" 1 "could not be opened"
check "empty password"                           ''                 "$b64" 1 "could not be opened"
check "secret that is not base64"                'S3cret!pw'        'not %% base64 !!' 1 "TEST_P12 is not valid base64"
check "empty secret"                             'S3cret!pw'        ' ' 1 "TEST_P12 is not valid base64"

if [ "$failures" -gt 0 ]; then
  echo "test-import-p12: $failures failure(s)" >&2
  exit 1
fi
echo "test-import-p12: all $n checks passed"
