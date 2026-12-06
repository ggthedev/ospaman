package sync

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/ggthedev/ospaman/internal/platform"
	"github.com/pmezard/go-difflib/difflib"
)

// BackupFileEntry records the original state of one file before applying edits.
type BackupFileEntry struct {
	OriginalPath string `json:"original_path"`
	ResolvedPath string `json:"resolved_path,omitempty"` // set when OriginalPath is a symlink
	BackupFile   string `json:"backup_file,omitempty"`
	Existed      bool   `json:"existed"`
	Mode         uint32 `json:"mode"`
}

// BackupRecord is the manifest saved for each ApplyPlan transaction.
type BackupRecord struct {
	ID        string            `json:"id"`
	Timestamp string            `json:"timestamp"`
	Dir       string            `json:"dir"`
	Files     []BackupFileEntry `json:"files"`
}

// backupIDPattern is the only shape of ID that createBackup generates.
var backupIDPattern = regexp.MustCompile(`^\d{8}-\d{6}\.\d{3}$`)

// ComputeUnifiedDiff renders a unified diff between before and after contents.
func ComputeUnifiedDiff(path, before, after string) string {
	ud := difflib.UnifiedDiff{
		A:        difflib.SplitLines(before),
		B:        difflib.SplitLines(after),
		FromFile: "a/" + filepath.Base(path),
		ToFile:   "b/" + filepath.Base(path),
		Context:  3,
	}
	text, err := difflib.GetUnifiedDiffString(ud)
	if err != nil {
		return ""
	}
	return text
}

// ErrChangedSincePlan is returned when a file no longer matches what the plan was built from.
var ErrChangedSincePlan = errors.New("file changed since the plan was made")

// ApplyPlan backs up all affected files and writes the planned edits atomically.
//
// Nothing is written unless every file still matches the content the plan was
// built from. If a write fails midway, the files already written are put back
// and the returned error names the backup.
func ApplyPlan(env platform.Environment, plan *ChangePlan) (*BackupRecord, error) {
	if plan == nil || len(plan.Edits) == 0 {
		return nil, nil
	}

	for _, edit := range plan.Edits {
		cur, err := os.ReadFile(resolveLinks(edit.Path))
		switch {
		case err == nil && (edit.IsNew && len(cur) > 0 || !edit.IsNew && string(cur) != edit.Before):
			return nil, fmt.Errorf("%w: %s (re-run the audit and plan again)", ErrChangedSincePlan, edit.Path)
		case err != nil && !edit.IsNew:
			return nil, fmt.Errorf("%w: %s cannot be read (%v)", ErrChangedSincePlan, edit.Path, err)
		}
	}

	rec, err := createBackup(env, plan.Edits)
	if err != nil {
		return nil, err
	}

	var written []FileEdit
	for _, edit := range plan.Edits {
		mode := os.FileMode(0o644)
		if edit.Path == platform.ManagedScriptPath(env) {
			mode = 0o755
		} else if info, err := os.Stat(edit.Path); err == nil {
			mode = info.Mode().Perm()
		}
		if err := atomicWriteFile(edit.Path, []byte(edit.After), mode); err != nil {
			rolled := rollback(written)
			return rec, fmt.Errorf("write %s: %w (rolled back %d file(s); backup %s)", edit.Path, err, rolled, rec.ID)
		}
		written = append(written, edit)
	}

	return rec, nil
}

// rollback puts back every edit that was already written, newest first.
func rollback(written []FileEdit) int {
	n := 0
	for i := len(written) - 1; i >= 0; i-- {
		e := written[i]
		var err error
		if e.IsNew {
			err = os.Remove(resolveLinks(e.Path))
		} else {
			err = atomicWriteFile(e.Path, []byte(e.Before), modeOf(e.Path))
		}
		if err == nil {
			n++
		}
	}
	return n
}

func modeOf(path string) os.FileMode {
	if info, err := os.Stat(path); err == nil {
		return info.Mode().Perm()
	}
	return 0o644
}

