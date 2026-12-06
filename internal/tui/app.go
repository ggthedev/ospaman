package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
	"github.com/ggthedev/ospaman/internal/shell"
	"github.com/ggthedev/ospaman/internal/sync"
)

type tabID int

const (
	tabPath tabID = iota
	tabFiles
	tabAudit
	tabSettings
)

type modalKind int

const (
	modalNone modalKind = iota
	modalAdd
	modalDiff
	modalSudo
	modalHelp
	modalRestore
	modalLine
)

// SyncTargetToggle represents one user rc file that can be toggled for cross-shell sync.
type SyncTargetToggle struct {
	File    platform.StartupFile
	Enabled bool
}

// Model is the root Bubble Tea model for ospaman.
type Model struct {
	env    platform.Environment
	report audit.AuditReport

	// Working state for Direct PATH Mode.
	entries       []audit.PathEntry
	dirty         bool
	activeTab     tabID
	width, height int

	// Cursors
	pathCursor     int
	fileCursor     int
	stmtCursor     int
	auditCursor    int
	settingsCursor int
	backupCursor   int

	// Filtering
	filtering   bool
	filterInput textinput.Model

	// Settings & Backups
	targets           []SyncTargetToggle
	hardDelete        bool
	syncSiblingShells bool
	backups           []sync.BackupRecord

	// Modals
	modal        modalKind
	addInput     textinput.Model
	addPlacement int // 0: Top, 1: Bottom, 2: Before cursor
	pendingPlan  *sync.ChangePlan
	diffScroll   int
	sudoCmd      string
	statusMsg    string
	appliedExit  bool

	// File Mode line editor and restore confirmation.
	lineInput    textinput.Model
	lineAction   sync.LineAction
	lineFile     string
	lineNo       int
	lineExpected string
	restoreID    string
	planSource   planSource

	// auditOpts lets the model rebuild its report after apply and restore.
	auditOpts *audit.Options
}

// planSource says which screen produced the pending plan.
type planSource int

const (
	planPathOrder planSource = iota
	planFileEdit
)

// WithAuditOptions gives the model the options used for the initial audit, so
// the report is rebuilt after every apply and restore instead of going stale.
func (m Model) WithAuditOptions(opts audit.Options) Model {
	opts.CheckDrift = false
	m.auditOpts = &opts
	return m
}

// refreshAudit rebuilds the report from disk. livePath is the PATH the new
// report should describe; resetEntries also replaces the working entry list.
func (m *Model) refreshAudit(livePath string, resetEntries bool) {
	if m.auditOpts == nil || livePath == "" {
		return
	}
	opts := *m.auditOpts
	opts.LivePath = livePath
	rep := audit.RunAudit(context.Background(), opts)
	m.report = rep
	if resetEntries {
		m.entries = append([]audit.PathEntry(nil), rep.Entries...)
		m.dirty = false
	}
	m.pathCursor = min(m.pathCursor, max(0, len(m.entries)-1))
	m.fileCursor = min(m.fileCursor, max(0, len(rep.Files)-1))
	m.stmtCursor = 0
	m.auditCursor = min(m.auditCursor, max(0, len(rep.Collisions)-1))
	m.snapCursors()
}

func (m Model) pathString() string {
	var dirs []string
	for _, e := range m.entries {
		if e.ExpandedDir != "" {
			dirs = append(dirs, e.ExpandedDir)
		}
	}
	return strings.Join(dirs, ":")
}

