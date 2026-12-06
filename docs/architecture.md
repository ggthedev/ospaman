# Architecture

`ospaman` finds where each `$PATH` entry comes from, lets you change the list in a TUI, and writes the result back to your shell startup files. It supports zsh and bash on macOS and Linux.

## Data flow

```text
startup files ─► static parser ─┐
 (platform)       (audit)       ├─► AuditReport ─► TUI working list ─► plan ─► verify ─► apply ─► re-audit
shell trace ────────────────────┘    entries,        add / remove /     (sync)  (sync)    (sync:    (tui)
 (audit, optional)                   origins,        reorder                              backup,
                                     files,                                               atomic
                                     collisions                                           write)
```

| Package | Role |
|---|---|
| `internal/platform` | Startup-file discovery in real load order, `$HOME` portability, shell quoting (`ShellQuote`, `ShellQuoteDir`, `SplitShellWords`). |
| `internal/audit` | `static.go` and `assign.go` (parse PATH statements), `trace.go` (shell trace), `diagnostics.go` (health, duplicates, shadowing, drift), `model.go` (report types). |
| `internal/sync` | `planner.go` (plans), `linefix.go` (line rewriting and syntax guard), `managed.go` (`path.sh` renderer and reader), `diff.go` (apply, backups, restore). |
| `internal/shell` | `ospaman init` wrapper and the current-shell apply file. |
| `internal/tui` | Bubble Tea model; `visible.go` keeps cursors on filtered rows. |
| `cmd/ospaman` | CLI flags, JSON and text audit output. |

## Audit pipeline

1. **Startup discovery (`internal/platform`):** the files each shell reads, in the order it reads them. zsh on macOS reads `/etc/zshenv` before `~/.zshenv`. A bash login shell reads only the first existing file of `~/.bash_profile`, `~/.bash_login`, `~/.profile`, so only that one is listed. `/etc/paths.d/*` and `/etc/profile.d/*.sh` are expanded.
2. **Static parse (`internal/audit/static.go`, `assign.go`):** `ParsePathAssignment` locates a simple `[export] PATH=value` inside a line (prefix, value, suffix), so a statement that shares a line with other commands is read correctly. It declines anything it cannot rewrite with certainty (command substitution, mixed quoting, escapes), and those are reported but not editable. Also parsed: zsh `path=(...)` including multi-line arrays (read-only), `/etc/paths`, `/etc/environment`, `source`/`.` (followed recursively), and `eval` of `brew shellenv`, `pyenv`, `rbenv`, `mise` and `conda`. Only `_pe_prepend` call lines are read from the generated `path.sh`.
3. **Shell trace (`internal/audit/trace.go`):** optional, on by default (`--no-trace` skips it). It starts `zsh`/`bash -l -i -x` with a reduced environment and a hard 2 s limit (own process group, killed with everything it started). **It is not a sandbox: your real startup files run.** xtrace is read from `ZSH_XTRACEFD`/`BASH_XTRACEFD` and from stderr (bash 3.2 ignores `BASH_XTRACEFD`). A traced `PATH=` assignment shows the whole expanded value, so only directories the assignment newly adds are attributed to it. The audit warns when the trace times out, fails, or captures no file/line data.
4. **Diagnostics (`internal/audit/diagnostics.go`):** existence, permissions, symlink targets, duplicates, `[runtime]` session-only entries, shadowed commands (a symlink to an executable counts as a command; a dangling link does not), and zsh/bash drift for `--audit`.

## Editing model

The TUI edits a working list. Applying it produces a plan of file edits. Where an edit is written depends on where the entry came from:

| Entry comes from | What the tool does |
|---|---|
| An editable statement in a user-owned file | The line is rewritten in place: exact segments removed, all removals for one line in one pass; a line left with nothing is commented out (`# [ospaman disabled] …`), or deleted in hard-delete mode. Indented lines become a `:` no-op so a block never ends up empty. |
| A root-owned file, `eval` output, trace-only, inherited, `path.sh` itself, or an edit that was refused | A `_pe_remove` line in `path.sh`. |
| A session-only `[runtime]` entry | Never persisted unless promoted with `p`. |

**Reordering and adding are stored only in `path.sh`** (as `_pe_prepend` lines, in your order). They do not move or insert lines in your own rc files.

Plans are verified before anything is written:

- Each edited line must still equal what the audit saw. A line that moved is relocated only if its text occurs exactly once; otherwise the file is left alone and the removal goes through `path.sh`, with a warning.
- If the file passed `bash -n` (or `zsh -n` for zsh files) before and would fail after, it is not written and the removal goes through `path.sh`. A file that already failed to parse never blocks an edit.
- `ApplyPlan` refuses to run if any file changed since the plan was made. A failed multi-file write rolls the earlier files back and the error names the backup.

