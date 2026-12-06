package sync

import (
	"path/filepath"
	"strings"

	"github.com/ggthedev/ospaman/internal/platform"
)

// Markers and line prefix written by builds from before the rename. They are still recognised so the
// first apply converts an old block in place instead of adding a second one.
const (
	legacyManagedBegin  = "# >>> patheditor managed >>>"
	legacyManagedEnd    = "# <<< patheditor managed <<<"
	legacyDisabledPrefx = "# [patheditor disabled] "
)

// blockSpan returns the byte range [start, end) of the first block delimited by begin and end.
func blockSpan(content, begin, end string) (int, int, bool) {
	start := strings.Index(content, begin)
	if start < 0 {
		return 0, 0, false
	}
	rel := strings.Index(content[start:], end)
	if rel < 0 {
		return 0, 0, false
	}
	return start, start + rel + len(end), true
}

// ensureManagedBlock returns content with exactly one current managed block. A block written by an
// older build is converted in place; if both exist the old one is dropped.
func ensureManagedBlock(content string) string {
	block := managedBegin + "\n" +
		`[ -f "$HOME/.config/ospaman/path.sh" ] && . "$HOME/.config/ospaman/path.sh"` + "\n" +
		managedEnd

	_, _, haveCurrent := blockSpan(content, managedBegin, managedEnd)
	for {
		start, end, ok := blockSpan(content, legacyManagedBegin, legacyManagedEnd)
		if !ok {
			break
		}
		if haveCurrent {
			if end < len(content) && content[end] == '\n' {
				end++ // drop the legacy block together with its line break
			}
			content = content[:start] + content[end:]
			continue
		}
		content = content[:start] + block + content[end:]
		haveCurrent = true
	}

	if start, end, ok := blockSpan(content, managedBegin, managedEnd); ok {
		return content[:start] + block + content[end:]
	}
	if content == "" {
		return block + "\n"
	}
	return strings.TrimRight(content, "\n") + "\n\n" + block + "\n"
}

// renderManagedScript renders ~/.config/ospaman/path.sh. It must behave the
// same under sh, bash and zsh: no reliance on IFS word splitting, and every
// directory is quoted so it is data, never code.
//
// It runs in every new interactive or login shell, so it is written to be cheap:
// _pe_remove and _pe_prepend only record directory names, and a single pass over
// $PATH then drops every recorded directory (comparing without trailing slashes)
// and puts the prepended ones in front. The cost does not grow with the number of
// directories times the length of $PATH.
func renderManagedScript(orderedDirs, removedDirs []string) string {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env sh\n")
	b.WriteString("# Managed by ospaman — do not edit manually unless you know what you're doing.\n\n")
	b.WriteString(`# Strip trailing slashes ("/a/b/" is "/a/b"); a bare "/" is kept. Result in _pe_t.
_pe_norm() {
  _pe_t=$1
  while [ "${_pe_t%/}" != "$_pe_t" ] && [ -n "${_pe_t%/}" ]; do _pe_t=${_pe_t%/}; done
}

# Record a directory to drop from $PATH.
_pe_remove() {
  _pe_norm "$1"
  _pe_drop="$_pe_drop$_pe_t:"
}

# Record a directory to put at the front (calls arrive last-first, so the first one ends up first).
_pe_prepend() {
  _pe_norm "$1"
  _pe_drop="$_pe_drop$_pe_t:"
  _pe_front="$1${_pe_front:+:$_pe_front}"
}

_pe_drop=":"
_pe_front=""

`)

	for _, r := range removedDirs {
		b.WriteString("_pe_remove " + platform.ShellQuoteDir(r) + "\n")
	}
	if len(removedDirs) > 0 && len(orderedDirs) > 0 {
		b.WriteString("\n")
	}
	// Prepend in reverse order so index 0 ends up first in $PATH, preserving any unknown runtime entries after.
	for i := len(orderedDirs) - 1; i >= 0; i-- {
		b.WriteString("_pe_prepend " + platform.ShellQuoteDir(orderedDirs[i]) + "\n")
	}

	b.WriteString(`
# One pass over $PATH: keep what was not recorded, then put the prepended directories in front.
_pe_new=""
_pe_rest="$PATH:"
while [ -n "$_pe_rest" ]; do
  _pe_d=${_pe_rest%%:*}
  _pe_rest=${_pe_rest#*:}
  if [ -n "$_pe_d" ]; then
    _pe_norm "$_pe_d"
    case "$_pe_drop" in
      *":$_pe_t:"*) ;;
      *) _pe_new="${_pe_new:+$_pe_new:}$_pe_d" ;;
    esac
  fi
done
PATH="$_pe_front${_pe_front:+${_pe_new:+:}}$_pe_new"

export PATH
unset -f _pe_norm _pe_remove _pe_prepend 2>/dev/null || true
unset _pe_new _pe_rest _pe_d _pe_t _pe_front _pe_drop
`)
	return b.String()
}

// mergeRemovals keeps removals recorded by an earlier apply, adds the new ones
// and drops any directory the user has put back in the desired PATH.
func mergeRemovals(env platform.Environment, previous, added []string, desired map[string]bool) []string {
	seen := make(map[string]bool)
	var out []string
	for _, r := range append(append([]string{}, previous...), added...) {
		key := filepath.Clean(platform.ExpandHome(r, env.HomeDir))
		if seen[key] || desired[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

// parseManagedRemovals reads back the directories a previous path.sh removes.
// It understands both the quoted form written today and the older
// `_pe_remove "dir"` form, and ignores the helper function bodies.
func parseManagedRemovals(content string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "_pe_remove ") { // column 0 only: helper bodies are indented
			continue
		}
		words, ok := platform.SplitShellWords(line)
		if !ok || len(words) != 2 || strings.HasPrefix(words[1], "$1") {
			continue
		}
		out = append(out, words[1])
	}
	return out
}
