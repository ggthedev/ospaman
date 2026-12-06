#!/usr/bin/env bash
# Builds, notarizes and verifies the macOS installer package. The release workflow and a developer
# machine run the same steps, so a local run proves the certificates and the API key work before a release.
#
#   scripts/build-pkg.sh build [--unsigned]   universal binary, signed package (or an unsigned rehearsal)
#   scripts/build-pkg.sh notarize             submit the package to Apple, wait, staple the ticket
#   scripts/build-pkg.sh verify               signature, Gatekeeper assessment and staple check
#   scripts/build-pkg.sh install-test         install it with sudo, run it, check the notices (changes /usr/local)
#   scripts/build-pkg.sh all [--install-test] build, notarize and verify (and optionally install-test)
#
# Input: the four binaries from "make build-all" in $DIST (default ./dist), and LICENSE, NOTICE and
# THIRD_PARTY_NOTICES.md next to them.
# Environment:
#   VERSION             X.Y.Z of the binaries in $DIST (required; a leading "v" is accepted)
#   IDENTITY            codesign identity, "Developer ID Application: Name (TEAMID)"     (build, signed)
#   INSTALLER_IDENTITY  package identity, "Developer ID Installer: Name (TEAMID)"        (build, signed)
#   KEYCHAIN            keychain that holds them; default: the search list                 (optional)
#   CODESIGN_IDENTIFIER reverse-DNS id for the binary and the package    (default io.github.ggthedev.ospaman)
#   DIST                directory with the binaries and the output          (default dist)
#   Notarization credentials: see scripts/notarize.sh (NOTARY_PROFILE, or NOTARY_KEY with NOTARY_KEY_ID
#   and NOTARY_ISSUER).
# Needs macOS: lipo, codesign, pkgbuild, pkgutil, and for the later steps xcrun, spctl, jq.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { echo "build-pkg: $*" >&2; exit 1; }
usage() { sed -n '2,/^set -euo/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'; }

case "${1:-}" in
  build|notarize|verify|install-test|all) ;;
  "") usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

DIST="${DIST:-dist}"
VERSION="${VERSION:-}"
VERSION="${VERSION#v}"
if [ -z "$VERSION" ]; then
  # Not given: use the build in $DIST when there is exactly one, otherwise say which to pick.
  found="$(ls "$DIST"/ospaman-v*-darwin-arm64 2>/dev/null | sed -E 's#.*/ospaman-v(.*)-darwin-arm64$#\1#' || true)"
  count="$(printf '%s\n' "$found" | grep -c . || true)"
  if [ "$count" = 1 ]; then
    VERSION="$found"
    echo "build-pkg: VERSION not set; using $VERSION, the only build in $DIST" >&2
  elif [ "$count" = 0 ]; then
    die "VERSION is not set and $DIST has no builds. Run: VERSION=1.2.3 make build-all"
  else
    die "VERSION is not set and $DIST has several builds ($(printf '%s' "$found" | tr '\n' ' ')). Run: VERSION=<one of them> $0 $1"
  fi
fi
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "VERSION must look like 1.2.3 (got '$VERSION')"
IDENTIFIER="${CODESIGN_IDENTIFIER:-io.github.ggthedev.ospaman}"
PKG="$DIST/ospaman-v${VERSION}-macos-universal.pkg"

[ "$(uname -s)" = "Darwin" ] || die "this needs macOS (lipo, codesign, pkgbuild)"

# Empty arrays break "set -u" on the bash 3.2 that ships with macOS, hence the ${arr[@]+...} form.
keychain=()
if [ -n "${KEYCHAIN:-}" ]; then keychain=(--keychain "$KEYCHAIN"); fi

