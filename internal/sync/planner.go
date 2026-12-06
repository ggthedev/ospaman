// Package sync plans and applies synchronized $PATH edits across user shell
// configuration files and the managed precedence layer (~/.config/ospaman/path.sh),
// with unified diffs, atomic writes, and timestamped backups.
package sync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

const (
	managedBegin = "# >>> ospaman managed >>>"
	managedEnd   = "# <<< ospaman managed <<<"
)

// ErrRootFile is returned when an edit targets a root-owned /etc/* file.
var ErrRootFile = errors.New("file is root-owned/read-only; use sudo manually or override via managed layer")

// LineAction identifies a File Mode line operation.
type LineAction string

const (
	ActionCommentToggle LineAction = "comment_toggle"
	ActionDelete        LineAction = "delete"
	ActionReplace       LineAction = "replace"
	ActionAddLine       LineAction = "add_line"
)

// SyncOptions controls how edits are planned and synchronized across shell files.
type SyncOptions struct {
	Env               platform.Environment
	TargetFiles       []string
	HardDelete        bool
	SyncSiblingShells bool
}

// FileEdit represents a single planned file modification.
type FileEdit struct {
	Path        string `json:"path"`
	Target      string `json:"target,omitempty"` // resolved path when Path is a symlink
	IsNew       bool   `json:"is_new"`
	Reason      string `json:"reason"`
	Before      string `json:"-"`
	After       string `json:"-"`
	UnifiedDiff string `json:"unified_diff"`
}

// ChangePlan holds all file edits required to realize a user's PATH changes.
type ChangePlan struct {
	Edits    []FileEdit `json:"edits"`
	Warnings []string   `json:"warnings,omitempty"`
}

