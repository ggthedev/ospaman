# Roadmap

## Implemented
- Hybrid static + shell trace audit for `zsh` and `bash` on macOS & Linux (the trace runs your real startup files; see `docs/architecture.md`)
- Direct `$PATH` order editor + File Mode editor (comment, delete, replace, add) with cross-shell sync (`~/.config/ospaman/path.sh`)
- Unified diff preview, atomic symlink-aware writes, timestamped backups, rollback on failure, `--restore`
- Live parent-shell handoff via `ospaman init <zsh|bash>`
- Release binaries and a checksum-verifying installer (`scripts/install.sh`)
- Signed and notarized macOS binaries and a stapled universal `.pkg` installer on the release page (built when the signing secrets are configured)

## Planned (not implemented yet)
- `fish` shell (`config.fish` / `fish_user_paths`) audit & sync support
- `nvm` and other version-manager recognizers in the static parser
- `man` page generation
- Linux packages: `.deb` and `.rpm` (built with nfpm from the release binaries, amd64 and arm64) attached to each release, once the Linux preview has settled; an AUR package if Arch users ask. Flatpak and Snap are not planned: their sandboxes cannot edit the user's real shell startup files or run the user's real shell
- Homebrew tap (`brew install ggthedev/tap/ospaman`): a formula in a `homebrew-tap` repository that the release workflow updates automatically with the per-architecture URLs and SHA-256 sums from `SHA256SUMS`; later, submission to homebrew-core. Brew downloads are not quarantined, so they also sidestep Gatekeeper
- Export/import portable `ospaman` profiles across machines
- Interactive `sudo` elevation helper for `/etc/paths.d/*`
- Watch mode / drift check (`ospaman --check-sync`) for dotfiles CI
- Make the shell trace opt-in, or run it without executing startup files that have side effects
- Move or insert lines in the user's own rc files for reorder and add, instead of recording them only in `path.sh`