build() {
  local unsigned=0
  [ "${1:-}" = "--unsigned" ] && unsigned=1
  if [ "$unsigned" = 0 ]; then
    : "${IDENTITY:?IDENTITY is not set (the Developer ID Application identity); use --unsigned for a rehearsal}"
    : "${INSTALLER_IDENTITY:?INSTALLER_IDENTITY is not set (the Developer ID Installer identity)}"
  fi
  local amd64="$DIST/ospaman-v${VERSION}-darwin-amd64" arm64="$DIST/ospaman-v${VERSION}-darwin-arm64"
  [ -f "$amd64" ] && [ -f "$arm64" ] || die "missing $amd64 or $arm64 (run: VERSION=$VERSION make build-all)"
  local n
  for n in LICENSE NOTICE THIRD_PARTY_NOTICES.md; do
    [ -f "$DIST/$n" ] || die "missing $DIST/$n (run make build-all)"
  done

  local work root
  work="$(mktemp -d "${TMPDIR:-/tmp}/ospaman-pkg.XXXXXX")"
  root="$work/root"
  mkdir -p "$root/usr/local/bin" "$root/usr/local/share/doc/ospaman"

  # One universal binary serves both chip families. lipo drops the signature, so it is signed afterwards.
  lipo -create -output "$root/usr/local/bin/ospaman" "$amd64" "$arm64"
  chmod 755 "$root/usr/local/bin/ospaman"
  if [ "$unsigned" = 1 ]; then
    codesign --force --options runtime --identifier "$IDENTIFIER" --sign - "$root/usr/local/bin/ospaman"
  else
    codesign --force --options runtime --timestamp ${keychain[@]+"${keychain[@]}"} \
      --identifier "$IDENTIFIER" --sign "$IDENTITY" "$root/usr/local/bin/ospaman"
  fi
  codesign --verify --strict --verbose=2 "$root/usr/local/bin/ospaman"

  # The license notices travel with the binary.
  cp "$DIST/LICENSE" "$DIST/NOTICE" "$DIST/THIRD_PARTY_NOTICES.md" "$root/usr/local/share/doc/ospaman/"

  rm -f "$PKG"
  if [ "$unsigned" = 1 ]; then
    pkgbuild --root "$root" --identifier "$IDENTIFIER" --version "$VERSION" \
      --install-location / --ownership recommended "$PKG"
    echo "Built an UNSIGNED rehearsal package: $PKG (it cannot be notarized)"
  else
    pkgbuild --root "$root" --identifier "$IDENTIFIER" --version "$VERSION" \
      --install-location / --ownership recommended \
      --sign "$INSTALLER_IDENTITY" ${keychain[@]+"${keychain[@]}"} "$PKG"
    pkgutil --check-signature "$PKG"
    echo "Built the signed package: $PKG"
  fi
  rm -rf "$work"
}

need_pkg() { [ -f "$PKG" ] || die "$PKG not found (run: $0 build)"; }

notarize() {
  need_pkg
  ./scripts/notarize.sh "$PKG"
  # A ticket can be stapled to a package (not to a bare binary), so the install also works offline.
  xcrun stapler staple "$PKG"
  xcrun stapler validate "$PKG"
}

verify() {
  need_pkg
  pkgutil --check-signature "$PKG"
  # What Gatekeeper decides for a downloaded installer: it must be accepted as notarized.
  spctl --assess --type install -vv "$PKG"
  xcrun stapler validate "$PKG"
}

install_test() {
  need_pkg
  if [ -e /usr/local/bin/ospaman ] && [ -z "${CI:-}" ] && [ -z "${FORCE:-}" ]; then
    die "/usr/local/bin/ospaman already exists; set FORCE=1 to overwrite it with this test install"
  fi
  sudo installer -pkg "$PKG" -target /
  test -x /usr/local/bin/ospaman
  echo "architectures: $(lipo -archs /usr/local/bin/ospaman)"
  /usr/local/bin/ospaman --version | tee /dev/stderr | grep -F "v${VERSION}"
  test -f /usr/local/share/doc/ospaman/LICENSE
  echo "Installed and ran v${VERSION}. Remove it with:"
  echo "  sudo rm /usr/local/bin/ospaman && sudo rm -r /usr/local/share/doc/ospaman && sudo pkgutil --forget $IDENTIFIER"
}

cmd="${1:-}"
[ $# -gt 0 ] && shift
case "$cmd" in
  build) build "$@" ;;
  notarize) notarize ;;
  verify) verify ;;
  install-test) install_test ;;
  all)
    build
    notarize
    verify
    if [ "${1:-}" = "--install-test" ]; then install_test; fi
    ;;
esac
