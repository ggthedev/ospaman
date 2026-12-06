#!/usr/bin/env bash
set -euo pipefail

BASE_BRANCH="${1:-main}"
if git rev-parse --verify "$BASE_BRANCH" >/dev/null 2>&1 && [ "$(git rev-parse --abbrev-ref HEAD)" != "$BASE_BRANCH" ]; then
  RANGE="${BASE_BRANCH}..HEAD"
else
  LAST_TAG="$(git describe --tags --abbrev=0 2>/dev/null || true)"
  RANGE="${LAST_TAG:+${LAST_TAG}..}HEAD"
fi

SUBJECTS="$(git log "$RANGE" --no-merges --pretty=format:'%s (%h)' 2>/dev/null || true)"
if [ -z "$SUBJECTS" ]; then
  echo "No commits found in range: $RANGE"
  exit 0
fi

BREAKING=""
FEATS=""
FIXES=""
OTHER=""

while IFS= read -r line; do
  if echo "$line" | grep -qE '^[a-z]+(\([^)]+\))?!:'; then
    BREAKING="${BREAKING}- ${line}\n"
  elif echo "$line" | grep -qE '^feat(\([^)]+\))?:'; then
    FEATS="${FEATS}- ${line}\n"
  elif echo "$line" | grep -qE '^(fix|perf|refactor)(\([^)]+\))?:'; then
    FIXES="${FIXES}- ${line}\n"
  else
    OTHER="${OTHER}- ${line}\n"
  fi
done <<< "$SUBJECTS"

if [ -n "${RELEASE_NOTES:-}" ]; then
  # A release page already has its own title; say what the changes are measured against, instead of
  # the PR forecast ("Current: vX | Next: vY") that reads as a contradiction there.
  printf '## Changes since %s\n\n' "${LAST_TAG:-the first commit}"
else
  SEMVER_SUMMARY="$(./scripts/semver.sh --dry-run 2>/dev/null || true)"
  cat <<EOF
## Summary
${SEMVER_SUMMARY}

EOF
fi

if [ -n "$BREAKING" ]; then
  printf "### Breaking Changes\n%b\n" "$BREAKING"
fi
if [ -n "$FEATS" ]; then
  printf "### Features\n%b\n" "$FEATS"
fi
if [ -n "$FIXES" ]; then
  printf "### Fixes & Improvements\n%b\n" "$FIXES"
fi
if [ -n "$OTHER" ]; then
  printf "### Docs, Tests & Maintenance\n%b\n" "$OTHER"
fi

# The checklist is for a PR description. A published release body is not a to-do list.
if [ -z "${RELEASE_NOTES:-}" ]; then
  cat <<'EOF'
## Verification
- [ ] `make check` (`fmt`, `lint`, `test`, `docs`) passes
- [ ] `make build-all` cross-compiles cleanly
EOF
fi
