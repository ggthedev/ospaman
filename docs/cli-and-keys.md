# CLI & Keybindings Reference

## CLI Usage
```sh
ospaman                     # Launch interactive TUI
ospaman --audit             # Print human-readable PATH audit (includes zsh/bash drift)
ospaman --audit --json      # Print JSON audit report
ospaman --audit --no-trace  # Static audit only: skips the shell trace, which runs your real startup files
ospaman init zsh            # Emit zsh wrapper for live session apply
ospaman init bash           # Emit bash wrapper for live session apply
ospaman --restore list      # List timestamped backups
ospaman --restore <id>      # Restore a backup (prints the ID of the snapshot it took first)
ospaman --version           # Print SemVer & build metadata
```

The `init` wrapper sets `OSPAMAN_APPLY_FILE`; after an apply the TUI writes a single quoted `export PATH=...` line there and the wrapper sources it, so the current terminal updates when you quit. Without the wrapper the TUI prints the same quoted `export` command for you to run.

### JSON report
`--audit --json` prints one object with: `os`, `active_shell`, `trace_status` (`ok`, `timed_out`, `skipped`, `failed`), `entries` (each with `index`, `raw_dir`, `expanded_dir`, `status`, `origins`, `is_duplicate`, `is_runtime_only`, `symlink_target`, `exec_count`), `files`, `collisions`, `drift` and `warnings`. Warnings include trace problems (timeout, failure, no file/line data).

## TUI Keybindings

The TUI has four tabs: **1** PATH Order, **2** Files & Sync, **3** Audit & Collisions, **4** Sync Config & Backups.

### Everywhere
| Key | Action |
|---|---|
| `1`-`4`, `Tab` / `→` | Next tab (or jump to tab 1–4) |
| `Shift+Tab` / `←` | Previous tab |
| `/` | Filter the current list: type, then `Enter` to keep it. `Esc` clears an active filter. |
| `?` | Help |
| `q` / `Ctrl+C` | Quit |

While a filter is active, the cursor moves only over visible rows and every key acts on a visible row. On the PATH tab, reorder (`K`/`J`), `D` and `x` need the filter cleared, because they would touch rows you cannot see.

### PATH Order tab
| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑`, `PgUp`/`PgDn`, `Home`/`End` | Move cursor |
| `K` / `J`, `Shift+↑/↓` | Move the entry up / down |
| `a` | Add a directory (`Tab` autocompletes, `Ctrl+P` cycles top / bottom / before cursor) |
| `d` / `Delete` | Remove the entry |
| `p` | Promote a `[runtime]` entry so it is persisted |
| `D` | Remove duplicates |
| `x` | Prune directories that do not exist |
| `w` | Preview the diff and apply |

### Files & Sync tab
| Key | Action |
|---|---|
| `j`/`k`, `PgUp`/`PgDn` | Select a startup file |
| `n` / `p` | Next / previous statement in the file |
| `c` | Comment out or restore the statement |
| `x` | Delete the statement |
| `e` | Replace the statement (edit it on one line) |
| `a` | Add a PATH statement to the end of the file |
| `s` | Toggle sibling-shell sync: an added line is also appended to the other enabled shells' rc files |

Edits show a diff first. Root-owned files show the `sudo` command instead of editing.

### Audit & Collisions tab
`j`/`k`, `PgUp`/`PgDn` move through shadowed commands; the list scrolls to the cursor, and the filter matches command names.

### Sync Config & Backups tab
| Key | Action |
|---|---|
| `j`/`k` | Move over targets and options |
| `Space` / `Enter` | Toggle a target rc file, hard-delete (delete instead of comment out), or sibling sync |
| `J` / `K` | Choose a backup |
| `r` | Restore the chosen backup. Asks first (`Enter`/`y` to restore, `Esc`/`n` to cancel) and saves the current files as a new backup before overwriting. |

### Diff preview
`j`/`k` and `PgUp`/`PgDn` scroll; `Enter`/`y` applies and backs up; `Esc`/`n`/`q` cancels. Plan warnings (for example "left this file alone because it changed") appear at the top.