// NewModel constructs the initial TUI Model from an AuditReport.
func NewModel(env platform.Environment, report audit.AuditReport) Model {
	entries := make([]audit.PathEntry, len(report.Entries))
	copy(entries, report.Entries)

	ti := textinput.New()
	ti.Placeholder = "Filter PATH or command..."
	ti.CharLimit = 128

	ai := textinput.New()
	ai.Placeholder = "$HOME/.local/bin or /opt/tools/bin"
	ai.CharLimit = 256

	li := textinput.New()
	li.Placeholder = `export PATH="$HOME/bin:$PATH"`
	li.CharLimit = 512

	defaults := platform.DefaultSyncTargets(env)
	toggles := make([]SyncTargetToggle, 0, len(defaults))
	for _, f := range defaults {
		toggles = append(toggles, SyncTargetToggle{File: f, Enabled: true})
	}
	backups, backupErr := sync.ListBackups(env)
	status := ""
	if backupErr != nil {
		status = "Could not list backups: " + backupErr.Error()
	}

	return Model{
		env:               env,
		report:            report,
		entries:           entries,
		activeTab:         tabPath,
		filterInput:       ti,
		addInput:          ai,
		lineInput:         li,
		statusMsg:         status,
		targets:           toggles,
		syncSiblingShells: true,
		backups:           backups,
		width:             100,
		height:            30,
	}
}

// Init satisfies tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// AppliedPath returns the final PATH string if changes were applied during this session.
func (m Model) AppliedPath() (string, bool) {
	if !m.appliedExit {
		return "", false
	}
	return m.pathString(), true
}

// Update handles keyboard and resize events.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		// Modal input handling first.
		if m.modal != modalNone {
			return m.updateModal(msg)
		}

		// Filter bar input handling.
		if m.filtering {
			switch msg.String() {
			case "esc", "enter":
				m.filtering = false
				m.filterInput.Blur()
				return m, nil
			default:
				var cmd tea.Cmd
				m.filterInput, cmd = m.filterInput.Update(msg)
				m.snapCursors()
				return m, cmd
			}
		}

		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			if m.filterActive() {
				m.filterInput.SetValue("")
				m.snapCursors()
				m.statusMsg = "Filter cleared"
			}
			return m, nil
		case "?":
			m.modal = modalHelp
			return m, nil
		case "1":
			m.activeTab = tabPath
			return m, nil
		case "2":
			m.activeTab = tabFiles
			return m, nil
		case "3":
			m.activeTab = tabAudit
			return m, nil
		case "4":
			m.activeTab = tabSettings
			return m, nil
		case "tab", "right":
			m.activeTab = (m.activeTab + 1) % 4
			return m, nil
		case "shift+tab", "left":
			m.activeTab = (m.activeTab + 3) % 4
			return m, nil
		case "/":
			m.filtering = true
			m.filterInput.Focus()
			return m, textinput.Blink
		}

		switch m.activeTab {
		case tabPath:
			return m.updatePathTab(msg)
		case tabFiles:
			return m.updateFilesTab(msg)
		case tabAudit:
			return m.updateAuditTab(msg)
		case tabSettings:
			return m.updateSettingsTab(msg)
		}
	}
	return m, nil
}

func (m Model) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.modal {
	case modalHelp, modalSudo:
		if msg.String() == "esc" || msg.String() == "enter" || msg.String() == "q" || msg.String() == "?" {
			m.modal = modalNone
		}
		return m, nil

	case modalAdd:
		switch msg.String() {
		case "esc":
			m.modal = modalNone
			m.addInput.Blur()
			return m, nil
		case "ctrl+p":
			m.addPlacement = (m.addPlacement + 1) % 3
			return m, nil
		case "tab":
			m.autocompleteAddInput()
			return m, nil
		case "enter":
			raw := strings.TrimSpace(m.addInput.Value())
			if raw != "" {
				m.insertPathEntry(raw, m.addPlacement)
			}
			m.modal = modalNone
			m.addInput.SetValue("")
			m.addInput.Blur()
			return m, nil
		default:
			var cmd tea.Cmd
			m.addInput, cmd = m.addInput.Update(msg)
			return m, cmd
		}

	case modalLine:
		switch msg.String() {
		case "esc":
			m.modal = modalNone
			m.lineInput.Blur()
			return m, nil
		case "enter":
			value := strings.TrimRight(m.lineInput.Value(), " \t")
			m.lineInput.Blur()
			m.modal = modalNone
			if strings.TrimSpace(value) == "" {
				m.statusMsg = "Nothing entered; no change planned."
				return m, nil
			}
			return m.planFileEdit(m.lineAction, value), nil
		default:
			var cmd tea.Cmd
			m.lineInput, cmd = m.lineInput.Update(msg)
			return m, cmd
		}

	case modalRestore:
		switch msg.String() {
		case "esc", "n", "q":
			m.modal = modalNone
		case "enter", "y":
			m.modal = modalNone
			return m.restoreSelected(), nil
		}
		return m, nil

	case modalDiff:
		switch msg.String() {
		case "esc", "n", "q":
			m.modal = modalNone
			m.pendingPlan = nil
			return m, nil
		case "j", "down":
			m.diffScroll++
			return m, nil
		case "k", "up":
			if m.diffScroll > 0 {
				m.diffScroll--
			}
			return m, nil
		case "pgdown":
			m.diffScroll += m.pageStep()
			return m, nil
		case "pgup":
			m.diffScroll = max(0, m.diffScroll-m.pageStep())
			return m, nil
		case "enter", "y":
			if m.pendingPlan != nil && len(m.pendingPlan.Edits) > 0 {
				m = m.applyPending()
			}
			m.modal = modalNone
			m.pendingPlan = nil
			return m, nil
		}
	}
	return m, nil
}

