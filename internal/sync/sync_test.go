package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

func TestPlanDirectOrderAndBackupRestore(t *testing.T) {
	home := t.TempDir()
	zshrc := filepath.Join(home, ".zshrc")
	bashrc := filepath.Join(home, ".bashrc")

	origZsh := "export PATH=\"$HOME/bin:$PATH\"\nexport PATH=\"$HOME/old:$PATH\"\n"
	origBash := "export PATH=\"$HOME/bin:$PATH\"\n"
	if err := os.WriteFile(zshrc, []byte(origZsh), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bashrc, []byte(origBash), 0o644); err != nil {
		t.Fatal(err)
	}

	env := platform.Environment{
		OS:          "darwin",
		HomeDir:     home,
		ActiveShell: "zsh",
		EUid:        1000,
	}

	report := audit.AuditReport{
		Entries: []audit.PathEntry{
			{
				Index:       1,
				ExpandedDir: filepath.Join(home, "bin"),
				Origins: []audit.Origin{{
					File:         zshrc,
					Line:         1,
					RawStatement: `export PATH="$HOME/bin:$PATH"`,
					RawSegment:   "$HOME/bin",
					Editable:     true,
					SegmentCount: 1,
				}},
			},
			{
				Index:       2,
				ExpandedDir: filepath.Join(home, "old"),
				Origins: []audit.Origin{{
					File:         zshrc,
					Line:         2,
					RawStatement: `export PATH="$HOME/old:$PATH"`,
					RawSegment:   "$HOME/old",
					Editable:     true,
					SegmentCount: 1,
				}},
			},
		},
	}

	// Desired: remove $HOME/old, add $HOME/tools first, keep $HOME/bin second, ignore runtime venv.
	desired := []audit.PathEntry{
		{ExpandedDir: filepath.Join(home, "tools")},
		{ExpandedDir: filepath.Join(home, "bin")},
		{ExpandedDir: "/tmp/venv/bin", IsRuntimeOnly: true},
	}

	opts := SyncOptions{
		Env:         env,
		TargetFiles: []string{zshrc, bashrc},
	}
	plan, err := PlanDirectOrder(opts, desired, report)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Edits) < 3 {
		t.Fatalf("expected edits for path.sh, .zshrc, .bashrc; got %d", len(plan.Edits))
	}

	rec, err := ApplyPlan(env, plan)
	if err != nil {
		t.Fatal(err)
	}

	// Verify .zshrc commented out $HOME/old and added managed block.
	zshAfter, _ := os.ReadFile(zshrc)
	if !strings.Contains(string(zshAfter), `# [ospaman disabled] export PATH="$HOME/old:$PATH"`) {
		t.Errorf("expected disabled comment in .zshrc, got:\n%s", zshAfter)
	}
	if !strings.Contains(string(zshAfter), managedBegin) {
		t.Errorf("expected managed block in .zshrc")
	}

	// Verify .bashrc also got managed block synced.
	bashAfter, _ := os.ReadFile(bashrc)
	if !strings.Contains(string(bashAfter), managedBegin) {
		t.Errorf("expected managed block in .bashrc")
	}

	// Verify path.sh keeps a leading $HOME expandable (rest single-quoted) and does NOT persist runtime venv.
	managedAfter, _ := os.ReadFile(platform.ManagedScriptPath(env))
	if !strings.Contains(string(managedAfter), `_pe_prepend "$HOME"'/tools'`) || strings.Contains(string(managedAfter), "/tmp/venv/bin") {
		t.Errorf("unexpected path.sh content:\n%s", managedAfter)
	}

	// Verify backup list & restore.
	backups, err := ListBackups(env)
	if err != nil || len(backups) != 1 {
		t.Fatalf("expected 1 backup, got %d (err=%v)", len(backups), err)
	}
	if _, err := RestoreBackup(env, rec.ID); err != nil {
		t.Fatal(err)
	}
	zshRestored, _ := os.ReadFile(zshrc)
	if string(zshRestored) != origZsh {
		t.Errorf("expected restored .zshrc to match original, got:\n%s", zshRestored)
	}
}