// createBackup saves the Before content of each edit under a fresh, unique ID.
func createBackup(env platform.Environment, edits []FileEdit) (*BackupRecord, error) {
	root := platform.BackupRootDir(env)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}
	now := time.Now().UTC()
	var id, backupDir string
	for {
		id = now.Format("20060102-150405.000")
		backupDir = filepath.Join(root, id)
		err := os.Mkdir(backupDir, 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create backup dir: %w", err)
		}
		now = now.Add(time.Millisecond) // same-millisecond collision: never reuse a backup
	}

	rec := &BackupRecord{ID: id, Timestamp: now.Format(time.RFC3339), Dir: backupDir}
	for idx, edit := range edits {
		entry := BackupFileEntry{OriginalPath: edit.Path, Existed: !edit.IsNew, Mode: 0o644}
		if resolved := resolveLinks(edit.Path); resolved != edit.Path {
			entry.ResolvedPath = resolved
		}
		if info, err := os.Stat(edit.Path); err == nil {
			entry.Existed = true
			entry.Mode = uint32(info.Mode().Perm())
			bName := fmt.Sprintf("%02d-%s.bak", idx, filepath.Base(edit.Path))
			if err := os.WriteFile(filepath.Join(backupDir, bName), []byte(edit.Before), 0o600); err != nil {
				return nil, fmt.Errorf("write backup for %s: %w", edit.Path, err)
			}
			entry.BackupFile = bName
		}
		rec.Files = append(rec.Files, entry)
	}

	manifestBytes, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(backupDir, "manifest.json"), manifestBytes, 0o600); err != nil {
		return nil, err
	}
	return rec, nil
}

// backupRoots lists where backups may live: the current directory and the one older builds used.
func backupRoots(env platform.Environment) []string {
	return []string{platform.BackupRootDir(env), platform.LegacyBackupRootDir(env)}
}

// ListBackups returns all saved backup manifests sorted newest-first, including those written
// by builds from before the rename.
func ListBackups(env platform.Environment) ([]BackupRecord, error) {
	var out []BackupRecord
	seen := make(map[string]bool)
	for _, root := range backupRoots(env) {
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() || seen[e.Name()] {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, e.Name(), "manifest.json"))
			if err != nil {
				continue
			}
			var rec BackupRecord
			if err := json.Unmarshal(data, &rec); err == nil {
				seen[e.Name()] = true
				out = append(out, rec)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// backupDir finds the directory of a backup in either root.
func backupDir(env platform.Environment, id string) string {
	for _, root := range backupRoots(env) {
		dir := filepath.Join(root, id)
		if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
			return dir
		}
	}
	return filepath.Join(platform.BackupRootDir(env), id)
}

// RestoreBackup rolls back files to the snapshot identified by backupID.
//
// The files about to be overwritten are first saved as a new backup, whose ID is
// returned, so a restore never destroys edits made after the original apply.
func RestoreBackup(env platform.Environment, backupID string) (snapshotID string, err error) {
	if !backupIDPattern.MatchString(backupID) {
		return "", fmt.Errorf("invalid backup id %q (expected YYYYMMDD-HHMMSS.mmm)", backupID)
	}
	bDir := backupDir(env, backupID)
	data, err := os.ReadFile(filepath.Join(bDir, "manifest.json"))
	if err != nil {
		return "", fmt.Errorf("read backup %s: %w", backupID, err)
	}
	var rec BackupRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return "", err
	}

	contents := make([][]byte, len(rec.Files))
	var current []FileEdit
	for i, f := range rec.Files {
		if f.Existed {
			bak, err := os.ReadFile(filepath.Join(bDir, f.BackupFile))
			if err != nil {
				return "", fmt.Errorf("read backup file %s: %w", f.BackupFile, err)
			}
			contents[i] = bak
		}
		cur, readErr := os.ReadFile(resolveLinks(f.OriginalPath))
		current = append(current, FileEdit{Path: f.OriginalPath, IsNew: readErr != nil, Before: string(cur)})
	}
	snap, err := createBackup(env, current)
	if err != nil {
		return "", fmt.Errorf("save current files before restoring: %w", err)
	}

	for i, f := range rec.Files {
		if !f.Existed {
			_ = os.Remove(f.OriginalPath)
			continue
		}
		if err := atomicWriteFile(f.OriginalPath, contents[i], os.FileMode(f.Mode)); err != nil {
			return snap.ID, fmt.Errorf("restore %s: %w (current files were saved as backup %s)", f.OriginalPath, err, snap.ID)
		}
	}
	return snap.ID, nil
}

// resolveLinks follows symlinks (including dangling and relative chains) so a
// write lands in the link's target instead of replacing the link.
func resolveLinks(path string) string {
	cur := path
	for range 40 {
		fi, err := os.Lstat(cur)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return cur
		}
		target, err := os.Readlink(cur)
		if err != nil {
			return cur
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cur), target)
		}
		cur = target
	}
	return path
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	path = resolveLinks(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ospaman-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