// applyPending writes the pending plan, then rebuilds the report from disk.
func (m Model) applyPending() Model {
	plan := m.pendingPlan
	rec, err := sync.ApplyPlan(m.env, plan)
	if err != nil {
		// The error names the backup and says whether earlier files were rolled back.
		m.statusMsg = "Apply error: " + err.Error()
		return m
	}
	msg := fmt.Sprintf("Applied %d file(s).", len(plan.Edits))
	if rec != nil {
		msg += " Backup: " + rec.ID
	}
	switch m.planSource {
	case planPathOrder:
		if werr := shell.WriteApplyFile(m.entries); werr != nil {
			msg += " (could not prepare the current-shell update: " + werr.Error() + ")"
		}
		m.appliedExit = true
		m.refreshAudit(m.pathString(), true)
	default:
		// A File Mode edit does not change this process's PATH; keep any unsaved reordering.
		if m.auditOpts != nil {
			m.refreshAudit(m.auditOpts.LivePath, false)
		}
	}
	if backups, lerr := sync.ListBackups(m.env); lerr != nil {
		msg += " (could not list backups: " + lerr.Error() + ")"
	} else {
		m.backups = backups
	}
	m.statusMsg = msg
	return m
}

// restoreSelected restores the confirmed backup and rebuilds the report.
func (m Model) restoreSelected() Model {
	snap, err := sync.RestoreBackup(m.env, m.restoreID)
	if err != nil {
		m.statusMsg = "Restore failed: " + err.Error()
		return m
	}
	if m.auditOpts != nil {
		m.refreshAudit(m.auditOpts.LivePath, true)
	}
	if m.appliedExit {
		// The current-shell update written by an earlier apply no longer matches the files.
		_ = shell.WriteApplyFile(m.entries)
	}
	m.statusMsg = "Restored backup " + m.restoreID + " (previous files saved as " + snap + ")"
	if backups, lerr := sync.ListBackups(m.env); lerr == nil {
		m.backups = backups
	}
	return m
}

// planFileEdit plans a File Mode edit on the statement selected in the Files tab.
func (m Model) planFileEdit(action sync.LineAction, newLine string) Model {
	plan, err := sync.PlanFileLineEdit(m.syncOpts(), m.lineFile, m.lineNo, action, newLine, m.lineExpected)
	if err != nil {
		m.statusMsg = err.Error()
		return m
	}
	if len(plan.Edits) == 0 {
		m.statusMsg = "No file changes required."
		return m
	}
	m.pendingPlan = plan
	m.planSource = planFileEdit
	m.diffScroll = 0
	m.modal = modalDiff
	return m
}

