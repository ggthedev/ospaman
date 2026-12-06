package platform

import "strings"

// ShellQuote returns s as a single POSIX shell word that expands to exactly s.
// Nothing inside the result is subject to expansion, so directory names that
// contain $(...), backticks, quotes or spaces stay data.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ShellQuoteDir quotes a directory for writing into a shell file. A leading
// $HOME is kept expandable (so the file stays portable between machines) and
// the rest of the path is single-quoted.
func ShellQuoteDir(p string) string {
	if p == "$HOME" {
		return `"$HOME"`
	}
	if rest, ok := strings.CutPrefix(p, "$HOME/"); ok {
		return `"$HOME"` + ShellQuote("/"+rest)
	}
	return ShellQuote(p)
}

// SplitShellWords splits one shell line into words, removing quotes the way a
// POSIX shell would, except that variable references inside double quotes and
// unquoted text are left as written (so "$HOME/x" yields $HOME/x). A word that
// starts with an unquoted # ends the line. ok is false for unterminated quotes.
func SplitShellWords(line string) (words []string, ok bool) {
	var cur strings.Builder
	inWord := false
	flush := func() {
		if inWord {
			words = append(words, cur.String())
			cur.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flush()
		case c == '#' && !inWord:
			return words, true
		case c == '\'':
			end := strings.IndexByte(line[i+1:], '\'')
			if end < 0 {
				return nil, false
			}
			cur.WriteString(line[i+1 : i+1+end])
			i += end + 1
			inWord = true
		case c == '"':
			inWord = true
			closed := false
			for i++; i < len(line); i++ {
				d := line[i]
				if d == '"' {
					closed = true
					break
				}
				if d == '\\' && i+1 < len(line) && strings.IndexByte("\"\\$`", line[i+1]) >= 0 {
					i++
					d = line[i]
				}
				cur.WriteByte(d)
			}
			if !closed {
				return nil, false
			}
		case c == '\\':
			if i+1 >= len(line) {
				return nil, false
			}
			i++
			cur.WriteByte(line[i])
			inWord = true
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	flush()
	return words, true
}
