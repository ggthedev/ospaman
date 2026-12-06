package audit

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ggthedev/ospaman/internal/platform"
)

// Options configures how RunAudit inspects $PATH and startup files.
type Options struct {
	Env         platform.Environment
	LivePath    string
	EnableTrace bool
	CheckDrift  bool
}

// RunAudit performs a full hybrid audit of the current $PATH, shell startup
// files, directory health, binary shadowing collisions, and optional zsh/bash drift.
func RunAudit(ctx context.Context, opts Options) AuditReport {
	env := opts.Env
	if env.OS == "" {
		env = platform.CurrentEnv()
	}

	files := platform.DiscoverStartupFiles(env, env.ActiveShell)
	// Ensure managed path.sh is also parsed if it exists.
	// The current managed script, and the one an older build wrote: both are generated, and the
	// legacy one is still sourced until the first apply converts the rc files.
	for _, managedPath := range []string{platform.ManagedScriptPath(env), platform.LegacyManagedScriptPath(env)} {
		if info, err := os.Stat(managedPath); err == nil && !info.IsDir() {
			files = append(files, platform.StartupFile{
				Path:     managedPath,
				Shell:    env.ActiveShell,
				Order:    len(files) + 1,
				Kind:     platform.KindManaged,
				IsSystem: false,
				RootOnly: false,
				Exists:   true,
				Writable: true,
			})
		}
	}

	fileReports := ParseStartupFiles(env, files)

	// Index static origins by expanded directory.
	originMap := make(map[string][]Origin)
	for _, fr := range fileReports {
		for _, o := range fr.Origins {
			key := filepath.Clean(o.ExpandedDir)
			originMap[key] = append(originMap[key], o)
		}
	}

	traceStatus := TraceSkipped
	var tracedPath []string
	var traceWarnings []string
	if opts.EnableTrace {
		tr := RunShellTrace(ctx, env, env.ActiveShell)
		traceStatus = tr.Status
		tracedPath = tr.ShellPath
		switch {
		case tr.Status == TraceTimedOut:
			traceWarnings = append(traceWarnings, "Shell trace timed out after 2s (a startup file may be slow or waiting for input); origins come from static parsing only.")
		case tr.Status == TraceFailed:
			traceWarnings = append(traceWarnings, "Shell trace failed; origins come from static parsing only.")
		case !tr.Traced:
			traceWarnings = append(traceWarnings, "Shell trace captured the final $PATH but no file/line information from "+env.ActiveShell+"; origins come from static parsing only.")
		}
		for _, o := range tr.Origins {
			if platform.IsManagedScript(env, o.File) {
				continue // path.sh is read statically; its helper lines are not user statements
			}
			key := filepath.Clean(o.ExpandedDir)
			if !hasOriginFromFile(originMap[key], o.File, o.Line) {
				originMap[key] = append(originMap[key], o)
			}
		}
	}

	liveRaw := opts.LivePath
	if liveRaw == "" {
		liveRaw = os.Getenv("PATH")
	}
	liveSegments := splitNonEmptyPath(liveRaw)

	// Determine configured shell PATH set for [runtime] detection.
	configuredSet := make(map[string]bool)
	for dir := range originMap {
		configuredSet[dir] = true
	}
	for _, p := range tracedPath {
		configuredSet[filepath.Clean(p)] = true
	}

	seen := make(map[string]bool)
	entries := make([]PathEntry, 0, len(liveSegments))
	for idx, seg := range liveSegments {
		clean := filepath.Clean(seg)
		isDup := seen[clean]
		seen[clean] = true

		origins := originMap[clean]
		isRuntime := false
		if len(origins) == 0 && (len(configuredSet) > 0 && !configuredSet[clean]) {
			isRuntime = true
			origins = []Origin{{
				Kind:        OriginRuntime,
				Op:          OpPrepend,
				RawSegment:  platform.ToPortableHome(seg, env.HomeDir),
				ExpandedDir: seg,
				Note:        "session-only (venv/direnv/manual)",
			}}
		}

		status, execCount, symTarget := inspectDir(seg, isDup, isRuntime)
		entries = append(entries, PathEntry{
			Index:         idx + 1,
			RawDir:        platform.ToPortableHome(seg, env.HomeDir),
			ExpandedDir:   seg,
			Origins:       origins,
			Status:        status,
			IsDuplicate:   isDup,
			IsRuntimeOnly: isRuntime,
			SymlinkTarget: symTarget,
			ExecCount:     execCount,
		})
	}

	collisions := findShadowCollisions(entries)

	var drift ShellDrift
	if opts.CheckDrift {
		drift = computeShellDrift(ctx, env, opts.EnableTrace)
	}

	warnings := append(traceWarnings, buildWarnings(env, entries, fileReports)...)

	return AuditReport{
		OS:          env.OS,
		ActiveShell: env.ActiveShell,
		TraceStatus: traceStatus,
		Entries:     entries,
		Files:       fileReports,
		Collisions:  collisions,
		Drift:       drift,
		Warnings:    warnings,
	}
}

