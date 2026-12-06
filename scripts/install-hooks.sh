#!/usr/bin/env bash
set -euo pipefail

HOOK_PATH=".git/hooks/commit-msg"
mkdir -p .git/hooks

cat <<'EOF' > "$HOOK_PATH"
#!/usr/bin/env bash
MSG_FILE="$1"
FIRST_LINE="$(head -n 1 "$MSG_FILE")"

PATTERN='^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([a-z0-9._-]+\))?!?: .+'
if ! echo "$FIRST_LINE" | grep -qE "$PATTERN"; then
  echo "ERROR: Commit message must follow Conventional Commits:" >&2
  echo "  <type>(<optional-scope>)[!]: <description>" >&2
  echo "  Types: feat, fix, docs, style, refactor, perf, test, build, ci, chore, revert" >&2
  exit 1
fi
EOF

chmod +x "$HOOK_PATH"
echo "Installed Conventional Commits hook at $HOOK_PATH"
