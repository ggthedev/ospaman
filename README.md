# ospaman

**ospaman** (OS PATH manager) is an interactive cross-platform Terminal User Interface (TUI) for macOS and Linux to **audit**, **edit**, **reorder**, and **synchronize** your shell `$PATH` across startup files (`zsh`, `bash`, `/etc/paths`, `/etc/paths.d/*`, `/etc/environment`, `~/.profile`, etc.).

## Install

Download a release binary (macOS and Linux, amd64 and arm64) and verify its SHA-256 checksum with the installer:

```sh
curl -fsSL https://raw.githubusercontent.com/ggthedev/ospaman/main/scripts/install.sh | bash
# pin a version or a directory:
VERSION=0.1.0 INSTALL_DIR="$HOME/.local/bin" bash scripts/install.sh
```

Or build from source with Go (the version in `go.mod`): `make build`, then `make install`.

## Quick Start (Makefile Workflow)

```sh
make help        # Show all available targets
make build       # Build ./bin/ospaman with version metadata
make run         # Build and launch the interactive TUI
make test        # Run full Go test suite with race detector
make lint        # Run go vet checks
make fmt         # Format Go sources
make check       # Full gate: gofmt check, vet, tests, docs, smoke
make vuln        # govulncheck
make build-all   # Cross-compile macOS & Linux binaries into ./dist/
make pr-draft    # Generate PR/MR title & body from Conventional Commits
make hooks       # Install local commit-msg Conventional Commits hook
```

## Key Features

- **Hybrid Origin Audit:** Attributes `$PATH` segments to a `file:line` origin from static parsing (assignments, `source`d scripts, zsh `path=(...)`, `/etc/paths(.d)`, `/etc/environment`, and `eval` of `brew shellenv`, `pyenv`, `rbenv`, `mise` or `conda`) plus a shell trace. The trace **runs your real startup files** in a child login shell for up to 2 seconds, so anything they do (agents, network calls, prompts) happens during an audit. Use `--no-trace` to skip it; the audit then relies on static parsing only. The trace covers zsh and bash; bash 3.2 (macOS system bash) truncates very long file paths, which are then attributed statically.
- **Runtime vs Persisted Guard:** Tags session-only additions (`venv`, `direnv`, manual exports) as `[runtime]` so they are never accidentally persisted unless explicitly promoted.
- **Dual-Mode Editing:**
  - **Direct PATH Order Mode:** Add, remove, disable, deduplicate, or reorder `$PATH` entries directly.
  - **File Mode:** Inspect PATH statements per startup file (Files tab), then comment out (`c`), delete (`x`), replace (`e`) or add (`a`) a statement. Added lines are copied to the other enabled shells' rc files when sibling sync (`s`) is on.
- **Cross-Shell Sync:** Keeps auto-detected active user shell configs (`~/.zshrc`, `~/.bashrc`, `~/.bash_profile`, `~/.profile`) in sync via a managed precedence layer (`~/.config/ospaman/path.sh`) and in-place line edits.
- **Safety First:** Unified diff preview before any write; atomic writes that follow symlinked dotfiles instead of replacing them; edits are refused if a file changed since it was audited, if they would break the file's shell syntax, or if a line is no longer what was audited; failed multi-file writes are rolled back; timestamped backups with one-command rollback (`--restore`, which first saves the current files as a new backup); and `[READ-ONLY / ROOT]` protection for `/etc/*`.
- **Shells:** zsh and bash on macOS and Linux. fish is not supported yet.
- **Live Current-Shell Handoff:** Optional `eval "$(ospaman init zsh)"` (or `bash`) wrapper updates the active terminal `$PATH` immediately on exit.

## Documentation

- [docs/VERSIONING.md](docs/VERSIONING.md) — Semantic Versioning, release triggers, and breaking/non-breaking rules
- [docs/ROADMAP.md](docs/ROADMAP.md) — Planned milestones and capabilities
- [docs/design-notes.md](docs/design-notes.md) — Why it is built this way: shell and platform quirks (`path_helper`, zsh word splitting, bash login files, trace limits)
- [docs/architecture.md](docs/architecture.md) — System design & sync internals
- [docs/cli-and-keys.md](docs/cli-and-keys.md) — CLI flags and TUI keybindings

## License

Licensed under the [Apache License 2.0](LICENSE) — Copyright 2026 Gaurav Gupta.
