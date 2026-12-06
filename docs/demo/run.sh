#!/usr/bin/env bash
# Starts ospaman against a throwaway, deliberately messy home folder, so a recording (or a quick
# try-out) never touches or shows your real files, PATH or user name.
#
#   docs/demo/run.sh                    open the TUI on the fake home
#   docs/demo/run.sh --audit --no-trace pass any arguments to ospaman
#
# The fake home is $DEMO_HOME (default /tmp/ospaman-demo) and is rebuilt on every run. Nothing outside
# it is written. ospaman is taken from $OSPAMAN, else ./bin/ospaman, else the PATH.
#
# On macOS the system's path_helper still adds the directories of software installed on YOUR machine
# (from /etc/paths.d). For a recording, use the container instead: make demo-image, then
# docker run -it --rm ospaman-demo (see docs/demo/demo.tape).
set -euo pipefail
cd "$(dirname "$0")/../.." 2>/dev/null || true

BIN="${OSPAMAN:-}"
if [ -z "$BIN" ]; then
  if [ -x ./bin/ospaman ]; then BIN="$PWD/bin/ospaman"; else BIN="$(command -v ospaman || true)"; fi
fi
[ -x "$BIN" ] || { echo "run.sh: build ospaman first (make build)" >&2; exit 1; }

H="${DEMO_HOME:-/tmp/ospaman-demo}"
mkdir -p "$H"
find "$H" -mindepth 1 -delete   # start from a clean home, but keep the folder itself
mkdir -p "$H/.cargo/bin" "$H/.local/bin" "$H/go/bin" "$H/tools/node/bin" "$H/tools/node-old/bin" "$H/proj/.venv/bin"

# Small stand-in programs, so the audit can show commands that exist in more than one directory.
tool() { printf '#!/bin/sh\necho "%s"\n' "$1" > "$2" && chmod +x "$2"; }
tool cargo        "$H/.cargo/bin/cargo"
tool python3-new  "$H/.local/bin/python3"
tool gofmt        "$H/go/bin/gofmt"
tool node-20      "$H/tools/node/bin/node"
tool node-14      "$H/tools/node-old/bin/node"

# Startup files with the usual accumulation: a duplicate, directories that no longer exist, and a
# directory that is added from two places.
cat > "$H/.zshenv" <<'EOF'
export PATH="$HOME/.cargo/bin:$PATH"
export PATH="$HOME/tools/node-old/bin:$PATH"
export PATH="$HOME/old-sdk/bin:$PATH"
EOF
cat > "$H/.zprofile" <<'EOF'
export PATH="$HOME/.local/bin:$PATH"
export PATH="$HOME/go/bin:$PATH"
EOF
cat > "$H/.zshrc" <<'EOF'
# editor and tools
export PATH="$HOME/.local/bin:$PATH"
export PATH="$HOME/tools/node/bin:$PATH"
export PATH="$PATH:$HOME/.deno/bin"
EOF

# What a terminal opened in that home would have: let a login shell build the PATH from the fake
# startup files, then add one session-only entry (a virtualenv) on top.
BASE_ENV=(HOME="$H" USER=demo SHELL=/bin/zsh LANG=en_US.UTF-8)
LOGIN_PATH="$(env -i "${BASE_ENV[@]}" TERM=dumb PATH=/usr/local/bin:/usr/bin:/bin \
  zsh -l -i -c 'printf %s "$PATH"' 2>/dev/null)"

# A clean environment: nothing from the real machine except the program itself.
exec env -i "${BASE_ENV[@]}" TERM="${TERM:-xterm-256color}" \
  PATH="$H/proj/.venv/bin:$LOGIN_PATH" \
  "$BIN" "$@"