func (m Model) updatePathTab(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vis := m.visiblePath()
	const filterHint = "Clear the filter (Esc) before changing the whole list."
	switch msg.String() {
	case "j", "down":
		m.pathCursor = stepVisible(vis, m.pathCursor, 1)
	case "k", "up":
		m.pathCursor = stepVisible(vis, m.pathCursor, -1)
	case "pgdown":
		m.pathCursor = stepVisible(vis, m.pathCursor, m.pageStep())
	case "pgup":
		m.pathCursor = stepVisible(vis, m.pathCursor, -m.pageStep())
	case "home":
		m.pathCursor = stepVisible(vis, 0, 0)
	case "end":
		m.pathCursor = stepVisible(vis, 0, len(vis))
	case "K", "shift+up":
		if m.filterActive() {
			m.statusMsg = filterHint
		} else if m.pathCursor > 0 && m.pathCursor < len(m.entries) {
			m.entries[m.pathCursor-1], m.entries[m.pathCursor] = m.entries[m.pathCursor], m.entries[m.pathCursor-1]
			m.pathCursor--
			m.dirty = true
			m.statusMsg = "Moved entry up (press w to preview & apply)"
		}
	case "J", "shift+down":
		if m.filterActive() {
			m.statusMsg = filterHint
		} else if m.pathCursor >= 0 && m.pathCursor < len(m.entries)-1 {
			m.entries[m.pathCursor+1], m.entries[m.pathCursor] = m.entries[m.pathCursor], m.entries[m.pathCursor+1]
			m.pathCursor++
			m.dirty = true
			m.statusMsg = "Moved entry down (press w to preview & apply)"
		}
	case "a":
		m.modal = modalAdd
		m.addPlacement = 0
		m.addInput.SetValue("")
		m.addInput.Focus()
		return m, textinput.Blink
	case "d", "delete":
		if m.pathCursor >= 0 && m.pathCursor < len(m.entries) {
			e := m.entries[m.pathCursor]
			if len(e.Origins) > 0 && e.Origins[0].RootOnly {
				m.statusMsg = "Root-owned entry: will be stripped via managed layer on apply"
			}
			m.entries = append(m.entries[:m.pathCursor], m.entries[m.pathCursor+1:]...)
			if m.pathCursor >= len(m.entries) && m.pathCursor > 0 {
				m.pathCursor--
			}
			m.snapCursors()
			m.dirty = true
		}
	case "p":
		if m.pathCursor >= 0 && m.pathCursor < len(m.entries) {
			if m.entries[m.pathCursor].IsRuntimeOnly {
				m.entries[m.pathCursor].IsRuntimeOnly = false
				m.entries[m.pathCursor].Status = audit.StatusOK
				m.dirty = true
				m.statusMsg = "Promoted [runtime] entry to persisted"
			}
		}
	case "D":
		if m.filterActive() {
			m.statusMsg = filterHint
			break
		}
		seen := make(map[string]bool)
		deduped := make([]audit.PathEntry, 0, len(m.entries))
		removed := 0
		for _, e := range m.entries {
			c := filepath.Clean(e.ExpandedDir)
			if seen[c] {
				removed++
				continue
			}
			seen[c] = true
			e.IsDuplicate = false
			deduped = append(deduped, e)
		}
		if removed > 0 {
			m.entries = deduped
			if m.pathCursor >= len(m.entries) && m.pathCursor > 0 {
				m.pathCursor = len(m.entries) - 1
			}
			m.dirty = true
			m.statusMsg = fmt.Sprintf("Removed %d duplicate(s)", removed)
		}
	case "x":
		if m.filterActive() {
			m.statusMsg = filterHint
			break
		}
		kept := make([]audit.PathEntry, 0, len(m.entries))
		removed := 0
		for _, e := range m.entries {
			if e.Status == audit.StatusMissing {
				removed++
				continue
			}
			kept = append(kept, e)
		}
		if removed > 0 {
			m.entries = kept
			if m.pathCursor >= len(m.entries) && m.pathCursor > 0 {
				m.pathCursor = len(m.entries) - 1
			}
			m.dirty = true
			m.statusMsg = fmt.Sprintf("Pruned %d missing dir(s)", removed)
		}
	case "w":
		plan, err := sync.PlanDirectOrder(m.syncOpts(), m.entries, m.report)
		if err != nil {
			m.statusMsg = "Plan error: " + err.Error()
			return m, nil
		}
		if len(plan.Edits) == 0 {
			m.statusMsg = "No file changes required."
			return m, nil
		}
		m.pendingPlan = plan
		m.planSource = planPathOrder
		m.diffScroll = 0
		m.modal = modalDiff
	}
	return m, nil
}

