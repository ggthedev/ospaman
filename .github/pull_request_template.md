<!--
Thanks for contributing. See docs/CONTRIBUTING.md.
- Open this pull request against `develop` (only maintainers merge `develop` into `main`).
- Use a Conventional Commits title, for example `fix(audit): ...`. It decides the next version.
-->

## Summary
<!-- What changes and why. Run `make pr-draft` to generate this section from Conventional Commits. -->

## SemVer Impact
- [ ] Breaking (`MAJOR`)
- [ ] Feature (`MINOR`)
- [ ] Fix / Perf (`PATCH`)
- [ ] Docs / CI / Chore only (no release)

## Verification
- [ ] `make check` (`fmt`, `lint`, `test`, `docs`)
- [ ] `make build-all`
- [ ] A test covers the change (written first for bug fixes; required for anything that writes files)
- [ ] Docs, `CHANGELOG.md` and generated docs (`make doc-gen`) are updated if behaviour changed
