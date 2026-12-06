# Contributing

Thanks for helping. ospaman edits people's shell startup files, so correctness and safety matter more than speed. Bug reports, small fixes and test results from other systems are all useful. Everyone taking part is expected to follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Ways to help

- **Report a bug** with the template. Include `ospaman --version` and, if you can, the static audit with your home folder removed: `ospaman --audit --no-trace 2>&1 | sed "s#$HOME#~#g"`.
- **Try it on your system.** macOS is the main target. Linux is a preview, so reports from other distributions and from arm64 machines are especially valuable.
- **Pick up a roadmap item.** See [ROADMAP.md](ROADMAP.md) and the issues labelled `good first issue`.

## Set up

You need the Go version in `go.mod`, plus `zsh` and `bash` for the tests that run real shells.

```sh
make build      # ./bin/ospaman
make test       # tests with the race detector
make check      # the full gate: gofmt, vet, tests, docs, smoke test
make hooks      # optional: a local check that commit messages follow Conventional Commits
```

`make check` must pass before you open a pull request.

## Branches and pull requests

1. Fork the repository and branch from **`develop`**.
2. Open the pull request against **`develop`**, not `main`.
3. Use a [Conventional Commits](https://www.conventionalcommits.org/) title, for example `fix(audit): ...`. The title or commit subject decides the next version:

| Type | Effect on the version |
|---|---|
| `feat:` | minor (0.1.x to 0.2.0) |
| `fix:`, `perf:`, `refactor:` | patch |
| `!` after the type, or `BREAKING CHANGE:` | major |
| `docs:`, `ci:`, `chore:`, `test:` | no release |

Maintainers release by merging `develop` into `main` with a merge commit. See [VERSIONING.md](VERSIONING.md).

## Changes that write files

The planner and the apply step edit real files, so they follow stricter rules:

- Write a **failing test first**, then the change. Bugs get a regression test.
- Tests that need a shell skip when it is not installed, so run them where `zsh` and `bash` exist.
- Never weaken a safety check (stale-file detection, syntax guard, backup, rollback) to make a test pass.
- Keep the diff preview truthful: it must show exactly what will be written.

To check Linux from a Mac or another machine with Docker (bash trace tests skip as root; that is expected):

```sh
git ls-files | tar -cf - -T - | docker run -i --rm golang:1.26 bash -c \
  'mkdir /src && tar -x -C /src && cd /src && apt-get update -qq && apt-get install -y -qq zsh >/dev/null && go test ./...'
```

If you change flags or keys, run `make doc-gen` and commit the regenerated files in `docs/generated/`.

## License

By contributing you agree that your work is licensed under the [Apache License 2.0](../LICENSE), the same as the project.

## Security

Please do not open a public issue for a vulnerability. See [SECURITY.md](SECURITY.md).