// selectedStatement returns the file and statement chosen in the Files tab.
func (m Model) selectedStatement() (audit.FileReport, audit.Origin, bool) {
	if m.fileCursor < 0 || m.fileCursor >= len(m.report.Files) {
		return audit.FileReport{}, audit.Origin{}, false
	}
	fr := m.report.Files[m.fileCursor]
	if m.stmtCursor < 0 || m.stmtCursor >= len(fr.Origins) {
		return fr, audit.Origin{}, false
	}
	return fr, fr.Origins[m.stmtCursor], true
}

func (m Model) updateFilesTab(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vis := m.visibleFiles()
	moveFile := func(delta int) {
		if next := stepVisible(vis, m.fileCursor, delta); next != m.fileCursor {
			m.fileCursor = next
			m.stmtCursor = 0
		}
	}
	switch msg.String() {
	case "j", "down":
		moveFile(1)
	case "k", "up":
		moveFile(-1)
	case "pgdown":
		moveFile(m.pageStep())
	case "pgup":
		moveFile(-m.pageStep())
	case "n":
		if m.fileCursor < len(m.report.Files) {
			origins := m.report.Files[m.fileCursor].Origins
			if m.stmtCursor < len(origins)-1 {
				m.stmtCursor++
			}
		}
	case "p":
		if m.stmtCursor > 0 {
			m.stmtCursor--
		}
	case "s":
		m.syncSiblingShells = !m.syncSiblingShells
		m.statusMsg = fmt.Sprintf("Sibling shell sync: %v", m.syncSiblingShells)
	case "c", "x", "e", "a":
		fr, o, haveStmt := m.selectedStatement()
		if m.fileCursor < 0 || m.fileCursor >= len(m.report.Files) {
			return m, nil
		}
		if fr.File.RootOnly {
			m.sudoCmd = fmt.Sprintf("sudo ${EDITOR:-nano} %s", fr.File.Path)
			m.modal = modalSudo
			return m, nil
		}
		key := msg.String()
		if key != "a" && !haveStmt {
			m.statusMsg = "Select a statement first (n/p)."
			return m, nil
		}
		m.lineFile, m.lineNo, m.lineExpected = fr.File.Path, o.Line, o.RawStatement
		switch key {
		case "c":
			return m.planFileEdit(sync.ActionCommentToggle, ""), nil
		case "x":
			return m.planFileEdit(sync.ActionDelete, ""), nil
		case "e":
			m.lineAction = sync.ActionReplace
			m.lineInput.SetValue(o.RawStatement)
		case "a":
			m.lineAction = sync.ActionAddLine
			m.lineFile, m.lineNo, m.lineExpected = fr.File.Path, 0, ""
			m.lineInput.SetValue("")
		}
		m.lineInput.CursorEnd()
		m.lineInput.Focus()
		m.modal = modalLine
		return m, textinput.Blink
	}
	return m, nil
}

func (m Model) updateAuditTab(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vis := m.visibleCollisions()
	switch msg.String() {
	case "j", "down":
		m.auditCursor = stepVisible(vis, m.auditCursor, 1)
	case "k", "up":
		m.auditCursor = stepVisible(vis, m.auditCursor, -1)
	case "pgdown":
		m.auditCursor = stepVisible(vis, m.auditCursor, m.pageStep())
	case "pgup":
		m.auditCursor = stepVisible(vis, m.auditCursor, -m.pageStep())
	}
	return m, nil
}

