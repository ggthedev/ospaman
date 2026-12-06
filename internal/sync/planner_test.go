package sync

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

// planAndApply audits rc with the given live PATH, removes dirs, and applies the plan.
func planAndApply(t *testing.T, env platform.Environment, opts SyncOptions, live []string, remove ...string) (*ChangePlan, audit.AuditReport) {
	t.Helper()
	rep := runAudit(env, live...)
	plan, err := PlanDirectOrder(opts, without(rep.Entries, remove...), rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	return plan, rep
}

func syntaxOK(t *testing.T, shell, path string) bool {
	t.Helper()
	bin, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s not installed", shell)
	}
	return exec.Command(bin, "-n", path).Run() == nil
}

func newRC(t *testing.T, content string) (platform.Environment, string, SyncOptions) {
	t.Helper()
	home := t.TempDir()
	env := testEnv(home, "zsh")
	rc := filepath.Join(home, ".zshrc")
	writeFile(t, rc, content)
	return env, rc, SyncOptions{Env: env, TargetFiles: []string{rc}}
}

// ISS-002: removing /bin must not touch /usr/local/bin or /sbin.
func TestRemoveSegmentRespectsBoundaries(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/usr/local/bin:/sbin:/bin:$PATH\"\n")
	planAndApply(t, env, opts, []string{"/usr/local/bin", "/sbin", "/bin"}, "/bin")
	got := readFile(t, rc)
	if !strings.Contains(got, `export PATH="/usr/local/bin:/sbin:$PATH"`) {
		t.Fatalf("neighbours damaged:\n%s", got)
	}
}

// ISS-003: all removals from one line are applied.
func TestSeveralRemovalsFromOneLine(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/opt/a:/opt/b:/opt/c:$PATH\"\n")
	planAndApply(t, env, opts, []string{"/opt/a", "/opt/b", "/opt/c"}, "/opt/a", "/opt/b")
	got := readFile(t, rc)
	if !strings.Contains(got, `export PATH="/opt/c:$PATH"`) || strings.Contains(got, "/opt/a") || strings.Contains(got, "/opt/b") {
		t.Fatalf("got:\n%s", got)
	}
	if strings.Contains(readFile(t, platform.ManagedScriptPath(env)), "/opt/a") {
		t.Fatal("a removal handled in the rc file should not also be forced through path.sh")
	}
}

func TestRemovalFromSingleLineZshArray(t *testing.T) {
	env, rc, opts := newRC(t, "path=(/opt/a /opt/b $path)\n")
	planAndApply(t, env, opts, []string{"/opt/a", "/opt/b"}, "/opt/a")
	if got := readFile(t, rc); !strings.Contains(got, "path=(/opt/b $path)") {
		t.Fatalf("got:\n%s", got)
	}
}

// A line that also runs other commands must keep them, and must never end up
// assigning an empty PATH.
func TestRemovalOnLineWithOtherCommandKeepsPathNonEmpty(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/opt/old:$PATH\"; export EDITOR=vim\nexport PATH=/opt/bare; export OTHER=1\n")
	planAndApply(t, env, opts, []string{"/opt/old", "/opt/bare"}, "/opt/old", "/opt/bare")
	got := readFile(t, rc)
	for _, bad := range []string{"PATH=;", `PATH="";`, "PATH=\n", `PATH=""`} {
		if strings.Contains(got, bad) {
			t.Fatalf("empty PATH assignment (%q):\n%s", bad, got)
		}
	}
	if !strings.Contains(got, "export EDITOR=vim") || !strings.Contains(got, "export OTHER=1") {
		t.Fatalf("other commands lost:\n%s", got)
	}
	want := "export PATH=\"$PATH\"; export EDITOR=vim\nexport PATH=$PATH; export OTHER=1\n"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("expected the removed directories to be dropped and the other commands kept.\ngot:\n%s\nwant prefix:\n%s", got, want)
	}
}

