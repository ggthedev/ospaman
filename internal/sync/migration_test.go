package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/platform"
)

// Development builds were called "patheditor" and kept their state under that name. A user who
// ran one has a managed block in their rc files, a path.sh, backups and disabled-line markers.
// The first apply with the renamed tool must carry all of that over without losing the saved
// directories or leaving two managed blocks behind.

const legacyBlock = "# >>> patheditor managed >>>\n" +
	"[ -f \"$HOME/.config/patheditor/path.sh\" ] && . \"$HOME/.config/patheditor/path.sh\"\n" +
	"# <<< patheditor managed <<<\n"

func legacyScriptPath(home string) string {
	return filepath.Join(home, ".config", "patheditor", "path.sh")
}

func countOccurrences(s, sub string) int { return strings.Count(s, sub) }

func TestMigrationReplacesLegacyBlockAndKeepsSavedDirectories(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	rc := filepath.Join(home, ".zshrc")
	writeFile(t, rc, "alias keep='ls'\n\n"+legacyBlock)
	// Call lines are emitted last-first, so /opt/a ends up first in PATH.
	writeFile(t, legacyScriptPath(home), "_pe_remove \"/opt/gone\"\n\n_pe_prepend \"/opt/b\"\n_pe_prepend \"/opt/a\"\n")
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}

	rep := runAudit(env, "/opt/a", "/opt/b", "/usr/bin")
	for _, e := range rep.Entries {
		if (e.ExpandedDir == "/opt/a" || e.ExpandedDir == "/opt/b") && e.IsRuntimeOnly {
			t.Fatalf("%s from the legacy path.sh was treated as session-only and would not be saved", e.ExpandedDir)
		}
	}

	plan, err := PlanDirectOrder(opts, rep.Entries, rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}

	got := readFile(t, rc)
	if strings.Contains(got, "patheditor") {
		t.Fatalf("legacy block left behind:\n%s", got)
	}
	if countOccurrences(got, managedBegin) != 1 || !strings.Contains(got, "alias keep='ls'") {
		t.Fatalf("expected exactly one new block and the user's line kept:\n%s", got)
	}
	if !strings.Contains(got, ".config/ospaman/path.sh") {
		t.Fatalf("block does not source the new script:\n%s", got)
	}

	script := readFile(t, platform.ManagedScriptPath(env))
	if removals := parseManagedRemovals(script); len(removals) != 1 || removals[0] != "/opt/gone" {
		t.Fatalf("removal from the legacy script not carried forward: %q\n%s", removals, script)
	}
	for _, sh := range installedShells(t) {
		out := sh.runIn(t, home, "/usr/bin:/opt/gone:/opt/b", `. "$HOME/.config/ospaman/path.sh"; printf %s "$PATH"`)
		if out != "/opt/a:/opt/b:/usr/bin" {
			t.Errorf("%s: PATH = %q, want the saved order /opt/a:/opt/b:/usr/bin", sh.name, out)
		}
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, "\n"), "patheditor/path.sh") {
		t.Fatalf("expected a warning that the old path.sh is no longer used, got %q", plan.Warnings)
	}
}

func TestEnsureManagedBlockHandlesLegacyAndCurrentBlocks(t *testing.T) {
	current := managedBegin + "\n[ -f \"$HOME/.config/ospaman/path.sh\" ] && . \"$HOME/.config/ospaman/path.sh\"\n" + managedEnd

	both := ensureManagedBlock("a=1\n" + legacyBlock + "b=2\n" + current + "\n")
	if strings.Contains(both, "patheditor") || countOccurrences(both, managedBegin) != 1 {
		t.Fatalf("expected one current block and no legacy block:\n%s", both)
	}
	if !strings.Contains(both, "a=1") || !strings.Contains(both, "b=2") {
		t.Fatalf("user lines lost:\n%s", both)
	}
	if again := ensureManagedBlock(both); again != both {
		t.Fatalf("not idempotent:\n%s\n---\n%s", both, again)
	}

	onlyLegacy := ensureManagedBlock("a=1\n\n" + legacyBlock + "tail=1\n")
	if strings.Contains(onlyLegacy, "patheditor") || !strings.Contains(onlyLegacy, "tail=1") {
		t.Fatalf("legacy block not replaced in place:\n%s", onlyLegacy)
	}
	if strings.Index(onlyLegacy, managedBegin) > strings.Index(onlyLegacy, "tail=1") {
		t.Fatalf("block should keep its position:\n%s", onlyLegacy)
	}
}

func TestLegacyDisabledLinesCanBeReEnabled(t *testing.T) {
	cases := map[string]string{
		"# [patheditor disabled] export PATH=\"/a:$PATH\"":     "export PATH=\"/a:$PATH\"",
		"  : # [patheditor disabled] export PATH=\"/a:$PATH\"": "  export PATH=\"/a:$PATH\"",
		"# [ospaman disabled] export PATH=\"/a:$PATH\"":        "export PATH=\"/a:$PATH\"",
	}
	for in, want := range cases {
		got, ok := enableLine(in)
		if !ok || got != want {
			t.Errorf("enableLine(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	disabled, _ := disableLine(`export PATH="/a:$PATH"`, false)
	if !strings.Contains(disabled, "[ospaman disabled]") {
		t.Fatalf("new disables must use the new marker: %q", disabled)
	}
}

func TestBackupsFromBeforeTheRenameCanBeListedAndRestored(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	p := filepath.Join(home, ".zshrc")
	writeFile(t, p, "v1\n")
	rec, err := ApplyPlan(env, &ChangePlan{Edits: []FileEdit{newEdit(p, false, "t", "v1\n", "v2\n")}})
	if err != nil {
		t.Fatal(err)
	}
	// Move the backup to where an older build would have stored it.
	legacyRoot := filepath.Join(home, ".local", "state", "patheditor", "backups")
	if err := os.MkdirAll(legacyRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(platform.BackupRootDir(env), rec.ID), filepath.Join(legacyRoot, rec.ID)); err != nil {
		t.Fatal(err)
	}

	list, err := ListBackups(env)
	if err != nil || len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("legacy backup not listed: %v err=%v", list, err)
	}
	if _, err := RestoreBackup(env, rec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, p) != "v1\n" {
		t.Fatalf("legacy backup not restored: %q", readFile(t, p))
	}
}
