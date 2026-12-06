package audit

import "strings"

// PathAssignment is a `[export] PATH=value` statement located inside one line.
// Prefix + Value + Suffix always reproduces the original line, so a caller can
// replace Value without disturbing quotes, indentation, trailing commands or
// comments.
type PathAssignment struct {
	Prefix string // indentation, `export PATH=` and the opening quote if any
	Value  string // the raw value between the quotes
	Suffix string // the closing quote and whatever follows on the line
}

// With returns the line with its value replaced.
func (a PathAssignment) With(value string) string {
	return a.Prefix + value + a.Suffix
}

// ParsePathAssignment locates a simple PATH assignment. It reports ok=false for
// anything it cannot rewrite with certainty (command substitution, mixed
// quoting, escapes, unterminated quotes), so callers can leave those lines alone.
func ParsePathAssignment(line string) (PathAssignment, bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if strings.HasPrefix(line[i:], "export") && i+6 < len(line) && (line[i+6] == ' ' || line[i+6] == '\t') {
		i += 6
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	if !strings.HasPrefix(line[i:], "PATH=") {
		return PathAssignment{}, false
	}
	i += len("PATH=")
	if i >= len(line) {
		return PathAssignment{}, false
	}

	var start, end int
	switch q := line[i]; q {
	case '"', '\'':
		start = i + 1
		end = strings.IndexByte(line[start:], q)
		if end < 0 {
			return PathAssignment{}, false
		}
		end += start
		i = end + 1
	default:
		start = i
		for i < len(line) && !strings.ContainsRune(" \t;&|<>()", rune(line[i])) {
			i++
		}
		end = i
	}
	value := line[start:end]
	if value == "" || strings.ContainsAny(value, "`\\\"'") || strings.Contains(value, "$(") {
		return PathAssignment{}, false
	}
	if i < len(line) && !strings.ContainsRune(" \t;&|", rune(line[i])) {
		return PathAssignment{}, false // value continues with other quoting, e.g. "a"$PATH
	}
	return PathAssignment{Prefix: line[:start], Value: value, Suffix: line[end:]}, true
}
