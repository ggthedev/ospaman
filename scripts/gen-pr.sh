#!/usr/bin/env bash
set -euo pipefail

# Which branch the pull request goes into. Not given: a branch other than develop goes into develop,
# and develop goes into main (that is the release). The release workflow passes "main" explicitly.
CURRENT_BRANCH="$(git rev-parse --abbrev-ref HEAD)"
BASE_BRANCH="${1:-}"
if [ -z "$BASE_BRANCH" ]; then
  if [ "$CURRENT_BRANCH" = "develop" ]; then BASE_BRANCH=main; else BASE_BRANCH=develop; fi
fi
# Compare with the remote's copy when there is one: a stale local develop would list commits that are
# already merged.
BASE_REF="$BASE_BRANCH"
if git rev-parse --verify --quiet "origin/$BASE_BRANCH" >/dev/null; then BASE_REF="origin/$BASE_BRANCH"; fi

if git rev-parse --verify --quiet "$BASE_REF" >/dev/null && [ "$CURRENT_BRANCH" != "$BASE_BRANCH" ]; then
  RANGE="${BASE_REF}..HEAD"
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
elif [ "$BASE_BRANCH" = "main" ]; then
  # The release: what the next version will be, from everything since the last tag.
  SEMVER_SUMMARY="$(./scripts/semver.sh --dry-run 2>/dev/null || true)"
  cat <<EOF
## Summary
${SEMVER_SUMMARY}

EOF
else
  # A branch going into another branch: say what these commits alone would do to the version. Nothing is
  # released until develop is merged into main.
  if [ -n "$BREAKING" ]; then EFFECT="major"
  elif [ -n "$FEATS" ]; then EFFECT="minor"
  elif [ -n "$FIXES" ]; then EFFECT="patch"
  else EFFECT="none (docs, CI and chore commits do not release)"
  fi
  cat <<EOF
## Summary
Into \`${BASE_BRANCH}\`. Effect of these commits on the next release: ${EFFECT}.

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
