# Versioning & Release Policy

`ospaman` follows [Semantic Versioning 2.0.0](https://semver.org/) driven by [Conventional Commits](https://www.conventionalcommits.org/).

## Release Triggers
- Releases are generated automatically when a PR/MR from `develop` is merged into `main` (via GitHub Actions and GitLab CI). The pipeline recognises a **merge commit** whose first line is `Merge pull request #N from <owner>/develop` (GitHub) or `Merge branch 'develop'` (GitLab). A squash merge replaces that subject, so it does not release.
- The next version is computed from the latest git tag and the Conventional Commit types since it. The `VERSION` file is only a fallback for a repository with no tags.
- **Docs / CI / Test / Chore-only merges do NOT trigger a release.** If every commit since the last tag has type `docs`, `ci`, `test`, `chore`, `style`, or `build`, the release pipeline exits cleanly without tagging or publishing.

## Bump Rules (Breaking vs Non-Breaking)

| Bump | Commit Signal | Criteria |
|---|---|---|
| **MAJOR (`X.0.0`)** | `BREAKING CHANGE:` footer or `type!:` | Incompatible CLI flag/subcommand removal or rename, `--audit --json` schema breaking change, `path.sh` / managed-block marker format break, or dropping supported OS/shell. |
| **MINOR (`0.X.0`)** | `feat:` | Backwards-compatible new TUI view/modal, new CLI flag, new shell/tool recognizer, or new sync capability. |
| **PATCH (`0.0.X`)** | `fix:`, `perf:`, `refactor:` | Bug fixes, trace stability improvements, performance gains, or internal refactors preserving user-facing behavior. |
| **NONE (Skip)** | `docs:`, `ci:`, `test:`, `chore:`, `style:` | Documentation, pipeline tweaks, tests, or repo housekeeping only. |

## What counts as a `path.sh` format break
Users keep a generated `~/.config/ospaman/path.sh` and rc files containing the managed block, and a new version must keep reading and running them.

- **Contract (changing it is a MAJOR break):** the `# >>> ospaman managed >>>` / `# <<< ospaman managed <<<` markers, the column-0 `_pe_prepend <dir>` and `_pe_remove <dir>` call lines (single- or double-quoted), and the meaning "remove, then prepend in order".
- **Internal (a `fix`/`perf` change):** the helper function bodies, variable names and quoting inside the generated script. Older scripts keep working and are replaced the next time the user applies.
- **Compatibility check:** the tests read a script in the older formats and carry its removals forward; keep that test passing when the format changes.

## Build-Time Metadata
`Makefile` injects `Version`, `Commit`, and `BuildDate` into `internal/version` via `-ldflags` on `make build`, `make build-all`, and `make install`.
