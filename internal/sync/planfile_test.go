package sync

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func applyEdit(t *testing.T, opts SyncOptions, file string, line int, action LineAction, newLine, expected string) (*ChangePlan, error) {
	t.Helper()
	plan, err := PlanFileLineEdit(opts, file, line, action, newLine, expected)
	if err != nil {
		return nil, err
	}
	if _, err := ApplyPlan(opts.Env, plan); err != nil {
		t.Fatal(err)
	}
	return plan, nil
}

func TestFileModeCommentToggleRoundTrips(t *testing.T) {
	for _, original := range []string{
		"export PATH=\"/opt/a:$PATH\"\nalias x=y\n",
		"if true; then\n  export PATH=\"/opt/a:$PATH\"\nfi\n",
	} {
		env, rc, opts := newRC(t, original)
		line, expected := 1, `export PATH="/opt/a:$PATH"`
		if strings.HasPrefix(original, "if") {
			line, expected = 2, `  export PATH="/opt/a:$PATH"`
		}
		if _, err := applyEdit(t, opts, rc, line, ActionCommentToggle, "", expected); err != nil {
			t.Fatal(err)
		}
		if !syntaxOK(t, "zsh", rc) || !syntaxOK(t, "bash", rc) {
			t.Fatalf("disabled file has invalid syntax:\n%s", readFile(t, rc))
		}
		disabled := strings.Split(readFile(t, rc), "\n")[line-1]
		if !strings.Contains(disabled, "[ospaman disabled]") {
			t.Fatalf("line not disabled: %q", disabled)
		}
		if _, err := applyEdit(t, opts, rc, line, ActionCommentToggle, "", disabled); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, rc); got != original {
			t.Fatalf("round trip changed the file:\n%s\nwant:\n%s", got, original)
		}
		_ = env
	}
}

func TestFileModeDeleteReplaceAdd(t *testing.T) {
	_, rc, opts := newRC(t, "a=1\nexport PATH=\"/opt/a:$PATH\"\nb=2\n")
	if _, err := applyEdit(t, opts, rc, 2, ActionReplace, `export PATH="/opt/z:$PATH"`, `export PATH="/opt/a:$PATH"`); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, rc); got != "a=1\nexport PATH=\"/opt/z:$PATH\"\nb=2\n" {
		t.Fatalf("replace: %q", got)
	}
	if _, err := applyEdit(t, opts, rc, 2, ActionDelete, "", `export PATH="/opt/z:$PATH"`); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, rc); got != "a=1\nb=2\n" {
		t.Fatalf("delete: %q", got)
	}
	if _, err := applyEdit(t, opts, rc, 0, ActionAddLine, `export PATH="/opt/n:$PATH"`, ""); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, rc); got != "a=1\nb=2\nexport PATH=\"/opt/n:$PATH\"\n" {
		t.Fatalf("add: %q", got)
	}
}

func TestFileModeDeleteOfIndentedLineKeepsBlockValid(t *testing.T) {
	_, rc, opts := newRC(t, "if true; then\n  export PATH=\"/opt/a:$PATH\"\nfi\n")
	if _, err := applyEdit(t, opts, rc, 2, ActionDelete, "", `  export PATH="/opt/a:$PATH"`); err != nil {
		t.Fatal(err)
	}
	if !syntaxOK(t, "bash", rc) {
		t.Fatalf("invalid:\n%s", readFile(t, rc))
	}
}

func TestFileModeRefusesStaleLine(t *testing.T) {
	_, rc, opts := newRC(t, "one\ntwo\n")
	_, err := PlanFileLineEdit(opts, rc, 2, ActionDelete, "", "something else")
	if !errors.Is(err, ErrChangedSincePlan) {
		t.Fatalf("err = %v", err)
	}
	if _, err := PlanFileLineEdit(opts, rc, 9, ActionDelete, "", ""); err == nil {
		t.Fatal("expected out of range error")
	}
}

func TestFileModeRefusesEditThatBreaksSyntax(t *testing.T) {
	home := t.TempDir()
	rc := filepath.Join(home, ".bashrc")
	writeFile(t, rc, "if true; then\nexport PATH=\"/opt/a:$PATH\"\nfi\n")
	opts := SyncOptions{Env: testEnv(home, "bash"), TargetFiles: []string{rc}}
	_, err := PlanFileLineEdit(opts, rc, 2, ActionDelete, "", `export PATH="/opt/a:$PATH"`)
	if err == nil || !strings.Contains(err.Error(), "syntax") {
		t.Fatalf("err = %v", err)
	}
}

func TestFileModeSiblingSyncAddsToOtherShells(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	zsh, bash := filepath.Join(home, ".zshrc"), filepath.Join(home, ".bashrc")
	writeFile(t, zsh, "# z\n")
	writeFile(t, bash, "# b\n")
	line := `export PATH="/opt/n:$PATH"`

	on := SyncOptions{Env: env, TargetFiles: []string{zsh, bash}, SyncSiblingShells: true}
	plan, err := PlanFileLineEdit(on, zsh, 0, ActionAddLine, line, "")
	if err != nil || len(plan.Edits) != 2 {
		t.Fatalf("sync on: edits=%v err=%v", plan, err)
	}
	off := on
	off.SyncSiblingShells = false
	plan, err = PlanFileLineEdit(off, zsh, 0, ActionAddLine, line, "")
	if err != nil || len(plan.Edits) != 1 {
		t.Fatalf("sync off: edits=%v err=%v", plan, err)
	}
}