func hasOriginFromFile(existing []Origin, file string, line int) bool {
	for _, o := range existing {
		if o.File == file && o.Line == line {
			return true
		}
	}
	return false
}

// isExecutableEntry reports whether a directory entry is, or links to, an executable
// regular file. Symlinks are followed, so a dangling link or a link to a directory
// is not a command.
func isExecutableEntry(dir string, item os.DirEntry) bool {
	fi, err := os.Stat(filepath.Join(dir, item.Name()))
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

func inspectDir(dir string, isDup, isRuntime bool) (EntryStatus, int, string) {
	var symTarget string
	if linfo, err := os.Lstat(dir); err == nil && linfo.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(dir); err == nil {
			symTarget = target
		}
	}

	info, err := os.Stat(dir)
	if err != nil {
		if os.IsPermission(err) {
			return StatusNoPerm, 0, symTarget
		}
		return StatusMissing, 0, symTarget
	}
	if !info.IsDir() {
		return StatusNotDir, 0, symTarget
	}

	execCount := 0
	if items, err := os.ReadDir(dir); err == nil {
		for _, item := range items {
			if isExecutableEntry(dir, item) {
				execCount++
			}
		}
	}

	if isDup {
		return StatusDuplicate, execCount, symTarget
	}
	if isRuntime {
		return StatusRuntimeOnly, execCount, symTarget
	}
	return StatusOK, execCount, symTarget
}

func findShadowCollisions(entries []PathEntry) []ShadowCollision {
	cmdDirs := make(map[string][]string)
	for _, e := range entries {
		if e.IsDuplicate || (e.Status != StatusOK && e.Status != StatusRuntimeOnly) {
			continue
		}
		items, err := os.ReadDir(e.ExpandedDir)
		if err != nil {
			continue
		}
		for _, item := range items {
			if isExecutableEntry(e.ExpandedDir, item) {
				name := item.Name()
				cmdDirs[name] = append(cmdDirs[name], e.ExpandedDir)
			}
		}
	}

	var collisions []ShadowCollision
	for name, dirs := range cmdDirs {
		if len(dirs) > 1 {
			collisions = append(collisions, ShadowCollision{
				CommandName:  name,
				WinnerDir:    dirs[0],
				ShadowedDirs: dirs[1:],
			})
		}
	}
	sort.Slice(collisions, func(i, j int) bool {
		return collisions[i].CommandName < collisions[j].CommandName
	})
	return collisions
}

func computeShellDrift(ctx context.Context, env platform.Environment, enableTrace bool) ShellDrift {
	if !enableTrace {
		return ShellDrift{}
	}
	zshRes := RunShellTrace(ctx, env, "zsh")
	bashRes := RunShellTrace(ctx, env, "bash")
	if zshRes.Status != TraceOK || bashRes.Status != TraceOK {
		return ShellDrift{}
	}
	zshSet := make(map[string]bool)
	bashSet := make(map[string]bool)
	for _, p := range zshRes.ShellPath {
		zshSet[filepath.Clean(p)] = true
	}
	for _, p := range bashRes.ShellPath {
		bashSet[filepath.Clean(p)] = true
	}

	var drift ShellDrift
	for _, p := range zshRes.ShellPath {
		c := filepath.Clean(p)
		if !bashSet[c] {
			drift.OnlyInZsh = append(drift.OnlyInZsh, p)
		}
	}
	for _, p := range bashRes.ShellPath {
		c := filepath.Clean(p)
		if !zshSet[c] {
			drift.OnlyInBash = append(drift.OnlyInBash, p)
		}
	}
	return drift
}

func buildWarnings(env platform.Environment, entries []PathEntry, files []FileReport) []string {
	var warnings []string
	if env.OS == "darwin" && env.ActiveShell == "zsh" {
		for _, fr := range files {
			if strings.HasSuffix(fr.File.Path, ".zshenv") && len(fr.Origins) > 0 {
				warnings = append(warnings, "~/.zshenv sets PATH before macOS /etc/zprofile path_helper; entries may be reordered.")
				break
			}
		}
	}
	dupCount := 0
	missCount := 0
	for _, e := range entries {
		if e.IsDuplicate {
			dupCount++
		}
		if e.Status == StatusMissing {
			missCount++
		}
	}
	if dupCount > 0 {
		warnings = append(warnings, "Duplicate directories detected in $PATH.")
	}
	if missCount > 0 {
		warnings = append(warnings, "One or more $PATH directories do not exist on disk.")
	}
	return warnings
}
