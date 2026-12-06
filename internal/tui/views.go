package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/sync"
	"github.com/ggthedev/ospaman/internal/version"
)

// View renders the active TUI screen or modal.
func (m Model) View() string {
	var b strings.Builder

	// Top header + tabs
	title := styleHeader.Render(fmt.Sprintf(" ospaman v%s ", version.Version))
	meta := styleMuted.Render(fmt.Sprintf(" %s/%s | trace:%s ", m.env.OS, m.env.ActiveShell, m.report.TraceStatus))
	if m.dirty {
		meta += styleBadgeWarn.Render(" [UNSAVED] ")
	}
	b.WriteString(title + meta + "\n")

	tabs := []struct {
		id    tabID
		label string
	}{
		{tabPath, "1:PATH Order"},
		{tabFiles, "2:Files & Sync"},
		{tabAudit, "3:Audit & Collisions"},
		{tabSettings, "4:Sync Config & Backups"},
	}
	var tabRow []string
	for _, t := range tabs {
		if m.activeTab == t.id {
			tabRow = append(tabRow, styleTabActive.Render(t.label))
		} else {
			tabRow = append(tabRow, styleTabInactive.Render(t.label))
		}
	}
	b.WriteString(strings.Join(tabRow, " ") + "\n")

	if m.filtering || m.filterInput.Value() != "" {
		b.WriteString(" Filter: " + m.filterInput.View() + "\n")
	}

	// Modal overlay takes priority.
	if m.modal != modalNone {
		b.WriteString(m.renderModal() + "\n")
	} else {
		switch m.activeTab {
		case tabPath:
			b.WriteString(m.viewPathTab())
		case tabFiles:
			b.WriteString(m.viewFilesTab())
		case tabAudit:
			b.WriteString(m.viewAuditTab())
		case tabSettings:
			b.WriteString(m.viewSettingsTab())
		}
	}

	if m.statusMsg != "" {
		b.WriteString("\n" + styleBadgeOK.Render(" > "+m.statusMsg))
	}
	b.WriteString("\n" + styleFooter.Render("↑/↓/j/k:move  PgUp/PgDn:page  Tab/Shift+Tab/←/→:tabs  K/J:reorder  a:add  d:remove  w:apply  ?:help  q:quit"))
	return b.String()
}

func (m Model) viewPathTab() string {
	maxRows := m.height - 10
	if maxRows < 8 {
		maxRows = 8
	}

	var left strings.Builder
	// Two leading spaces, like every row below (which has the cursor marker there).
	left.WriteString(fmt.Sprintf("  %-3s %-8s %-38s %-24s\n", "#", "STATUS", "DIRECTORY", "ORIGIN"))
	left.WriteString(strings.Repeat("─", 78) + "\n")

	for _, i := range window(m.visiblePath(), m.pathCursor, maxRows) {
		e := m.entries[i]
		badge := renderStatusBadge(e.Status)
		origin := originSummary(e)
		row := fmt.Sprintf("%2d  %s %-38s %-24s", i+1, padVisible(badge, 8), truncate(e.RawDir, 38), truncate(origin, 24))
		if i == m.pathCursor {
			row = styleSelectedRow.Render("▶ " + row)
		} else {
			row = "  " + row
		}
		left.WriteString(row + "\n")
	}

	// Inspector pane for selected entry
	var right strings.Builder
	right.WriteString("Inspector\n" + strings.Repeat("─", 36) + "\n")
	if m.pathCursor >= 0 && m.pathCursor < len(m.entries) {
		e := m.entries[m.pathCursor]
		right.WriteString(fmt.Sprintf("Raw:      %s\n", e.RawDir))
		right.WriteString(fmt.Sprintf("Expanded: %s\n", e.ExpandedDir))
		right.WriteString(fmt.Sprintf("Status:   %s (bins: %d)\n", e.Status, e.ExecCount))
		if e.SymlinkTarget != "" {
			right.WriteString(fmt.Sprintf("Symlink:  -> %s\n", e.SymlinkTarget))
		}
		right.WriteString("\nOrigins:\n")
		if len(e.Origins) == 0 {
			right.WriteString("  (inherited / unknown)\n")
		}
		for _, o := range e.Origins {
			loc := o.File
			if loc != "" {
				loc = fmt.Sprintf("%s:%d", filepath.Base(loc), o.Line)
			} else {
				loc = string(o.Kind)
			}
			right.WriteString(fmt.Sprintf("  • %s [%s/%s]\n", loc, o.Kind, o.Op))
			if o.RawStatement != "" {
				right.WriteString("    " + truncate(strings.TrimSpace(o.RawStatement), 34) + "\n")
			}
		}
	}

	if m.width >= 115 {
		return lipgloss.JoinHorizontal(lipgloss.Top,
			stylePanel.Width(82).Render(left.String()),
			stylePanel.Width(40).Render(right.String()),
		)
	}
	return stylePanel.Render(left.String() + "\n" + right.String())
}

