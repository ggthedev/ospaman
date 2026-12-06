# Changelog

All notable changes are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- macOS release binaries are signed with a Developer ID certificate and notarized when the signing secrets are configured (the release is unchanged, with a warning, when they are not). `SHA256SUMS` is regenerated after signing.

## [0.1.0] - 2026-12-06

### Added
- Interactive TUI and CLI to audit, edit, reorder and synchronize the shell `$PATH` across zsh and bash startup files on macOS and Linux.
- Hybrid origin audit: static parsing (statements sharing a line, multi-line zsh `path=(...)`, `/etc/paths(.d)`, `/etc/environment`, `source` graph, `brew`/`pyenv`/`rbenv`/`mise`/`conda` eval recognizers) plus an optional shell trace with a hard 2 second limit. The trace runs the real startup files; `--no-trace` skips it.
- Direct PATH order editor and File Mode (comment, delete, replace, add statements, optional sibling-shell sync).
- A managed layer, `~/.config/ospaman/path.sh`, that is shell-quoted, behaves the same under sh, bash and zsh, keeps removals until a directory is added back, and costs about 6 ms to source.
- Safe writes: unified diff preview, verification against the file as it is now, shell-syntax guard, atomic writes that follow symlinks, rollback on failure, timestamped backups, and `--restore` (which first saves the current files).
- `ospaman init <zsh|bash>` wrapper that updates the current shell on exit, and `--audit` with `--json`.
- Release binaries for macOS and Linux (amd64, arm64) with SHA-256 checksums and a verifying installer (`scripts/install.sh`).
