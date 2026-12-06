package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

func TestTUIReorderDedupAndTabSwitch(t *testing.T) {
	home := t.TempDir()
	env := platform.Environment{
		OS:          "darwin",
		HomeDir:     home,
		ActiveShell: "zsh",
		EUid:        1000,
	}
	report := audit.AuditReport{
		OS:          "darwin",
		ActiveShell: "zsh",
		TraceStatus: audit.TraceSkipped,
		Entries: []audit.PathEntry{
			{Index: 1, RawDir: "/usr/local/bin", ExpandedDir: "/usr/local/bin", Status: audit.StatusOK},
			{Index: 2, RawDir: "/usr/bin", ExpandedDir: "/usr/bin", Status: audit.StatusOK},
			{Index: 3, RawDir: "/usr/local/bin", ExpandedDir: "/usr/local/bin", Status: audit.StatusDuplicate, IsDuplicate: true},
		},
	}

	m := NewModel(env, report)

	// Move down to index 1 and reorder up with K.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'K'}})
	m = next.(Model)

	if m.entries[0].ExpandedDir != "/usr/bin" || !m.dirty {
		t.Fatalf("expected /usr/bin moved to top and dirty=true, got %+v", m.entries[0])
	}

	// Deduplicate with D.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	m = next.(Model)
	if len(m.entries) != 2 {
		t.Fatalf("expected 2 entries after dedup, got %d", len(m.entries))
	}

	// Switch tabs forward with Tab and backward with Shift+Tab.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.activeTab != tabFiles {
		t.Fatalf("expected tabFiles, got %v", m.activeTab)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	m = next.(Model)
	if m.activeTab != tabPath {
		t.Fatalf("expected tabPath on Shift+Tab, got %v", m.activeTab)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	m = next.(Model)
	if m.activeTab != tabSettings {
		t.Fatalf("expected wrap to tabSettings on Shift+Tab, got %v", m.activeTab)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = next.(Model)
	if m.activeTab != tabPath {
		t.Fatalf("expected wrap to tabPath on Right, got %v", m.activeTab)
	}

	// Arrow down & PgUp/PgDown navigation.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if m.pathCursor != 1 {
		t.Fatalf("expected pathCursor=1 on KeyDown, got %d", m.pathCursor)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = next.(Model)
	if m.pathCursor != 0 {
		t.Fatalf("expected pathCursor=0 on PgUp, got %d", m.pathCursor)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = next.(Model)
	if m.pathCursor != 1 {
		t.Fatalf("expected pathCursor=1 on PgDown, got %d", m.pathCursor)
	}

	// Render view without panic.
	if out := m.View(); out == "" {
		t.Fatal("expected non-empty rendered view")
	}
}