// A directory whose only origin is the managed path.sh (added earlier through the TUI) must be
// stripped again even when the parent environment, such as tmux or an IDE terminal, still holds it.
func TestRemovingADirectoryThatOnlyPathShProvidesStripsItAgain(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	rc := filepath.Join(home, ".zshrc")
	writeFile(t, rc, "")
	writeFile(t, platform.ManagedScriptPath(env), renderManagedScript([]string{"/opt/x", "/usr/bin"}, nil))
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}

	rep := runAudit(env, "/opt/x", "/usr/bin")
	var origins []audit.Origin
	for _, e := range rep.Entries {
		if e.ExpandedDir == "/opt/x" {
			origins = e.Origins
		}
	}
	if len(origins) != 1 || origins[0].File != platform.ManagedScriptPath(env) {
		t.Fatalf("precondition: /opt/x should come only from path.sh, got %+v", origins)
	}

	plan, err := PlanDirectOrder(opts, without(rep.Entries, "/opt/x"), rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	script := readFile(t, platform.ManagedScriptPath(env))
	if got := parseManagedRemovals(script); len(got) != 1 || got[0] != "/opt/x" {
		t.Fatalf("path.sh must strip /opt/x for shells that inherit it; removals=%q\n%s", got, script)
	}
	for _, sh := range installedShells(t) {
		got := sh.runIn(t, home, "/opt/x:/usr/bin", `. "$HOME/.config/ospaman/path.sh"; printf %s "$PATH"`)
		if got != "/usr/bin" {
			t.Errorf("%s: PATH = %q, want /usr/bin", sh.name, got)
		}
	}
}

// ISS-008: commenting out the only statement of an if block must stay valid shell.
func TestRemovalInsideIfBlockKeepsSyntaxValid(t *testing.T) {
	env, rc, opts := newRC(t, "if [ -d /opt/old ]; then\n  export PATH=\"/opt/old:$PATH\"\nfi\nalias ll='ls -l'\n")
	for _, hard := range []bool{false, true} {
		writeFile(t, rc, "if [ -d /opt/old ]; then\n  export PATH=\"/opt/old:$PATH\"\nfi\nalias ll='ls -l'\n")
		opts.HardDelete = hard
		planAndApply(t, env, opts, []string{"/opt/old", "/usr/bin"}, "/opt/old")
		if !syntaxOK(t, "bash", rc) || !syntaxOK(t, "zsh", rc) {
			t.Fatalf("hardDelete=%v produced invalid syntax:\n%s", hard, readFile(t, rc))
		}
		if !strings.Contains(readFile(t, rc), "alias ll=") {
			t.Fatal("unrelated line lost")
		}
	}
}

// Even for shapes the indentation heuristic misses, a plan that would turn a
// valid file into an invalid one must not be written.
func TestPlanThatWouldBreakSyntaxIsNotWritten(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "bash")
	rc := filepath.Join(home, ".bashrc")
	writeFile(t, rc, "if true; then\nexport PATH=\"/opt/old:$PATH\"\nfi\n")
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}
	plan, _ := planAndApply(t, env, opts, []string{"/opt/old", "/usr/bin"}, "/opt/old")
	if !syntaxOK(t, "bash", rc) {
		t.Fatalf("file no longer valid:\n%s", readFile(t, rc))
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("expected a warning explaining why the rc file was left alone")
	}
	// The removal must still take effect, via path.sh.
	if got := parseManagedRemovals(readFile(t, platform.ManagedScriptPath(env))); len(got) != 1 || got[0] != "/opt/old" {
		t.Fatalf("removal not routed through path.sh: %q", got)
	}
}

