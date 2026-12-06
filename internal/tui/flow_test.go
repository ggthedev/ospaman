package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
	"github.com/ggthedev/ospaman/internal/sync"
)

func key(m Model, s string) Model {
	n, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
	return n.(Model)
}

func special(m Model, t tea.KeyType) Model {
	n, _ := m.Update(tea.KeyMsg{Type: t})
	return n.(Model)
}

func simpleModel(t *testing.T, dirs ...string) Model {
	t.Helper()
	var entries []audit.PathEntry
	for i, d := range dirs {
		entries = append(entries, audit.PathEntry{Index: i + 1, RawDir: d, ExpandedDir: d, Status: audit.StatusOK})
	}
	return NewModel(platform.Environment{OS: "darwin", HomeDir: t.TempDir(), ActiveShell: "zsh", EUid: 1000},
		audit.AuditReport{Entries: entries})
}

func applyFilter(m Model, text string) Model {
	m = key(m, "/")
	m = key(m, text)
	return special(m, tea.KeyEnter)
}

func dirsOf(m Model) []string {
	var out []string
	for _, e := range m.entries {
		out = append(out, e.ExpandedDir)
	}
	return out
}

// ISS-015
func TestFilteredDeleteRemovesTheVisibleEntry(t *testing.T) {
	m := simpleModel(t, "/hidden/bin", "/match/bin")
	m = applyFilter(m, "match")
	if m.pathCursor != 1 {
		t.Fatalf("cursor should snap to the first visible row, got %d", m.pathCursor)
	}
	m = key(m, "d")
	if got := dirsOf(m); len(got) != 1 || got[0] != "/hidden/bin" {
		t.Fatalf("entries = %v", got)
	}
}

func TestNavigationOnlyVisitsVisibleRows(t *testing.T) {
	m := simpleModel(t, "/a", "/match/1", "/b", "/match/2", "/c")
	m = applyFilter(m, "match")
	steps := []struct {
		k    string
		want int
	}{{"j", 3}, {"j", 3}, {"k", 1}, {"k", 1}}
	for _, s := range steps {
		m = key(m, s.k)
		if m.pathCursor != s.want {
			t.Fatalf("after %q cursor=%d want %d", s.k, m.pathCursor, s.want)
		}
	}
}

func TestReorderAndBulkOperationsAreRefusedWhileFiltered(t *testing.T) {
	m := simpleModel(t, "/x", "/match/1", "/match/1", "/gone")
	m.entries[3].Status = audit.StatusMissing
	m = applyFilter(m, "match")
	before := strings.Join(dirsOf(m), ",")
	for _, k := range []string{"K", "J", "D", "x"} {
		m = key(m, k)
		if got := strings.Join(dirsOf(m), ","); got != before {
			t.Fatalf("%q changed entries while filtered: %s", k, got)
		}
		if !strings.Contains(m.statusMsg, "filter") {
			t.Fatalf("%q: expected a hint about the filter, got %q", k, m.statusMsg)
		}
	}
}

func TestEscClearsAnActiveFilter(t *testing.T) {
	m := applyFilter(simpleModel(t, "/a", "/match"), "match")
	m = special(m, tea.KeyEsc)
	if m.filterInput.Value() != "" {
		t.Fatalf("filter not cleared: %q", m.filterInput.Value())
	}
}

// ISS-020
func TestAuditTabScrollsToTheSelectedRow(t *testing.T) {
	var cs []audit.ShadowCollision
	for i := 0; i < 30; i++ {
		cs = append(cs, audit.ShadowCollision{CommandName: fmt.Sprintf("cmd%02d", i), WinnerDir: "/w"})
	}
	m := NewModel(platform.Environment{HomeDir: t.TempDir()}, audit.AuditReport{Collisions: cs})
	m = key(m, "3")
	for range 20 {
		m = key(m, "j")
	}
	v := m.View()
	if !strings.Contains(v, "▶ cmd20") {
		t.Fatalf("selected row not visible:\n%s", v)
	}
	if strings.Contains(v, "cmd00") {
		t.Fatal("view should have scrolled past the first rows")
	}
	m = applyFilter(m, "cmd07")
	if m.auditCursor != 7 || !strings.Contains(m.View(), "▶ cmd07") {
		t.Fatalf("filter should move the audit cursor to a visible row, got %d", m.auditCursor)
	}
}