// PlanDirectOrder generates a synchronized ChangePlan from an updated effective $PATH list.
// It comments out (or deletes) removed user-owned rc statements, strips removed system/eval
// entries in path.sh, and enforces the exact desired precedence in ~/.config/ospaman/path.sh
// sourced by all enabled target shell rc files.
//
// Edits are verified against the files as they are now: a line that no longer matches what
// the audit saw, or a rewrite that would break the file's shell syntax, is not written. The
// affected directory is removed through path.sh instead and a warning is added to the plan.
func PlanDirectOrder(opts SyncOptions, desired []audit.PathEntry, report audit.AuditReport) (*ChangePlan, error) {
	home := opts.Env.HomeDir
	managedPath := platform.ManagedScriptPath(opts.Env)

	desiredSet := make(map[string]bool)
	var persistedOrder []string
	for _, e := range desired {
		if e.IsRuntimeOnly {
			// Guard [runtime] entries from accidental persistence unless explicitly promoted.
			continue
		}
		clean := filepath.Clean(e.ExpandedDir)
		if !desiredSet[clean] {
			desiredSet[clean] = true
			persistedOrder = append(persistedOrder, platform.ToPortableHome(e.ExpandedDir, home))
		}
	}

	plan := &ChangePlan{}

	// Collect what must be removed, per statement and per directory.
	type reqKey struct {
		file string
		line int
	}
	reqs := make(map[string]map[int]*lineRequest)
	dirKeys := make(map[string][]reqKey)
	var dirOrder []string
	unhandled := make(map[string]bool)

	for _, e := range report.Entries {
		if e.IsRuntimeOnly {
			continue
		}
		if desiredSet[filepath.Clean(e.ExpandedDir)] {
			continue
		}
		dir := platform.ToPortableHome(e.ExpandedDir, home)
		dirOrder = append(dirOrder, dir)
		editable := false
		for _, o := range e.Origins {
			if platform.IsManagedScript(opts.Env, o.File) {
				// path.sh is regenerated without this directory, but a shell that inherits it
				// (tmux, an IDE terminal) still has it: strip it explicitly with _pe_remove.
				unhandled[dir] = true
				continue
			}
			if !o.Editable || o.RootOnly || o.File == "" || o.Line <= 0 {
				unhandled[dir] = true
				continue
			}
			editable = true
			if reqs[o.File] == nil {
				reqs[o.File] = make(map[int]*lineRequest)
			}
			r := reqs[o.File][o.Line]
			if r == nil {
				r = &lineRequest{raw: o.RawStatement, kind: o.Kind, segs: make(map[string]bool)}
				reqs[o.File][o.Line] = r
			}
			r.segs[o.RawSegment] = true
			dirKeys[dir] = append(dirKeys[dir], reqKey{o.File, o.Line})
		}
		if !editable {
			unhandled[dir] = true // nothing in a user file to edit: strip through path.sh
		}
	}

	// 1. Apply in-place line edits to user rc files, verifying each one.
	failedKeys := make(map[reqKey]bool)
	editedContents := make(map[string]string)
	for _, file := range sortedKeys(reqs) {
		raw, err := os.ReadFile(file)
		if err != nil {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s: cannot read (%v); its PATH entries are removed through the managed layer instead", file, err))
			for n := range reqs[file] {
				failedKeys[reqKey{file, n}] = true
			}
			continue
		}
		before := string(raw)
		after, failed := applyLineRequests(before, reqs[file], opts.HardDelete)
		for _, n := range failed {
			failedKeys[reqKey{file, n}] = true
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s:%d no longer matches the audited statement or cannot be edited safely; left unchanged and removed through the managed layer instead", file, n))
		}
		if after == before {
			continue
		}
		if breaksSyntax(file, before, after) {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s: the planned edit would break its shell syntax; left unchanged and removed through the managed layer instead", file))
			for n := range reqs[file] {
				failedKeys[reqKey{file, n}] = true
			}
			continue
		}
		editedContents[file] = after
	}

	var removedSystemOrEval []string
	for _, dir := range dirOrder {
		needs := unhandled[dir]
		for _, k := range dirKeys[dir] {
			needs = needs || failedKeys[k]
		}
		if needs {
			removedSystemOrEval = append(removedSystemOrEval, dir)
		}
	}

	// 2. Build canonical ~/.config/ospaman/path.sh.
	managedBeforeBytes, err := os.ReadFile(managedPath)
	managedIsNew := err != nil
	managedBefore := string(managedBeforeBytes)
	previous := parseManagedRemovals(managedBefore)
	legacyPath := platform.LegacyManagedScriptPath(opts.Env)
	if legacyRaw, lerr := os.ReadFile(legacyPath); lerr == nil {
		// Removals saved by an older build must survive the move to the new script.
		previous = append(parseManagedRemovals(string(legacyRaw)), previous...)
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s was written by an older build and is no longer used once this is applied; you can delete it after opening a new shell to check.", legacyPath))
	}
	removedSystemOrEval = mergeRemovals(opts.Env, previous, removedSystemOrEval, desiredSet)
	managedAfter := renderManagedScript(persistedOrder, removedSystemOrEval)
	if managedIsNew || managedAfter != managedBefore {
		plan.Edits = append(plan.Edits, newEdit(managedPath, managedIsNew, "Update managed PATH precedence & sync layer", managedBefore, managedAfter))
	}

	// 3. Ensure every enabled target rc file sources the managed block.
	handled := make(map[string]bool)
	for _, target := range opts.TargetFiles {
		if handled[target] {
			continue
		}
		handled[target] = true
		origBytes, err := os.ReadFile(target)
		isNew := err != nil
		before := string(origBytes)
		current, edited := editedContents[target]
		if !edited {
			current = before
		}
		after := ensureManagedBlock(current)
		if isNew || after != before {
			reason := "Sync managed PATH block"
			if edited {
				reason = "Update PATH entries and sync managed block"
			}
			plan.Edits = append(plan.Edits, newEdit(target, isNew, reason, before, after))
		}
	}

	// 4. Any remaining modified sourced files (not in TargetFiles).
	for _, filePath := range sortedKeys(editedContents) {
		if handled[filePath] {
			continue
		}
		origBytes, _ := os.ReadFile(filePath)
		if before := string(origBytes); editedContents[filePath] != before {
			plan.Edits = append(plan.Edits, newEdit(filePath, false, "Remove/disable PATH entry in sourced file", before, editedContents[filePath]))
		}
	}

	return plan, nil
}

