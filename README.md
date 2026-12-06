# 🧭 ospaman

**ospaman** (*OS PATH manager*) is an interactive terminal UI for macOS and Linux that shows you **where every directory in your `$PATH` comes from**, and lets you **audit, edit, reorder and synchronize** it across your shell startup files (`zsh`, `bash`, `/etc/paths`, `/etc/paths.d/*`, `/etc/environment`, `~/.profile`, …).

![ospaman: find the line that adds each PATH entry, remove a duplicate and dead directories, preview the diff, apply with a backup](docs/demo/demo.gif)

*A recording on a throwaway test machine: every entry with its file and line, a duplicate and missing directories removed, the exact diff previewed, and the change applied with a backup.*

## 🤔 Why?

Your `$PATH` is assembled by a dozen files and tools: macOS `path_helper`, Homebrew, `mise`, `cargo`, a long-forgotten line in `~/.zshenv`. When the wrong `python` wins or a directory won't go away, finding out *which line* put it there is the hard part. ospaman answers that, and then lets you fix it safely, with a diff, a backup and an undo.

```text
ospaman audit (darwin/zsh, trace=ok)

 1. [OK     ] $HOME/.cargo/bin                         <- /Users/you/.zshrc:12 (static_assign)
 2. [OK     ] /opt/homebrew/bin                        <- /Users/you/.zprofile:3 (dynamic_eval)
 3. [DUP    ] /usr/local/bin                           <- /etc/paths:1 (etc_paths)
 4. [MISSING] $HOME/old-tools/bin                      <- /Users/you/.zshenv:7 (static_assign)
 5. [RUNTIME] $HOME/proj/.venv/bin                     <- runtime

Shadowed Commands (1):
  python3          winner=/opt/homebrew/bin shadowed=/usr/bin
```

## 📦 Install

**macOS:** download `ospaman-vX.Y.Z-macos-universal.pkg` from the [Releases](https://github.com/ggthedev/ospaman/releases) page and open it. It is signed and notarized by Apple and installs one universal binary (Apple silicon and Intel) to `/usr/local/bin`. To remove it: `sudo rm /usr/local/bin/ospaman` and `sudo pkgutil --forget io.github.ggthedev.ospaman`.

**macOS and Linux, from a terminal:** download a release binary (amd64 and arm64) and verify its SHA-256 checksum with the installer:

```sh
curl -fsSL https://raw.githubusercontent.com/ggthedev/ospaman/main/scripts/install.sh | bash
# or pin a version and a directory (the latest release is used when VERSION is not set):
VERSION=0.1.2 INSTALL_DIR="$HOME/.local/bin" bash scripts/install.sh
```

Or build from source with Go (the version in `go.mod`): `make build`, then `make install`.

> **Linux is a preview.** It is tested on Debian/Ubuntu-family systems with bash and zsh (amd64, and arm64 under emulation). Other distributions should work but are best-effort. Edits always show a diff first and keep a backup, but please [report problems](https://github.com/ggthedev/ospaman/issues).

## 🚀 Usage

```sh
ospaman                      # open the interactive TUI
ospaman --audit              # print the origin & collision report
ospaman --audit --no-trace   # static analysis only (skips running your startup files)
ospaman --restore list       # list backups; --restore <id> rolls one back
eval "$(ospaman init zsh)"   # optional: update the current terminal when you quit
```

Inside the TUI: `1`–`4` switch tabs, `j`/`k` move, `K`/`J` reorder, `a` add, `d` remove, `/` filter, `w` preview the diff and apply, `?` help. The full list is in [CLI and Keys](docs/cli-and-keys.md).

## ✨ Key Features

- 🔍 **Hybrid origin audit:** attributes `$PATH` segments to a `file:line` from static parsing (assignments, `source`d scripts, zsh `path=(...)`, `/etc/paths(.d)`, `/etc/environment`, and `eval` of `brew shellenv`, `pyenv`, `rbenv`, `mise` or `conda`) plus a shell trace. The trace **runs your real startup files** in a child login shell for up to 2 seconds, so anything they do (agents, network calls, prompts) happens during an audit. Use `--no-trace` to skip it. The trace covers zsh and bash; bash 3.2 (macOS system bash) truncates very long file paths, which are then attributed statically.
- 🧪 **Runtime vs persisted guard:** session-only additions (`venv`, `direnv`, manual exports) are tagged `[runtime]` so they are never persisted unless you promote them.
- ✏️ **Two ways to edit:**
  - **Direct PATH order:** add, remove, disable, deduplicate or reorder entries.
  - **File mode:** inspect PATH statements per startup file, then comment out (`c`), delete (`x`), replace (`e`) or add (`a`) a statement. Added lines are copied to the other enabled shells when sibling sync (`s`) is on.
- 🔄 **Cross-shell sync:** keeps your active shell configs (`~/.zshrc`, `~/.bashrc`, `~/.bash_profile`, `~/.profile`) in sync through a managed layer (`~/.config/ospaman/path.sh`, about 6 ms to source) plus in-place line edits.
- 🛡️ **Safety first:**
  - a unified diff preview before any write;
  - atomic writes that follow symlinked dotfiles instead of replacing them;
  - edits are refused if a file changed since it was audited, or if they would break the file's shell syntax;
  - failed multi-file writes are rolled back;
  - timestamped backups with one-command rollback (`--restore` first saves your current files too);
  - `[READ-ONLY / ROOT]` protection for system files under `/etc`.
- ⚡ **Live hand-off:** the optional `init` wrapper updates your current terminal's `$PATH` the moment you quit.
- 🐚 **Shells:** zsh and bash on macOS and Linux. fish is not supported yet.

## 📚 Documentation

For how it works, what it writes and where its limits are, see [Architecture](docs/architecture.md). Every flag and TUI key is listed in [CLI and Keys](docs/cli-and-keys.md).
The `docs/` folder also holds the design notes, versioning rules and roadmap. To report a bug or contribute, see [Contributing](docs/CONTRIBUTING.md).

## 🛠️ Development

```sh
make help        # list all targets
make build       # build ./bin/ospaman with version metadata
make run         # build and launch the TUI
make test        # tests with the race detector
make check       # full gate: gofmt check, vet, tests, docs, smoke
make vuln        # govulncheck
make build-all   # cross-compile macOS & Linux binaries into ./dist/
make pr-draft    # PR/MR body from your branch's Conventional Commits (BASE=main to override)
make hooks       # install the Conventional Commits commit-msg hook
```

## 📄 License

Licensed under the [Apache License 2.0](LICENSE). Copyright 2026 Gaurav Gupta. See [NOTICE](NOTICE) for attribution and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for the licenses of the libraries compiled into the binaries.
