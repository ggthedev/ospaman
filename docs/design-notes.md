# Design Notes

Why `ospaman` is built the way it is: the platform and shell facts that shaped the design. For how it works, see [architecture.md](architecture.md).

## macOS `path_helper` & Precedence
- `/etc/zprofile` and `/etc/profile` invoke `/usr/libexec/path_helper -s`, which reads `/etc/paths` and `/etc/paths.d/*` *after* `~/.zshenv`.
- Consequently, user-managed `$PATH` overrides in `zsh` must run in `~/.zprofile` or `~/.zshrc` (not `~/.zshenv`).
- `ospaman` places `# >>> ospaman managed >>>` at the end of active user rc files (`~/.zshrc`, `~/.bashrc`, `~/.bash_profile`, `~/.profile`).

## Hybrid Audit Strategy
- Static parsing plus recursive `source`/`.` resolves exact editable `file:line` spans without side effects.
- Shell trace (`zsh -l -i -x` / `bash -l -i -x`, reduced environment, `TERM=dumb`, hard `2s` limit, xtrace read from `ZSH_XTRACEFD`/`BASH_XTRACEFD` and stderr) captures dynamic mutations. It is not a sandbox: it runs the real startup files. Static recognizers cover `brew shellenv`, `pyenv`, `rbenv`, `mise` and `conda`.
- Live `$PATH` entries absent from shell startup audit are tagged `[runtime]` (e.g., `venv`, `direnv`) and guarded from accidental persistence.

## Symlink & Portability Policy
- Home-relative paths are normalized to `$HOME/...` on write and expanded on read without `filepath.EvalSymlinks` collapsing (preserving `/opt/homebrew`, `nvm/current`, etc.).
- Writes to a symlinked rc file (for example a dotfiles-managed `~/.zshrc`) go to the link's target, so the link is kept.

## Shell Quirks That Shaped the Design
- **zsh does not word-split unquoted `$PATH`.** A `for d in $PATH` loop with `IFS=:` works in sh and bash but runs once over the whole string in zsh, so `path.sh` walks `$PATH` with parameter expansion (`${rest%%:*}`, `${rest#*:}`) instead.
- **`path.sh` is sourced by every interactive and login shell, so its cost is paid on every new terminal.** The first version called a PATH-walking helper once per directory (34 directories × 41 entries) and cost about 100 ms per source; a login zsh sources it from both `.zprofile` and `.zshrc`. It now records names and makes a single pass (about 6 ms). A test bounds the cost in `sh`, `bash` and `zsh`.
- **Real PATH entries have trailing slashes** (`/a/b/`). Removals are recorded as cleaned paths, so matching ignores trailing slashes (a bare `/` is kept); otherwise the entry silently survives.
- **Directory names must be data.** `$(…)`, backticks, quotes, spaces and backslashes all occur in real paths. Everything written to shell files is single-quoted, with only a leading `$HOME` left expandable. Matching uses a quoted `case` pattern so `*`, `?`, `[` stay literal.
- **bash login shells read only the first of `~/.bash_profile`, `~/.bash_login`, `~/.profile`.** Creating `~/.bash_profile` while only `~/.profile` exists silently stops `~/.profile` from loading, so the sync target is the first existing file.
- **macOS system bash is 3.2.** It ignores `BASH_XTRACEFD` (xtrace goes to stderr, so both are read), and it truncates the expanded `PS4` at about 100 characters, so a very long path loses the `|line|` field.
- **Syntax checks must pick the right shell.** `bash -n` rejects valid zsh (`.zshrc` is checked with `zsh -n`), and many real rc files already fail a check. An edit is refused only if the file passed before and fails after.
- **Anything that mutates `PATH` later wins.** `mise activate` and direnv re-add entries on every prompt, and version managers that prepend in `.zshrc` run after the managed block. Those entries cannot be removed by editing files; change the tool's own configuration.
- **A traced `PATH=` line shows the whole expanded value.** Attributing every segment to it would blame the last file for all inherited directories, so only newly added directories are attributed.
