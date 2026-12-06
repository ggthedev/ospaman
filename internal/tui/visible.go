package tui

import "strings"

// The filter hides rows. Every cursor and every key action works on the rows
// that are visible, so a user can never act on an entry they cannot see.

func (m Model) filterText() string {
	return strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
}

func (m Model) filterActive() bool { return m.filterText() != "" }

func (m Model) visiblePath() []int {
	f := m.filterText()
	var out []int
	for i, e := range m.entries {
		if f == "" || strings.Contains(strings.ToLower(e.RawDir), f) || strings.Contains(strings.ToLower(e.ExpandedDir), f) {
			out = append(out, i)
		}
	}
	return out
}

func (m Model) visibleFiles() []int {
	f := m.filterText()
	var out []int
	for i, fr := range m.report.Files {
		if f == "" || strings.Contains(strings.ToLower(fr.File.Path), f) {
			out = append(out, i)
		}
	}
	return out
}

func (m Model) visibleCollisions() []int {
	f := m.filterText()
	var out []int
	for i, c := range m.report.Collisions {
		if f == "" || strings.Contains(strings.ToLower(c.CommandName), f) {
			out = append(out, i)
		}
	}
	return out
}

// rankOf returns the position of cursor within vis, or of the first visible row
// after it (the last row if there is none).
func rankOf(vis []int, cursor int) int {
	for r, idx := range vis {
		if idx >= cursor {
			return r
		}
	}
	return len(vis) - 1
}

// stepVisible moves the cursor by delta visible rows.
func stepVisible(vis []int, cursor, delta int) int {
	if len(vis) == 0 {
		return cursor
	}
	r := min(max(rankOf(vis, cursor)+delta, 0), len(vis)-1)
	return vis[r]
}

// snapVisible moves a cursor that sits on a hidden row to the nearest visible one.
func snapVisible(vis []int, cursor int) int {
	if len(vis) == 0 {
		return cursor
	}
	return vis[rankOf(vis, cursor)]
}

// window returns the visible rows to draw so that the cursor row is on screen.
func window(vis []int, cursor, rows int) []int {
	if rows < 1 || len(vis) == 0 {
		return nil
	}
	start := 0
	if r := rankOf(vis, cursor); r >= rows {
		start = r - rows + 1
	}
	return vis[start:min(len(vis), start+rows)]
}

// snapCursors keeps every cursor on a visible row after the filter changes.
func (m *Model) snapCursors() {
	m.pathCursor = snapVisible(m.visiblePath(), m.pathCursor)
	if next := snapVisible(m.visibleFiles(), m.fileCursor); next != m.fileCursor {
		m.fileCursor = next
		m.stmtCursor = 0
	}
	m.auditCursor = snapVisible(m.visibleCollisions(), m.auditCursor)
}
