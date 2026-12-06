package audit

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ggthedev/ospaman/internal/platform"
)

var (
	reExportPath    = regexp.MustCompile(`^\s*(?:export\s+)?PATH\s*=\s*(.+)$`)
	reZshArrayStart = regexp.MustCompile(`^\s*path\s*(\+?=)\s*\((.*)$`)
	reSource        = regexp.MustCompile(`^\s*(?:source|\.)\s+([^\s;#]+)`)
	reEval          = regexp.MustCompile(`eval\s+["']?\$\(([^)]+)\)["']?`)
	reVarRef        = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?`)
)

type staticState struct {
	env     platform.Environment
	visited map[string]bool
	reports []FileReport
}

// ParseStartupFiles statically inspects all discovered startup files and any
// recursively sourced scripts for $PATH mutations.
func ParseStartupFiles(env platform.Environment, files []platform.StartupFile) []FileReport {
	st := &staticState{
		env:     env,
		visited: make(map[string]bool),
	}
	for _, f := range files {
		if !f.Exists {
			st.reports = append(st.reports, FileReport{File: f})
			continue
		}
		st.parseFile(f, "")
	}
	return st.reports
}

func (s *staticState) parseFile(f platform.StartupFile, sourcedBy string) {
	if s.visited[f.Path] {
		return
	}
	s.visited[f.Path] = true

	data, err := os.ReadFile(f.Path)
	if err != nil {
		return
	}

	report := FileReport{
		File:      f,
		SourcedBy: sourcedBy,
	}

	var sourcedPaths []string
	inManaged := false
	isManagedFile := platform.IsManagedScript(s.env, f.Path) || f.Kind == platform.KindManaged

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)

		if strings.Contains(trimmed, "# >>> ospaman managed >>>") || strings.Contains(trimmed, "# >>> patheditor managed >>>") {
			inManaged = true
			continue
		}
		if strings.Contains(trimmed, "# <<< ospaman managed <<<") || strings.Contains(trimmed, "# <<< patheditor managed <<<") {
			inManaged = false
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Strip inline comments outside quotes (simple heuristic).
		stmt := stripInlineComment(trimmed)

		switch f.Kind {
		case platform.KindEtcPaths, platform.KindEtcPathsD:
			dir := s.expandVars(stmt)
			report.Origins = append(report.Origins, Origin{
				File:         f.Path,
				Line:         lineNo,
				EndLine:      lineNo,
				Kind:         OriginEtcPaths,
				Op:           OpAppend,
				RawStatement: raw,
				RawSegment:   stmt,
				ExpandedDir:  dir,
				Editable:     f.Writable,
				RootOnly:     f.RootOnly,
				SegmentCount: 1,
			})
			continue

		case platform.KindEtcEnv:
			if m := reExportPath.FindStringSubmatch(stmt); len(m) == 2 {
				segs := splitPathExpr(unquote(m[1]))
				for _, seg := range segs {
					if isPathVarRef(seg) {
						continue
					}
					report.Origins = append(report.Origins, Origin{
						File:         f.Path,
						Line:         lineNo,
						EndLine:      lineNo,
						Kind:         OriginEtcEnv,
						Op:           OpReplace,
						RawStatement: raw,
						RawSegment:   seg,
						ExpandedDir:  s.expandVars(seg),
						Editable:     f.Writable,
						RootOnly:     f.RootOnly,
						SegmentCount: len(segs),
					})
				}
			}
			continue
		}

		// Check recursive source / .
		if m := reSource.FindStringSubmatch(stmt); len(m) == 2 {
			target := unquote(m[1])
			expandedTarget := s.expandVars(target)
			if !strings.Contains(expandedTarget, "$") && expandedTarget != "" {
				sourcedPaths = append(sourcedPaths, expandedTarget)
			}
		}

		// The generated path.sh holds only helper definitions and _pe_prepend /
		// _pe_remove calls. Read the calls back; everything else is ours, not the user's.
		if isManagedFile {
			if strings.HasPrefix(raw, "_pe_prepend ") || strings.HasPrefix(raw, "_pe_append ") {
				if words, ok := platform.SplitShellWords(raw); ok && len(words) == 2 {
					op := OpPrepend
					if words[0] == "_pe_append" {
						op = OpAppend
					}
					report.Origins = append(report.Origins, Origin{
						File:         f.Path,
						Line:         lineNo,
						EndLine:      lineNo,
						Kind:         OriginManagedBlock,
						Op:           op,
						RawStatement: raw,
						RawSegment:   words[1],
						ExpandedDir:  s.expandVars(words[1]),
						Editable:     true,
						RootOnly:     false,
						SegmentCount: 1,
					})
				}
			}
			continue
		}

		// Check dynamic eval patterns (brew shellenv, pyenv, rbenv, mise, conda)
		if m := reEval.FindStringSubmatch(stmt); len(m) == 2 {
			evalCmd := m[1]
			inferred := inferEvalDirs(s.env, evalCmd)
			for _, d := range inferred {
				report.Origins = append(report.Origins, Origin{
					File:         f.Path,
					Line:         lineNo,
					EndLine:      lineNo,
					Kind:         OriginDynamicEval,
					Op:           OpPrepend,
					RawStatement: raw,
					RawSegment:   d,
					ExpandedDir:  s.expandVars(d),
					Editable:     false,
					RootOnly:     f.RootOnly,
					SegmentCount: len(inferred),
					Note:         "eval: " + shortEvalName(evalCmd),
				})
			}
			continue
		}

		// Check standard PATH=... or export PATH=...
		if a, ok := ParsePathAssignment(stmt); ok {
			s.addPathAssignment(&report, f, a.Value, raw, lineNo, inManaged, true)
			continue
		}
		if m := reExportPath.FindStringSubmatch(stmt); len(m) == 2 {
			// A PATH assignment too complex to rewrite safely: report it, never edit it.
			s.addPathAssignment(&report, f, unquote(strings.TrimSpace(m[1])), raw, lineNo, inManaged, false)
			continue
		}

		// Check zsh path=(...) or path+=(...), including arrays that span several lines.
		if m := reZshArrayStart.FindStringSubmatch(stmt); len(m) == 3 {
			startLine, endLine := lineNo, lineNo
			inner := m[2]
			closed := false
			if idx := strings.LastIndex(inner, ")"); idx >= 0 {
				inner, closed = inner[:idx], true
			}
			parts := []string{inner}
			for !closed && scanner.Scan() {
				lineNo++
				endLine = lineNo
				seg := stripInlineComment(strings.TrimSpace(scanner.Text()))
				if idx := strings.Index(seg, ")"); idx >= 0 {
					seg, closed = seg[:idx], true
				}
				parts = append(parts, seg)
			}
			s.addZshArray(&report, f, m[1], strings.Fields(strings.Join(parts, " ")), raw, startLine, endLine)
		}
	}

	s.reports = append(s.reports, report)

	// Follow sourced files recursively.
	for _, sp := range sourcedPaths {
		info, err := os.Stat(sp)
		if err != nil || info.IsDir() {
			continue
		}
		kind := platform.KindUserRC
		isSys := strings.HasPrefix(sp, "/etc/") || strings.HasPrefix(sp, "/usr/")
		if sp == platform.ManagedScriptPath(s.env) {
			kind = platform.KindManaged
		} else if isSys {
			kind = platform.KindEtcRC
		}
		sub := platform.StartupFile{
			Path:     sp,
			Shell:    f.Shell,
			Order:    f.Order,
			Kind:     kind,
			IsSystem: isSys,
			RootOnly: isSys && s.env.EUid != 0,
			Exists:   true,
			Writable: !isSys && f.Writable,
		}
		s.parseFile(sub, f.Path)
	}
}

// addPathAssignment records one origin per literal directory of a PATH value.
func (s *staticState) addPathAssignment(report *FileReport, f platform.StartupFile, value, raw string, lineNo int, inManaged, simple bool) {
	segs := splitPathExpr(value)
	op := inferOp(segs)
	nonVarCount := countNonVarSegs(segs)
	kind := OriginStaticAssign
	if inManaged {
		kind = OriginManagedBlock
	}
	for _, seg := range segs {
		if isPathVarRef(seg) {
			continue
		}
		report.Origins = append(report.Origins, Origin{
			File:         f.Path,
			Line:         lineNo,
			EndLine:      lineNo,
			Kind:         kind,
			Op:           op,
			RawStatement: raw,
			RawSegment:   seg,
			ExpandedDir:  s.expandVars(seg),
			Editable:     simple && f.Writable && !inManaged,
			RootOnly:     f.RootOnly,
			SegmentCount: nonVarCount,
		})
	}
}

// addZshArray records the directories of a zsh path=( ... ) array. Only
// single-line arrays are editable; multi-line ones are reported read-only.
func (s *staticState) addZshArray(report *FileReport, f platform.StartupFile, assignOp string, tokens []string, raw string, startLine, endLine int) {
	op := OpReplace
	if assignOp == "+=" {
		op = OpAppend
	} else if len(tokens) > 0 && isZshPathVar(tokens[len(tokens)-1]) {
		op = OpPrepend
	}
	nonVarCount := 0
	for _, tok := range tokens {
		if !isZshPathVar(tok) {
			nonVarCount++
		}
	}
	for _, tok := range tokens {
		tok = unquote(tok)
		if isZshPathVar(tok) || tok == "" {
			continue
		}
		report.Origins = append(report.Origins, Origin{
			File:         f.Path,
			Line:         startLine,
			EndLine:      endLine,
			Kind:         OriginZshArray,
			Op:           op,
			RawStatement: raw,
			RawSegment:   tok,
			ExpandedDir:  s.expandVars(tok),
			Editable:     f.Writable && startLine == endLine,
			RootOnly:     f.RootOnly,
			SegmentCount: nonVarCount,
		})
	}
}

func (s *staticState) expandVars(p string) string {
	p = platform.ExpandHome(p, s.env.HomeDir)
	return reVarRef.ReplaceAllStringFunc(p, func(match string) string {
		sub := reVarRef.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		name := sub[1]
		if name == "HOME" {
			return s.env.HomeDir
		}
		if val, ok := os.LookupEnv(name); ok && val != "" {
			return val
		}
		switch name {
		case "CARGO_HOME":
			return filepath.Join(s.env.HomeDir, ".cargo")
		case "GOPATH":
			return filepath.Join(s.env.HomeDir, "go")
		case "PYENV_ROOT":
			return filepath.Join(s.env.HomeDir, ".pyenv")
		case "XDG_DATA_HOME":
			return filepath.Join(s.env.HomeDir, ".local", "share")
		}
		return match
	})
}

func inferEvalDirs(env platform.Environment, evalCmd string) []string {
	lower := strings.ToLower(evalCmd)
	switch {
	case strings.Contains(lower, "brew shellenv"):
		if strings.Contains(evalCmd, "/opt/homebrew") || env.OS == "darwin" {
			return []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin"}
		}
		return []string{"/home/linuxbrew/.linuxbrew/bin", "/home/linuxbrew/.linuxbrew/sbin"}
	case strings.Contains(lower, "pyenv init"):
		return []string{"$HOME/.pyenv/shims"}
	case strings.Contains(lower, "rbenv init"):
		return []string{"$HOME/.rbenv/shims"}
	case strings.Contains(lower, "mise activate"):
		return []string{"$HOME/.local/share/mise/shims"}
	case strings.Contains(lower, "conda"):
		return []string{"$HOME/miniconda3/bin", "$HOME/anaconda3/bin", "/opt/anaconda3/bin"}
	}
	return nil
}

func shortEvalName(cmd string) string {
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return "eval"
	}
	return filepath.Base(fields[0])
}

func stripInlineComment(s string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return s
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func splitPathExpr(rhs string) []string {
	parts := strings.Split(rhs, ":")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = unquote(strings.TrimSpace(p))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isPathVarRef(seg string) bool {
	return seg == "$PATH" || seg == "${PATH}"
}

func isZshPathVar(tok string) bool {
	return tok == "$path" || tok == "${path[@]}" || tok == `"$path"`
}

func inferOp(segs []string) PathOp {
	if len(segs) == 0 {
		return OpReplace
	}
	if isPathVarRef(segs[len(segs)-1]) {
		return OpPrepend
	}
	if isPathVarRef(segs[0]) {
		return OpAppend
	}
	return OpReplace
}

func countNonVarSegs(segs []string) int {
	n := 0
	for _, s := range segs {
		if !isPathVarRef(s) {
			n++
		}
	}
	return n
}