func newEdit(path string, isNew bool, reason, before, after string) FileEdit {
	target := resolveLinks(path)
	if target == path {
		target = ""
	}
	return FileEdit{
		Path:        path,
		Target:      target,
		IsNew:       isNew,
		Reason:      reason,
		Before:      before,
		After:       after,
		UnifiedDiff: ComputeUnifiedDiff(path, before, after),
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// PlanFileLineEdit creates a ChangePlan for a direct File Mode edit on a specific file and line.
//
// expected is the text the caller saw on that line; when it is not empty the edit is refused if
// the line has changed since. Edits that would turn a valid shell file into an invalid one are
// refused too.
func PlanFileLineEdit(opts SyncOptions, filePath string, lineNo int, action LineAction, newLine, expected string) (*ChangePlan, error) {
	if strings.HasPrefix(filePath, "/etc/") && opts.Env.EUid != 0 {
		return nil, fmt.Errorf("%w: sudo $EDITOR %s", ErrRootFile, filePath)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	before := string(raw)
	lines := strings.Split(before, "\n")

	if action != ActionAddLine {
		if lineNo < 1 || lineNo > len(lines) {
			return nil, fmt.Errorf("line %d out of range", lineNo)
		}
		if expected != "" && strings.TrimRight(lines[lineNo-1], "\r") != expected {
			return nil, fmt.Errorf("%w: line %d of %s is no longer what was audited", ErrChangedSincePlan, lineNo, filePath)
		}
	}

	var after string
	switch action {
	case ActionAddLine:
		if strings.HasSuffix(before, "\n") || before == "" {
			after = before + newLine + "\n"
		} else {
			after = before + "\n" + newLine + "\n"
		}
	case ActionCommentToggle:
		cur := lines[lineNo-1]
		if restored, ok := enableLine(cur); ok {
			lines[lineNo-1] = restored
		} else if trimmed := strings.TrimSpace(cur); strings.HasPrefix(trimmed, "#") {
			lines[lineNo-1] = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
		} else {
			lines[lineNo-1], _ = disableLine(cur, false)
		}
		after = strings.Join(lines, "\n")
	case ActionDelete:
		if repl, deleted := disableLine(lines[lineNo-1], true); deleted {
			lines = append(lines[:lineNo-1], lines[lineNo:]...)
		} else {
			lines[lineNo-1] = repl // inside a block: keep a no-op so the block stays valid
		}
		after = strings.Join(lines, "\n")
	case ActionReplace:
		lines[lineNo-1] = newLine
		after = strings.Join(lines, "\n")
	default:
		return nil, fmt.Errorf("unknown action: %s", action)
	}

	if breaksSyntax(filePath, before, after) {
		return nil, fmt.Errorf("%s: this edit would break the file's shell syntax; not planned", filePath)
	}

	plan := &ChangePlan{}
	if after != before {
		plan.Edits = append(plan.Edits, newEdit(filePath, false, fmt.Sprintf("File mode %s at line %d", action, lineNo), before, after))
	}

	if opts.SyncSiblingShells && action == ActionAddLine && newLine != "" {
		for _, target := range opts.TargetFiles {
			if target == filePath {
				continue
			}
			origBytes, err := os.ReadFile(target)
			if err != nil {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s: cannot read (%v); not synced", target, err))
				continue
			}
			tBefore := string(origBytes)
			if strings.Contains(tBefore, newLine) {
				continue
			}
			tAfter := strings.TrimRight(tBefore, "\n") + "\n" + newLine + "\n"
			if breaksSyntax(target, tBefore, tAfter) {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s: the added line is not valid in this shell; not synced", target))
				continue
			}
			plan.Edits = append(plan.Edits, newEdit(target, false, "Sync added PATH statement to sibling shell rc", tBefore, tAfter))
		}
	}

	return plan, nil
}
