# Security policy

## Supported versions

Security fixes go into the latest release. Please update to the newest version before reporting.

## Reporting a vulnerability

Use GitHub's private reporting: **Security → Report a vulnerability** on the repository, or open <https://github.com/ggthedev/ospaman/security/advisories/new>. Please do not open a public issue or pull request for a vulnerability.

Include the version (`ospaman --version`), your operating system and shell, and the smallest set of steps that reproduces the problem. Remove personal information from anything you attach.

This is a spare-time project, so there is no guaranteed response time. Reports are read and answered as soon as possible, and a fix is released with credit to you unless you prefer otherwise.

## What counts

ospaman reads and rewrites shell startup files and `~/.config/ospaman/path.sh`, and it can run a shell. These are in scope:

- writing or restoring a file outside the intended startup files and backups (including through symlinks or crafted backup names);
- shell injection: a crafted directory name or startup-file content that makes `path.sh` or an apply file run something unintended;
- bypassing the checks that protect your files: the stale-file check, the syntax guard, backups and rollback;
- the installer or release artifacts failing their checksum or signature checks.

## What does not count

- The audit trace **runs your real startup files** in a child shell for up to two seconds. That is documented behaviour; use `--no-trace` to skip it.
- Anything that needs you to already control your own startup files or run as root.
- Findings in third-party dependencies that do not affect ospaman. `make vuln` runs `govulncheck` against the code that is actually used.