func (m Model) viewFilesTab() string {
	var left strings.Builder
	left.WriteString("Startup & Sourced Files\n" + strings.Repeat("─", 40) + "\n")
	for _, i := range window(m.visibleFiles(), m.fileCursor, max(5, m.height-12)) {
		fr := m.report.Files[i]
		tag := "USER"
		if fr.File.RootOnly {
			tag = "ROOT"
		} else if !fr.File.Exists {
			tag = "MISS"
		}
		line := fmt.Sprintf("[%s] %-28s (%d)", tag, truncate(fr.File.Path, 28), len(fr.Origins))
		if i == m.fileCursor {
			left.WriteString(styleSelectedRow.Render("▶ "+line) + "\n")
		} else {
			left.WriteString("  " + line + "\n")
		}
	}

	var right strings.Builder
	right.WriteString(fmt.Sprintf("Statements (Sibling sync: %v)\n", m.syncSiblingShells))
	right.WriteString(strings.Repeat("─", 50) + "\n")
	if m.fileCursor >= 0 && m.fileCursor < len(m.report.Files) {
		fr := m.report.Files[m.fileCursor]
		if len(fr.Origins) == 0 {
			right.WriteString("  (no PATH statements detected in this file)\n")
		}
		for i, o := range fr.Origins {
			stmt := fmt.Sprintf("L%-4d %s", o.Line, truncate(strings.TrimSpace(o.RawStatement), 44))
			if i == m.stmtCursor {
				right.WriteString(styleSelectedRow.Render("▶ "+stmt) + "\n")
			} else {
				right.WriteString("  " + stmt + "\n")
			}
		}
	}
	right.WriteString("\nKeys: j/k:file  n/p:stmt  c:comment  x:delete  e:replace  a:add line  s:sibling sync")
	return lipgloss.JoinHorizontal(lipgloss.Top,
		stylePanel.Width(44).Render(left.String()),
		stylePanel.Width(58).Render(right.String()),
	)
}

