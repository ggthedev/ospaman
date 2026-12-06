# Roadmap

## Implemented
- Hybrid static + shell trace audit for `zsh` and `bash` on macOS & Linux (the trace runs your real startup files; see `docs/architecture.md`)
- Direct `$PATH` order editor + File Mode editor (comment, delete, replace, add) with cross-shell sync (`~/.config/ospaman/path.sh`)
- Unified diff preview, atomic symlink-aware writes, timestamped backups, rollback on failure, `--restore`
- Live parent-shell handoff via `ospaman init <zsh|bash>`
- Release binaries and a checksum-verifying installer (`scripts/install.sh`)

## Planned (not implemented yet)
- `fish` shell (`config.fish` / `fish_user_paths`) audit & sync support
- `nvm` and other version-manager recognizers in the static parser
- `man` page generation & Homebrew formula tap
- Export/import portable `ospaman` profiles across machines
- Interactive `sudo` elevation helper for `/etc/paths.d/*`
- Watch mode / drift check (`ospaman --check-sync`) for dotfiles CI
- Make the shell trace opt-in, or run it without executing startup files that have side effects
- Move or insert lines in the user's own rc files for reorder and add, instead of recording them only in `path.sh`
- A signed, notarized and stapled macOS `.pkg` installer (needs a Developer ID Installer certificate; one universal binary built with `lipo`; installs to `/usr/local/bin`), for double-click and MDM installs
