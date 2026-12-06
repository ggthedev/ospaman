package sync

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ggthedev/ospaman/internal/audit"
)

const disabledMarker = "# [ospaman disabled] "

var reZshArrayLine = regexp.MustCompile(`^(\s*path\s*\+?=\s*\()([^)]*)(\).*)$`)

// lineRequest asks for some directories to be removed from one recorded statement.
type lineRequest struct {
	raw  string // the statement exactly as the audit saw it
	kind audit.OriginKind
	segs map[string]bool // raw segments to remove
}

// disableLine neutralises a whole statement. A statement indented inside a
// block is replaced by the no-op `:` so the block never becomes empty (an if
// body holding only a comment is a syntax error in bash).
func disableLine(line string, hard bool) (out string, deleted bool) {
	line = strings.TrimRight(line, " \t\r")
	body := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(body)]
	if indent == "" {
		if hard {
			return "", true
		}
		return disabledMarker + body, false
	}
	if hard {
		return indent + ":", false
	}
	return indent + ": " + disabledMarker + body, false
}

// enableLine reverses disableLine for statements it commented out.
func enableLine(line string) (string, bool) {
	body := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(body)]
	if rest, ok := strings.CutPrefix(body, ": "+disabledMarker); ok {
		return indent + rest, true
	}
	if rest, ok := strings.CutPrefix(body, disabledMarker); ok {
		return indent + rest, true
	}
	if rest, ok := strings.CutPrefix(body, ": "+legacyDisabledPrefx); ok {
		return indent + rest, true
	}
	if rest, ok := strings.CutPrefix(body, legacyDisabledPrefx); ok {
		return indent + rest, true
	}
	return line, false
}

// rewriteStatement removes the requested segments from one PATH statement in a
// single pass, comparing whole segments only. ok is false when the statement is
// not a shape that can be edited with certainty.
func rewriteStatement(line string, kind audit.OriginKind, remove map[string]bool, hard bool) (out string, deleted, ok bool) {
	if kind == audit.OriginEtcPaths {
		if remove[strings.TrimSpace(line)] {
			out, deleted = disableLine(line, hard)
			return out, deleted, true
		}
		return line, false, false
	}

	if kind == audit.OriginZshArray {
		m := reZshArrayLine.FindStringSubmatch(line)
		if m == nil {
			return line, false, false
		}
		var kept []string
		literal, removed := 0, false
		for _, tok := range strings.Fields(m[2]) {
			if remove[unquoteWord(tok)] {
				removed = true
				continue
			}
			kept = append(kept, tok)
			if !isZshArrayVar(tok) {
				literal++
			}
		}
		if !removed {
			return line, false, false
		}
		if literal == 0 {
			if tail := strings.TrimSpace(m[3][1:]); tail == "" || strings.HasPrefix(tail, "#") {
				out, deleted = disableLine(line, hard)
				return out, deleted, true
			}
			kept = []string{"$path"}
		}
		return m[1] + strings.Join(kept, " ") + m[3], false, true
	}

	a, parsed := audit.ParsePathAssignment(line)
	if !parsed {
		return line, false, false
	}
	var kept []string
	literal, removed := 0, false
	for _, part := range strings.Split(a.Value, ":") {
		if remove[unquoteWord(strings.TrimSpace(part))] {
			removed = true
			continue
		}
		kept = append(kept, part)
		if part != "" && part != "$PATH" && part != "${PATH}" {
			literal++
		}
	}
	if !removed {
		return line, false, false
	}
	if literal == 0 {
		tail := strings.TrimSpace(strings.TrimLeft(a.Suffix, `"'`))
		if tail == "" || strings.HasPrefix(tail, "#") {
			out, deleted = disableLine(line, hard)
			return out, deleted, true
		}
		// Other commands share the line: keep them, never assign an empty PATH.
		return a.With("$PATH"), false, true
	}
	return a.With(strings.Join(kept, ":")), false, true
}

func unquoteWord(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func isZshArrayVar(tok string) bool {
	return tok == "$path" || tok == "${path[@]}" || tok == `"$path"`
}

// applyLineRequests rewrites content according to reqs (keyed by 1-based line).
// Every request is verified against the current text first: a line that no
// longer matches what the audit saw is relocated only if its text occurs
// exactly once, otherwise it is reported in failed and left alone.
func applyLineRequests(content string, reqs map[int]*lineRequest, hard bool) (after string, failed []int) {
	lines := strings.Split(content, "\n")
	replaced := make(map[int]string)
	deleted := make(map[int]bool)
	used := make(map[int]bool)

	lineNos := make([]int, 0, len(reqs))
	for n := range reqs {
		lineNos = append(lineNos, n)
	}
	sort.Ints(lineNos)

	for _, n := range lineNos {
		req := reqs[n]
		idx := n - 1
		if idx < 0 || idx >= len(lines) || strings.TrimRight(lines[idx], "\r") != req.raw {
			idx = uniqueLine(lines, req.raw)
		}
		if idx < 0 || used[idx] {
			failed = append(failed, n)
			continue
		}
		out, del, ok := rewriteStatement(strings.TrimRight(lines[idx], "\r"), req.kind, req.segs, hard)
		if !ok {
			failed = append(failed, n)
			continue
		}
		used[idx] = true
		if del {
			deleted[idx] = true
		} else {
			replaced[idx] = out
		}
	}

	result := make([]string, 0, len(lines))
	for i, l := range lines {
		if deleted[i] {
			continue
		}
		if r, ok := replaced[i]; ok {
			l = r
		}
		result = append(result, l)
	}
	return strings.Join(result, "\n"), failed
}

func uniqueLine(lines []string, want string) int {
	found := -1
	for i, l := range lines {
		if strings.TrimRight(l, "\r") == want {
			if found >= 0 {
				return -1
			}
			found = i
		}
	}
	return found
}

// breaksSyntax reports whether after fails a shell syntax check that before
// passed. Files that were already invalid, or shells that are not installed,
// never block an edit.
func breaksSyntax(path, before, after string) bool {
	shell := "bash"
	base := strings.ToLower(filepath.Base(path))
	if strings.Contains(base, "zsh") || strings.HasPrefix(base, ".z") {
		shell = "zsh"
	}
	bin, err := exec.LookPath(shell)
	if err != nil {
		return false
	}
	return syntaxValid(bin, shell, before) && !syntaxValid(bin, shell, after)
}

func syntaxValid(bin, shell, content string) bool {
	tmp, err := os.CreateTemp("", "ospaman-syntax-*")
	if err != nil {
		return true
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.WriteString(content)
	_ = tmp.Close()
	if werr != nil {
		return true
	}
	args := []string{"-n", tmp.Name()}
	if shell == "zsh" {
		args = []string{"-f", "-n", tmp.Name()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	return cmd.Run() == nil
}
