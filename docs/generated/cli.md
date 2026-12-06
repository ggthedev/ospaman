# CLI Reference

```
ospaman — interactive macOS & Linux $PATH auditor and sync editor

Usage:
  ospaman                         Launch interactive TUI
  ospaman --audit [--json]        Print $PATH origin & collision audit
  ospaman init <zsh|bash>         Emit shell wrapper for live current-shell apply
  ospaman --restore <id|list>     List or restore timestamped config backups
  ospaman --version               Show version and build metadata

Flags:
  -audit
    	Print non-interactive PATH audit report and exit
  -json
    	Output audit report as JSON (use with --audit)
  -no-trace
    	Skip the shell trace. The trace starts your login+interactive shell, which runs your real startup files (and anything they do) for up to 2s
  -restore string
    	Restore a backup by ID (or 'list' to show backups)
  -v	Print version information and exit
  -version
    	Print version information and exit
```