func (m Model) viewAuditTab() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Shadowed Commands (%d total) | Warnings: %d\n", len(m.report.Collisions), len(m.report.Warnings)))
	for _, w := range m.report.Warnings {
		b.WriteString(styleBadgeWarn.Render("  ! "+w) + "\n")
	}
	b.WriteString(strings.Repeat("─", 80) + "\n")

	rows := max(5, m.height-12-len(m.report.Warnings))
	for _, i := range window(m.visibleCollisions(), m.auditCursor, rows) {
		c := m.report.Collisions[i]
		line := fmt.Sprintf("%-18s winner: %-26s shadowed: %s",
			c.CommandName, truncate(c.WinnerDir, 26), strings.Join(c.ShadowedDirs, ", "))
		if i == m.auditCursor {
			b.WriteString(styleSelectedRow.Render("▶ "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	return stylePanel.Render(b.String())
}

func (m Model) viewSettingsTab() string {
	var b strings.Builder
	b.WriteString("Cross-Shell Sync Targets (Space/Enter to toggle)\n")
	b.WriteString(strings.Repeat("─", 60) + "\n")
	for i, t := range m.targets {
		chk := "[ ]"
		if t.Enabled {
			chk = "[x]"
		}
		line := fmt.Sprintf("%s %-40s (%s)", chk, t.File.Path, t.File.Shell)
		if i == m.settingsCursor {
			b.WriteString(styleSelectedRow.Render("▶ "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	delChk := "[ ]"
	if m.hardDelete {
		delChk = "[x]"
	}
	delLine := fmt.Sprintf("%s Hard-delete removed single-line statements (default: comment out)", delChk)
	if m.settingsCursor == len(m.targets) {
		b.WriteString(styleSelectedRow.Render("▶ "+delLine) + "\n")
	} else {
		b.WriteString("  " + delLine + "\n")
	}

	sibChk := "[ ]"
	if m.syncSiblingShells {
		sibChk = "[x]"
	}
	sibLine := fmt.Sprintf("%s Sync File Mode additions across sibling shells", sibChk)
	if m.settingsCursor == len(m.targets)+1 {
		b.WriteString(styleSelectedRow.Render("▶ "+sibLine) + "\n")
	} else {
		b.WriteString("  " + sibLine + "\n")
	}

	b.WriteString("\nBackups (K/J select, r restore)\n")
	b.WriteString(strings.Repeat("─", 60) + "\n")
	if len(m.backups) == 0 {
		b.WriteString("  (no backups yet)\n")
	}
	for i, bak := range m.backups {
		line := fmt.Sprintf("%s  (%d file(s))", bak.ID, len(bak.Files))
		if i == m.backupCursor {
			b.WriteString(styleSelectedRow.Render("▶ "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	return stylePanel.Render(b.String())
}

func (m Model) renderModal() string {
	switch m.modal {
	case modalAdd:
		placements := []string{"Prepend (Top)", "Append (Bottom)", "Before Selected"}
		return styleModal.Render(
			"Add Directory to $PATH\n\n" +
				m.addInput.View() + "\n\n" +
				fmt.Sprintf("Placement (Ctrl+P to cycle): %s\n", styleBadgeOK.Render(placements[m.addPlacement])) +
				styleMuted.Render("Tab: autocomplete  Enter: confirm  Esc: cancel"),
		)
	case modalDiff:
		var diffs strings.Builder
		if m.pendingPlan != nil {
			for _, w := range m.pendingPlan.Warnings {
				diffs.WriteString(styleBadgeErr.Render("! "+w) + "\n")
			}
			for _, e := range m.pendingPlan.Edits {
				title := "=== " + e.Path
				if e.Target != "" {
					title += " -> " + e.Target
				}
				diffs.WriteString(styleBadgeWarn.Render(title+" ("+e.Reason+") ===") + "\n")
				diffs.WriteString(e.UnifiedDiff + "\n")
			}
		}
		lines := strings.Split(diffs.String(), "\n")
		start := m.diffScroll
		if start >= len(lines) {
			start = max(0, len(lines)-1)
		}
		end := min(len(lines), start+18)
		body := strings.Join(lines[start:end], "\n")
		return styleModal.Render(
			"Unified Diff Preview\n\n" + body + "\n\n" +
				styleBadgeOK.Render("[Enter/y] Apply & Backup") + "   " + styleMuted.Render("[j/k] Scroll  [Esc/n] Cancel"),
		)
	case modalLine:
		title := map[sync.LineAction]string{
			sync.ActionReplace: "Replace statement at line " + fmt.Sprint(m.lineNo),
			sync.ActionAddLine: "Add a PATH statement to the end of the file",
		}[m.lineAction]
		return styleModal.Render(
			title + "\n" + styleMuted.Render(m.lineFile) + "\n\n" +
				m.lineInput.View() + "\n\n" +
				styleMuted.Render("Enter: preview diff  Esc: cancel"),
		)
	case modalRestore:
		var files strings.Builder
		for _, b := range m.backups {
			if b.ID == m.restoreID {
				for _, f := range b.Files {
					files.WriteString("  " + f.OriginalPath + "\n")
				}
			}
		}
		return styleModal.Render(
			styleBadgeWarn.Render("Restore backup "+m.restoreID+"?") + "\n\n" +
				"These files will be overwritten:\n" + files.String() + "\n" +
				"Their current contents are saved as a new backup first.\n\n" +
				styleBadgeOK.Render("[Enter/y] Restore") + "   " + styleMuted.Render("[Esc/n] Cancel"),
		)
	case modalSudo:
		return styleModal.Render(
			styleBadgeErr.Render("System File is [READ-ONLY / ROOT]") + "\n\n" +
				"Run manually with sudo if you want to edit this /etc file:\n  " +
				m.sudoCmd + "\n\n" +
				styleMuted.Render("Press Esc or Enter to close"),
		)
	case modalHelp:
		return styleModal.Render(
			"ospaman Keybindings\n\n" +
				"  1-4 / Tab / →     Next view (PATH, Files, Audit, Settings)\n" +
				"  Shift+Tab / ←     Previous view\n" +
				"  j/k / ↑/↓         Move cursor\n" +
				"  PgUp/PgDn         Page up / down\n" +
				"  Home/End          Jump to top / bottom (PATH Order)\n" +
				"  K/J / Shift+↑/↓   Move selected PATH entry Up / Down\n" +
				"  a                 Add directory to $PATH\n" +
				"  d                 Remove/disable entry\n" +
				"  p                 Promote [runtime] entry to persisted\n" +
				"  D / x             Deduplicate / Prune missing dirs\n" +
				"  w                 Preview unified diff & apply\n" +
				"  /                 Filter list (Esc clears it)\n" +
				"  Files tab         c comment/uncomment  x delete  e replace  a add line  s sibling sync\n" +
				"  Settings tab      J/K choose backup, r restore (asks first)\n" +
				"  q                 Quit\n",
		)
	}
	return ""
}

func renderStatusBadge(s audit.EntryStatus) string {
	switch s {
	case audit.StatusOK:
		return styleBadgeOK.Render("OK")
	case audit.StatusDuplicate:
		return styleBadgeWarn.Render("DUP")
	case audit.StatusRuntimeOnly:
		return styleBadgeRuntime.Render("RUNTIME")
	case audit.StatusMissing, audit.StatusNotDir, audit.StatusNoPerm:
		return styleBadgeErr.Render(string(s))
	default:
		return string(s)
	}
}

func originSummary(e audit.PathEntry) string {
	if len(e.Origins) == 0 {
		return "inherited"
	}
	o := e.Origins[0]
	if o.Kind == audit.OriginRuntime {
		return "[runtime]"
	}
	if o.File == "" {
		return string(o.Kind)
	}
	tag := fmt.Sprintf("%s:%d", filepath.Base(o.File), o.Line)
	if o.RootOnly {
		tag += " [ROOT]"
	}
	return tag
}

// padVisible pads s with spaces to width w, counting only what is visible. fmt's %-8s would count the
// invisible color escape codes of a styled string and leave the columns after it misaligned.
func padVisible(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
