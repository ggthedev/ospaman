package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

func isSymlink(t *testing.T, p string) bool {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode()&os.ModeSymlink != 0
}

// ISS-005: a symlinked rc file stays a symlink, through apply and restore.
func TestApplyAndRestoreFollowSymlinkedRCFile(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	real := filepath.Join(home, "dotfiles", "zshrc")
	writeFile(t, real, "# mine\n")
	rc := filepath.Join(home, ".zshrc")
	if err := os.Symlink(real, rc); err != nil {
		t.Fatal(err)
	}

	plan := &ChangePlan{Edits: []FileEdit{newEdit(rc, false, "test", "# mine\n", "# mine\nnew\n")}}
	if plan.Edits[0].Target != real {
		t.Fatalf("edit should record the resolved target, got %q", plan.Edits[0].Target)
	}
	rec, err := ApplyPlan(env, plan)
	if err != nil {
		t.Fatal(err)
	}
	if !isSymlink(t, rc) {
		t.Fatal("apply replaced the symlink with a regular file")
	}
	if got := readFile(t, real); got != "# mine\nnew\n" {
		t.Fatalf("dotfiles target not updated: %q", got)
	}

	if _, err := RestoreBackup(env, rec.ID); err != nil {
		t.Fatal(err)
	}
	if !isSymlink(t, rc) {
		t.Fatal("restore replaced the symlink with a regular file")
	}
	if got := readFile(t, real); got != "# mine\n" {
		t.Fatalf("dotfiles target not restored: %q", got)
	}
}

func TestApplyFollowsChainedAndRelativeSymlinks(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	writeFile(t, filepath.Join(home, "dot", "real"), "a\n")
	if err := os.Symlink("real", filepath.Join(home, "dot", "hop")); err != nil {
		t.Fatal(err)
	}
	rc := filepath.Join(home, ".zshrc")
	if err := os.Symlink("dot/hop", rc); err != nil {
		t.Fatal(err)
	}
	plan := &ChangePlan{Edits: []FileEdit{newEdit(rc, false, "t", "a\n", "b\n")}}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	if !isSymlink(t, rc) || readFile(t, filepath.Join(home, "dot", "real")) != "b\n" {
		t.Fatal("chained relative symlink not followed")
	}
}

// REC-003: refuse to apply when a file changed between plan and apply.
func TestApplyRefusesWhenFileChangedSincePlan(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	a, b := filepath.Join(home, "a"), filepath.Join(home, "b")
	writeFile(t, a, "one\n")
	writeFile(t, b, "two\n")
	plan := &ChangePlan{Edits: []FileEdit{
		newEdit(a, false, "t", "one\n", "ONE\n"),
		newEdit(b, false, "t", "two\n", "TWO\n"),
	}}
	writeFile(t, b, "two edited by user\n")

	rec, err := ApplyPlan(env, plan)
	if err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Fatalf("expected a 'changed since' error, got %v (rec=%v)", err, rec)
	}
	if readFile(t, a) != "one\n" || readFile(t, b) != "two edited by user\n" {
		t.Fatal("files were modified despite the refusal")
	}
	if backups, _ := ListBackups(env); len(backups) != 0 {
		t.Fatal("a refused apply should not leave a backup behind")
	}
}

func TestApplyRefusesToOverwriteNewFileThatAppeared(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	p := filepath.Join(home, ".zshrc")
	plan := &ChangePlan{Edits: []FileEdit{newEdit(p, true, "t", "", "x\n")}}
	writeFile(t, p, "created meanwhile\n")
	if _, err := ApplyPlan(env, plan); err == nil {
		t.Fatal("expected refusal")
	}
	if readFile(t, p) != "created meanwhile\n" {
		t.Fatal("file overwritten")
	}
}

// ISS-016: a failed multi-file apply is rolled back and names its backup.
func TestFailedApplyRollsBackEarlierFiles(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	a := filepath.Join(home, "a")
	writeFile(t, a, "one\n")
	blocker := filepath.Join(home, "blocker")
	writeFile(t, blocker, "i am a file")
	bad := filepath.Join(blocker, "child") // parent is a regular file, so this cannot be created

	plan := &ChangePlan{Edits: []FileEdit{
		newEdit(a, false, "t", "one\n", "ONE\n"),
		newEdit(bad, true, "t", "", "x\n"),
	}}
	rec, err := ApplyPlan(env, plan)
	if err == nil {
		t.Fatal("expected an error")
	}
	if rec == nil || !strings.Contains(err.Error(), rec.ID) {
		t.Fatalf("error should name the backup id; err=%v rec=%v", err, rec)
	}
	if got := readFile(t, a); got != "one\n" {
		t.Fatalf("first file not rolled back: %q", got)
	}
}

// ISS-016: restoring must not destroy later manual edits.
func TestRestoreSnapshotsCurrentFilesFirst(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	p := filepath.Join(home, ".zshrc")
	writeFile(t, p, "v1\n")
	rec, err := ApplyPlan(env, &ChangePlan{Edits: []FileEdit{newEdit(p, false, "t", "v1\n", "v2\n")}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, p, "v3 manual edit\n")

	snapID, err := RestoreBackup(env, rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if readFile(t, p) != "v1\n" {
		t.Fatal("restore did not restore")
	}
	if snapID == "" || snapID == rec.ID {
		t.Fatalf("expected a new snapshot id, got %q", snapID)
	}
	if _, err := RestoreBackup(env, snapID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, p) != "v3 manual edit\n" {
		t.Fatalf("manual edit not recoverable from the snapshot: %q", readFile(t, p))
	}
}

func TestBackupIDsAreUniqueEvenWithinOneMillisecond(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	p := filepath.Join(home, "f")
	writeFile(t, p, "0\n")
	seen := map[string]bool{}
	before := "0\n"
	for i := 1; i <= 25; i++ {
		after := strings.Repeat("x", i) + "\n"
		rec, err := ApplyPlan(env, &ChangePlan{Edits: []FileEdit{newEdit(p, false, "t", before, after)}})
		if err != nil {
			t.Fatal(err)
		}
		if seen[rec.ID] {
			t.Fatalf("duplicate backup id %s", rec.ID)
		}
		seen[rec.ID] = true
		before = after
	}
}

// ISS-031
func TestRestoreRejectsMalformedIDs(t *testing.T) {
	env := testEnv(t.TempDir(), "zsh")
	for _, id := range []string{"", "..", "../../etc", "20260101-010101.000/..", "latest", "2026"} {
		if _, err := RestoreBackup(env, id); err == nil || !strings.Contains(err.Error(), "invalid backup id") {
			t.Errorf("id %q: err=%v", id, err)
		}
	}
}

func TestPlanRecordsSymlinkTargetInEdit(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	real := filepath.Join(home, "dotfiles", "zshrc")
	writeFile(t, real, "export PATH=\"/opt/old:$PATH\"\n")
	rc := filepath.Join(home, ".zshrc")
	if err := os.Symlink(real, rc); err != nil {
		t.Fatal(err)
	}
	rep := runAudit(env, "/opt/old")
	plan, err := PlanDirectOrder(SyncOptions{Env: env, TargetFiles: []string{rc}}, []audit.PathEntry{}, rep)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range plan.Edits {
		if e.Path == rc && e.Target != real {
			t.Fatalf("Target = %q, want %q", e.Target, real)
		}
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	if !isSymlink(t, rc) {
		t.Fatal("link lost")
	}
	_ = platform.ManagedScriptPath(env)
}