func TestPathTabScrollsWithFilterApplied(t *testing.T) {
	var dirs []string
	for i := 0; i < 60; i++ {
		dirs = append(dirs, fmt.Sprintf("/d%02d/bin", i))
	}
	m := simpleModel(t, dirs...)
	m = applyFilter(m, "bin")
	for range 40 {
		m = key(m, "j")
	}
	if !strings.Contains(m.View(), "▶ 41") {
		t.Fatalf("cursor row not rendered:\n%s", m.View())
	}
}

// --- flows against real files ---

type fixture struct {
	env  platform.Environment
	rc   string
	opts audit.Options
	m    Model
}

func newFixture(t *testing.T, rcContent string, live ...string) fixture {
	t.Helper()
	home := t.TempDir()
	env := platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000, RootPrefix: filepath.Join(home, "root")}
	rc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(rc, []byte(rcContent), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := audit.Options{Env: env, LivePath: strings.Join(live, ":")}
	rep := audit.RunAudit(context.Background(), opts)
	return fixture{env: env, rc: rc, opts: opts, m: NewModel(env, rep).WithAuditOptions(opts)}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ISS-004 (REC-003): after apply the report is rebuilt, so a second apply is a no-op
// and later edits use fresh line numbers.
func TestApplyRebuildsReportFromAppliedPath(t *testing.T) {
	f := newFixture(t, "export PATH=\"/opt/a:/opt/b:$PATH\"\nalias keep='ls'\n", "/opt/a", "/opt/b", "/usr/bin")
	m := key(f.m, "d") // remove /opt/a
	m = key(m, "w")
	if m.modal != modalDiff {
		t.Fatalf("expected diff modal, status=%q", m.statusMsg)
	}
	m = key(m, "y")
	if !strings.Contains(m.statusMsg, "Backup") {
		t.Fatalf("status = %q", m.statusMsg)
	}
	if got := read(t, f.rc); !strings.Contains(got, `export PATH="/opt/b:$PATH"`) {
		t.Fatalf("rc:\n%s", got)
	}
	for _, e := range m.report.Entries {
		if e.ExpandedDir == "/opt/a" {
			t.Fatal("removed entry reappeared in the refreshed report")
		}
	}
	if m.dirty {
		t.Fatal("model still dirty after apply")
	}

	m = key(m, "w")
	if m.modal != modalNone || !strings.Contains(m.statusMsg, "No file changes") {
		t.Fatalf("second apply should be a no-op, modal=%v status=%q", m.modal, m.statusMsg)
	}
	if !strings.Contains(read(t, f.rc), "alias keep='ls'") {
		t.Fatal("unrelated line lost")
	}
}

// ISS-016: restore asks first, saves current files, and rebuilds the report.
func TestRestoreNeedsConfirmationAndRefreshes(t *testing.T) {
	original := "export PATH=\"/opt/a:$PATH\"\n"
	f := newFixture(t, original, "/opt/a", "/usr/bin")
	m := key(key(key(f.m, "d"), "w"), "y")
	applied := read(t, f.rc)
	if applied == original {
		t.Fatal("apply did not change the file")
	}

	m = key(m, "4")
	m = key(m, "r")
	if m.modal != modalRestore {
		t.Fatalf("restore should open a confirmation, modal=%v", m.modal)
	}
	if read(t, f.rc) != applied {
		t.Fatal("restore ran before confirmation")
	}
	m = special(m, tea.KeyEsc)
	if m.modal != modalNone || read(t, f.rc) != applied {
		t.Fatal("cancel should leave everything untouched")
	}

	m = key(key(m, "r"), "y")
	if got := read(t, f.rc); got != original {
		t.Fatalf("not restored:\n%s", got)
	}
	if !strings.Contains(m.statusMsg, "saved as") {
		t.Fatalf("status should name the pre-restore snapshot: %q", m.statusMsg)
	}
	found := false
	for _, e := range m.report.Entries {
		found = found || e.ExpandedDir == "/opt/a"
	}
	if !found {
		t.Fatal("report not rebuilt from the original PATH after restore")
	}
}

// ISS-017: File Mode actions are reachable.
func TestFilesTabDeleteReplaceAndAdd(t *testing.T) {
	f := newFixture(t, "export PATH=\"/opt/a:$PATH\"\nalias keep='ls'\n", "/opt/a", "/usr/bin")
	m := key(f.m, "2")
	for i, fr := range m.report.Files {
		if fr.File.Path == f.rc {
			for range i {
				m = key(m, "j")
			}
		}
	}
	if m.report.Files[m.fileCursor].File.Path != f.rc {
		t.Fatal("could not select .zshrc")
	}

	// replace
	m = key(m, "e")
	if m.modal != modalLine {
		t.Fatalf("e should open the line editor, modal=%v", m.modal)
	}
	m.lineInput.SetValue(`export PATH="/opt/z:$PATH"`)
	m = special(m, tea.KeyEnter)
	if m.modal != modalDiff {
		t.Fatalf("expected a diff preview, status=%q", m.statusMsg)
	}
	m = key(m, "y")
	if got := read(t, f.rc); !strings.Contains(got, `export PATH="/opt/z:$PATH"`) || strings.Contains(got, "/opt/a") {
		t.Fatalf("replace failed:\n%s", got)
	}

	// add (also syncs to sibling shells that exist)
	m = key(m, "a")
	m.lineInput.SetValue(`export PATH="/opt/n:$PATH"`)
	m = special(m, tea.KeyEnter)
	m = key(m, "y")
	if got := read(t, f.rc); !strings.HasSuffix(got, "export PATH=\"/opt/n:$PATH\"\n") {
		t.Fatalf("add failed:\n%s", got)
	}

	// delete the statement (cursor on the first statement of the file)
	m.stmtCursor = 0
	m = key(m, "x")
	if m.modal != modalDiff {
		t.Fatalf("x should preview a delete, status=%q", m.statusMsg)
	}
	m = key(m, "y")
	if got := read(t, f.rc); strings.Contains(got, "/opt/z") {
		t.Fatalf("delete failed:\n%s", got)
	}
}

func TestFailedApplyNamesTheBackup(t *testing.T) {
	f := newFixture(t, "# x\n", "/usr/bin")
	blocker := filepath.Join(f.env.HomeDir, "blocker")
	if err := os.WriteFile(blocker, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := f.m
	m.pendingPlan = &sync.ChangePlan{Edits: []sync.FileEdit{
		{Path: f.rc, Before: "# x\n", After: "# y\n"},
		{Path: filepath.Join(blocker, "child"), IsNew: true, After: "z"},
	}}
	m.modal = modalDiff
	m = key(m, "y")
	if !strings.Contains(m.statusMsg, "backup") || !strings.Contains(m.statusMsg, "rolled back") {
		t.Fatalf("status = %q", m.statusMsg)
	}
	if read(t, f.rc) != "# x\n" {
		t.Fatal("first file was not rolled back")
	}
}

func TestDiffPreviewShowsPlanWarnings(t *testing.T) {
	m := simpleModel(t, "/a")
	m.pendingPlan = &sync.ChangePlan{
		Edits:    []sync.FileEdit{{Path: "/x", UnifiedDiff: "+line\n"}},
		Warnings: []string{"left /x:3 alone because it changed"},
	}
	m.modal = modalDiff
	if v := m.View(); !strings.Contains(v, "left /x:3 alone because it changed") {
		t.Fatalf("warning not shown:\n%s", v)
	}
}