// A file that already fails to parse (e.g. zsh syntax checked with bash) must
// not block edits: only a valid-before, invalid-after change is refused.
func TestAlreadyInvalidFileIsStillEditable(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "bash")
	rc := filepath.Join(home, ".bashrc")
	writeFile(t, rc, "if [ \nexport PATH=\"/opt/old:/opt/keep:$PATH\"\n")
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}
	planAndApply(t, env, opts, []string{"/opt/old", "/opt/keep"}, "/opt/old")
	if got := readFile(t, rc); !strings.Contains(got, `export PATH="/opt/keep:$PATH"`) {
		t.Fatalf("got:\n%s", got)
	}
}

// ISS-004: a second plan from the same (now stale) report must not touch unrelated lines.
func TestStaleReportDoesNotEditUnrelatedLines(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/opt/old:$PATH\"\nalias keep_me='ls'\nexport EDITOR=vim\n")
	opts.HardDelete = true
	rep := runAudit(env, "/opt/old", "/usr/bin")
	entries := without(rep.Entries, "/opt/old")

	p1, err := PlanDirectOrder(opts, entries, rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, p1); err != nil {
		t.Fatal(err)
	}
	p2, err := PlanDirectOrder(opts, entries, rep) // same report, file has moved on
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, p2); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, rc)
	if !strings.Contains(got, "alias keep_me='ls'") || !strings.Contains(got, "export EDITOR=vim") {
		t.Fatalf("unrelated lines deleted:\n%s", got)
	}
}

func TestFileChangedSinceAuditIsSkippedWithWarning(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/opt/old:$PATH\"\n")
	rep := runAudit(env, "/opt/old", "/usr/bin")
	writeFile(t, rc, "# user edited meanwhile\nexport PATH=\"/opt/other:$PATH\"\n")
	plan, err := PlanDirectOrder(opts, without(rep.Entries, "/opt/old"), rep)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("expected a warning")
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, rc); !strings.Contains(got, "# user edited meanwhile") || !strings.Contains(got, "/opt/other") {
		t.Fatalf("user's edit damaged:\n%s", got)
	}
}

func TestUnreadableFileProducesWarning(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/opt/old:$PATH\"\n")
	rep := runAudit(env, "/opt/old", "/usr/bin")
	if err := os.Remove(rc); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanDirectOrder(opts, without(rep.Entries, "/opt/old"), rep)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("expected a warning for the vanished file")
	}
}

// A directory that is also provided by a root-owned file must still be stripped.
func TestRemovalAlsoRoutedThroughPathShWhenAnOriginIsNotEditable(t *testing.T) {
	env, rc, opts := newRC(t, "export PATH=\"/opt/sys:$PATH\"\n")
	writeFile(t, filepath.Join(env.HomeDir, "root/etc/paths"), "/opt/sys\n/usr/bin\n")
	planAndApply(t, env, opts, []string{"/opt/sys", "/usr/bin"}, "/opt/sys")
	if strings.HasPrefix(readFile(t, rc), "export PATH=") {
		t.Fatal("rc line should be disabled")
	}
	if got := parseManagedRemovals(readFile(t, platform.ManagedScriptPath(env))); len(got) != 1 || got[0] != "/opt/sys" {
		t.Fatalf("path.sh removals = %q", got)
	}
}

func TestPlanOrderIsDeterministic(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	var targets []string
	for _, n := range []string{".zshrc", ".zprofile", ".bashrc"} {
		p := filepath.Join(home, n)
		writeFile(t, p, "export PATH=\"/opt/old:$PATH\"\n")
		targets = append(targets, p)
	}
	rep := runAudit(env, "/opt/old")
	var first []string
	for i := 0; i < 5; i++ {
		plan, err := PlanDirectOrder(SyncOptions{Env: env, TargetFiles: targets}, nil, rep)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, e := range plan.Edits {
			paths = append(paths, e.Path)
		}
		if i == 0 {
			first = paths
		} else if strings.Join(paths, ",") != strings.Join(first, ",") {
			t.Fatalf("order changed: %v vs %v", paths, first)
		}
	}
}