## Managed layer (`~/.config/ospaman/path.sh`)

Each enabled rc file ends with one block that sources it:

```sh
# >>> ospaman managed >>>
[ -f "$HOME/.config/ospaman/path.sh" ] && . "$HOME/.config/ospaman/path.sh"
# <<< ospaman managed <<<
```

`path.sh` does not replace `$PATH`. It edits the `$PATH` the shell already has: strip every recorded directory, put the prepended ones in front in your order, leave everything else where it is.

```sh
_pe_norm() { … }                       # strip trailing slashes ("/a/b/" is "/a/b")
_pe_remove()  { … }                    # record a directory to drop
_pe_prepend() { … }                    # record a directory for the front
_pe_drop=":"; _pe_front=""

_pe_remove '/opt/old/bin'              # removals, kept until the directory is added back
_pe_prepend "$HOME"'/.local/bin'       # emitted last-first so index 0 ends up first
…
# one pass over $PATH: keep what was not recorded, then put _pe_front in front
export PATH
unset -f _pe_norm _pe_remove _pe_prepend
unset _pe_new _pe_rest _pe_d _pe_t _pe_front _pe_drop
```

- **Compatibility contract:** the markers above and the column-0 `_pe_prepend <dir>` / `_pe_remove <dir>` call lines. The helper bodies are internal and may change. Older files keep working and are read back; they pick up a newer helper the next time you apply.
- **Quoting:** every directory is single-quoted, with only a leading `$HOME` left expandable, so a directory name is data and never code. Matching uses a quoted string pattern, so glob characters in names stay literal.
- **Shell compatibility:** no `IFS` word splitting (zsh does not split `$PATH`), nothing zsh- or bash-specific. Tested under `sh`, `bash` and `zsh`.
- **Cost:** about 6 ms per source with 34 directories and a 41-entry PATH. An earlier version walked the whole PATH once per directory and cost about 100 ms; a test now bounds it.
- **Idempotent:** a login zsh sources it from `.zprofile` and again from `.zshrc`. The second run changes nothing.

### Builds from before the rename
Early development builds were called `patheditor` and kept their state under that name. These are still recognised, so the first apply converts them instead of leaving two managed blocks:

- a `# >>> patheditor managed >>>` block in an rc file is replaced in place by the current block;
- `~/.config/patheditor/path.sh` is read: its directories are treated as managed (not session-only) and its removals are carried into the new script. It is no longer sourced afterwards, and the plan warns that you can delete it;
- backups under `~/.local/state/patheditor/backups` are listed and can be restored;
- `# [patheditor disabled]` lines can still be re-enabled.

## What runs when

| Event | Executes |
|---|---|
| Audit with trace (TUI start, `--audit`) | Your real startup files, in a child login shell, for up to 2 s (up to three traces for `--audit`, for drift). Use `--no-trace` to avoid this. |
| Every new interactive or login shell, after apply | `path.sh`, about 6 ms. Non-interactive `zsh -c` / `bash -c` do not read the files that hold the block. |
| Apply | Only file writes under your home, after a backup. `bash -n` / `zsh -n` parse checks do not execute the file. |

## Safety

- Unified diff preview and confirmation before every write; plan warnings are shown with the diff.
- Atomic writes to the symlink's target, so dotfile links stay links. File mode is kept.
- Timestamped backups under `~/.local/state/ospaman/backups/<id>/` (directory `0700`, files `0600`); IDs are unique and validated on restore.
- Restore first saves the current files as a new backup, and the TUI asks before restoring.
- After apply or restore the TUI rebuilds its audit from disk, so later edits never use stale line numbers.
- Root-owned system files (`/etc/paths`, `/etc/zprofile`, …) are not edited when you run as a normal user; the TUI shows the `sudo` command instead.

## Known limits

- Anything that changes `PATH` after `path.sh` runs can undo it: `mise activate` or direnv re-adding entries at each prompt, version managers that prepend in `.zshrc` after the block.
- `path_helper` (macOS `/etc/zprofile`) re-sorts the system entries for login shells, and they come from root-owned files; only `path.sh` can override them.
- The parser is line-based. A `PATH=` assignment inside a heredoc, a `case` branch or a function that generates another script looks like a normal statement. The diff preview is the safeguard.
- bash 3.2 truncates the expanded `PS4` at about 100 characters, so a very long `$HOME` path loses trace line numbers; those entries fall back to static attribution.
- Parse checks prove the file still parses, not that it still means the same.
- Linux behaviour is covered by tests that fake the `/etc` layout; it has not been run on a real Linux machine.