func (m Model) updateSettingsTab(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	total := len(m.targets) + 2 // targets + hardDelete + syncSibling
	switch msg.String() {
	case "j", "down":
		m.settingsCursor = clampCursor(m.settingsCursor, 1, total)
	case "k", "up":
		m.settingsCursor = clampCursor(m.settingsCursor, -1, total)
	case "pgdown":
		m.settingsCursor = clampCursor(m.settingsCursor, m.pageStep(), total)
	case "pgup":
		m.settingsCursor = clampCursor(m.settingsCursor, -m.pageStep(), total)
	case " ", "enter":
		if m.settingsCursor < len(m.targets) {
			m.targets[m.settingsCursor].Enabled = !m.targets[m.settingsCursor].Enabled
		} else if m.settingsCursor == len(m.targets) {
			m.hardDelete = !m.hardDelete
		} else {
			m.syncSiblingShells = !m.syncSiblingShells
		}
	case "J":
		if m.backupCursor < len(m.backups)-1 {
			m.backupCursor++
		}
	case "K":
		if m.backupCursor > 0 {
			m.backupCursor--
		}
	case "r":
		if m.backupCursor >= 0 && m.backupCursor < len(m.backups) {
			m.restoreID = m.backups[m.backupCursor].ID
			m.modal = modalRestore
		}
	}
	return m, nil
}

func (m *Model) insertPathEntry(raw string, placement int) {
	expanded := platform.ExpandHome(raw, m.env.HomeDir)
	portable := platform.ToPortableHome(expanded, m.env.HomeDir)
	info, err := os.Stat(expanded)
	status := audit.StatusOK
	if err != nil {
		status = audit.StatusMissing
	} else if !info.IsDir() {
		status = audit.StatusNotDir
	}

	entry := audit.PathEntry{
		RawDir:      portable,
		ExpandedDir: expanded,
		Status:      status,
		Origins: []audit.Origin{{
			File:        platform.ManagedScriptPath(m.env),
			Kind:        audit.OriginManagedBlock,
			Op:          audit.OpPrepend,
			RawSegment:  portable,
			ExpandedDir: expanded,
			Editable:    true,
			Note:        "pending add",
		}},
	}

	switch placement {
	case 0: // Top
		m.entries = append([]audit.PathEntry{entry}, m.entries...)
		m.pathCursor = 0
	case 1: // Bottom
		m.entries = append(m.entries, entry)
		m.pathCursor = len(m.entries) - 1
	case 2: // Before cursor
		idx := m.pathCursor
		if idx < 0 || idx > len(m.entries) {
			idx = 0
		}
		m.entries = append(m.entries[:idx], append([]audit.PathEntry{entry}, m.entries[idx:]...)...)
	}
	m.dirty = true
	m.statusMsg = "Added " + portable + " (press w to preview & apply)"
}

func (m *Model) autocompleteAddInput() {
	val := platform.ExpandHome(m.addInput.Value(), m.env.HomeDir)
	if val == "" {
		return
	}
	dir := filepath.Dir(val)
	base := filepath.Base(val)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), base) {
			completed := filepath.Join(dir, e.Name())
			m.addInput.SetValue(platform.ToPortableHome(completed, m.env.HomeDir))
			m.addInput.CursorEnd()
			return
		}
	}
}

func (m Model) syncOpts() sync.SyncOptions {
	var files []string
	for _, t := range m.targets {
		if t.Enabled {
			files = append(files, t.File.Path)
		}
	}
	return sync.SyncOptions{
		Env:               m.env,
		TargetFiles:       files,
		HardDelete:        m.hardDelete,
		SyncSiblingShells: m.syncSiblingShells,
	}
}

func (m Model) pageStep() int {
	step := m.height - 12
	if step < 5 {
		return 5
	}
	return step
}

func clampCursor(cursor, delta, length int) int {
	if length <= 0 {
		return 0
	}
	next := cursor + delta
	if next < 0 {
		return 0
	}
	if next >= length {
		return length - 1
	}
	return next
}
