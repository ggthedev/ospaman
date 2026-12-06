// Package shell emits POSIX shell wrapper functions enabling live parent-shell
// $PATH updates upon exiting ospaman.
package shell

import (
	"fmt"
	"os"
	"strings"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

// InitScript returns a shell wrapper function for zsh or bash.
func InitScript(sh string) (string, error) {
	switch sh {
	case "zsh", "bash", "sh":
		return `# ospaman shell integration — add to your ~/.zshrc or ~/.bashrc:
#   eval "$(ospaman init ` + sh + `)"
ospaman() {
  local _pe_tmp
  _pe_tmp="$(mktemp "${TMPDIR:-/tmp}/ospaman.XXXXXX")" || return 1
  OSPAMAN_APPLY_FILE="$_pe_tmp" command ospaman "$@"
  local _pe_rc=$?
  if [ $_pe_rc -eq 0 ] && [ -s "$_pe_tmp" ]; then
    . "$_pe_tmp"
  fi
  rm -f "$_pe_tmp"
  return $_pe_rc
}
`, nil
	default:
		return "", fmt.Errorf("unsupported shell %q (supported: zsh, bash)", sh)
	}
}

// ExportCommand returns an `export PATH=...` line that is safe to paste or
// source: the value is single-quoted, so directory names are data, never code.
func ExportCommand(path string) string {
	return "export PATH=" + platform.ShellQuote(path)
}

// WriteApplyFile writes an `export PATH=...` snippet to OSPAMAN_APPLY_FILE if set.
func WriteApplyFile(entries []audit.PathEntry) error {
	target := os.Getenv("OSPAMAN_APPLY_FILE")
	if target == "" {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if e.ExpandedDir != "" {
			dirs = append(dirs, e.ExpandedDir)
		}
	}
	return os.WriteFile(target, []byte(ExportCommand(strings.Join(dirs, ":"))+"\n"), 0o600)
}
