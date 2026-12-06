package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

// ISS-001: _pe_remove must work in sh, bash and zsh.
func TestManagedScriptRemovesAndPrependsInEveryShell(t *testing.T) {
	home := t.TempDir()
	script := filepath.Join(home, "path.sh")
	writeFile(t, script, renderManagedScript([]string{"/first"}, []string{"/gone"}))
	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			got := sh.runIn(t, home, "/usr/bin:/gone:/first:/bin", `. "$HOME/path.sh"; printf %s "$PATH"`)
			if want := "/first:/usr/bin:/bin"; got != want {
				t.Fatalf("PATH = %q, want %q", got, want)
			}
		})
	}
}

// ISS-009: hostile directory names must never execute or break parsing.
func TestManagedScriptTreatsDirectoryNamesAsData(t *testing.T) {
	hostile := []string{
		`/tmp/x$(touch "$HOME/marker")`,
		"/tmp/x`touch $HOME/marker`",
		`/tmp/has"quote`,
		"/tmp/it's",
		"/tmp/with space",
		`/tmp/back\slash`,
		"/tmp/semi;touch $HOME/marker",
	}
	for _, dir := range hostile {
		home := t.TempDir()
		writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript([]string{dir}, []string{dir + "-gone"}))
		for _, sh := range installedShells(t) {
			t.Run(sh.name+"/"+dir, func(t *testing.T) {
				got := sh.runIn(t, home, "/usr/bin:/bin", `. "$HOME/path.sh"; printf %s "$PATH"`)
				if want := dir + ":/usr/bin:/bin"; got != want {
					t.Fatalf("PATH = %q, want %q", got, want)
				}
				if _, err := os.Stat(filepath.Join(home, "marker")); err == nil {
					t.Fatal("command inside directory name was executed")
				}
			})
		}
	}
}

func TestManagedScriptKeepsLeadingHomeExpandable(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript([]string{"$HOME/my tools"}, nil))
	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			got := sh.runIn(t, home, "/usr/bin", `. "$HOME/path.sh"; printf %s "$PATH"`)
			if want := home + "/my tools:/usr/bin"; got != want {
				t.Fatalf("PATH = %q, want %q", got, want)
			}
		})
	}
}

func TestManagedScriptDoesNotLeakHelpersOrVariables(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript([]string{"/a"}, []string{"/b"}))
	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			got := sh.runIn(t, home, "/usr/bin", `. "$HOME/path.sh"; printf '%s|%s|%s|%s|%s|' "${_pe_new-unset}" "${_pe_rest-unset}" "${_pe_d-unset}" "${_pe_t-unset}" "${_pe_c-unset}"; printf "%s|%s|" "${_pe_front-unset}" "${_pe_drop-unset}"; command -v _pe_remove _pe_prepend >/dev/null 2>&1 && echo helpers-leaked || echo helpers-gone`)
			if got != "unset|unset|unset|unset|unset|unset|unset|helpers-gone\n" {
				t.Fatalf("leaked state: %q", got)
			}
		})
	}
}

// Old path.sh files use the `_pe_prepend "dir"` form; both forms must be read back.
func TestParseManagedRemovalsReadsOldAndNewForms(t *testing.T) {
	content := "#!/usr/bin/env sh\n" +
		"_pe_remove() {\n  _pe_new=\"\"\n}\n\n" +
		"_pe_remove \"/opt/old-form\"\n" +
		"_pe_remove \"$HOME/old-home\"\n" +
		"_pe_remove '/opt/new form'\n" +
		"_pe_remove \"$HOME\"'/new-home'\n" +
		"_pe_prepend \"/opt/keep\"\n"
	got := parseManagedRemovals(content)
	want := []string{"/opt/old-form", "$HOME/old-home", "/opt/new form", "$HOME/new-home"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

// ISS-006: a removal made in one session must survive later applies.
func TestRemovalsOfSystemEntriesSurviveNextApply(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	rc := filepath.Join(home, ".zshrc")
	writeFile(t, rc, "")
	writeFile(t, filepath.Join(home, "root/etc/paths"), "/opt/sys\n/usr/bin\n")
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}

	rep := runAudit(env, "/opt/sys", "/usr/bin")
	p1, err := PlanDirectOrder(opts, without(rep.Entries, "/opt/sys"), rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, p1); err != nil {
		t.Fatal(err)
	}

	// New session: /opt/sys is already stripped from PATH.
	rep2 := runAudit(env, "/usr/bin")
	p2, err := PlanDirectOrder(opts, rep2.Entries, rep2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, p2); err != nil {
		t.Fatal(err)
	}
	got := parseManagedRemovals(readFile(t, platform.ManagedScriptPath(env)))
	if !reflect.DeepEqual(got, []string{"/opt/sys"}) {
		t.Fatalf("removals after second apply = %q", got)
	}
}

func TestReAddingADirectoryClearsItsRemoval(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	rc := filepath.Join(home, ".zshrc")
	writeFile(t, rc, "")
	writeFile(t, platform.ManagedScriptPath(env), "_pe_remove \"/opt/sys\"\n_pe_prepend \"/usr/bin\"\n")
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}

	rep := runAudit(env, "/usr/bin")
	desired := append([]audit.PathEntry{{ExpandedDir: "/opt/sys"}}, rep.Entries...)
	plan, err := PlanDirectOrder(opts, desired, rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	if got := parseManagedRemovals(readFile(t, platform.ManagedScriptPath(env))); len(got) != 0 {
		t.Fatalf("removal not cleared: %q", got)
	}
}

// The first apply after upgrading must keep removals written in the old format.
func TestOldFormatManagedScriptRemovalsAreCarriedForward(t *testing.T) {
	home := t.TempDir()
	env := testEnv(home, "zsh")
	rc := filepath.Join(home, ".zshrc")
	writeFile(t, rc, "")
	writeFile(t, platform.ManagedScriptPath(env), "_pe_remove \"/opt/legacy\"\n_pe_prepend \"/usr/bin\"\n")
	opts := SyncOptions{Env: env, TargetFiles: []string{rc}}

	rep := runAudit(env, "/usr/bin")
	plan, err := PlanDirectOrder(opts, rep.Entries, rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(env, plan); err != nil {
		t.Fatal(err)
	}
	got := parseManagedRemovals(readFile(t, platform.ManagedScriptPath(env)))
	if !reflect.DeepEqual(got, []string{"/opt/legacy"}) {
		t.Fatalf("legacy removal lost: %q", got)
	}
}

// Real PATHs contain entries with trailing slashes (e.g. ~/scripts/tools/); the
// removal is recorded as a cleaned path and must still match them, and a prepend must not
// leave a duplicate behind.
func TestManagedScriptMatchesEntriesWithTrailingSlashes(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript([]string{"/first"}, []string{"/gone", "/Applications/Has Space/bin"}))
	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			start := "/usr/bin:/gone/:/first//:/Applications/Has Space/bin/:/bin"
			got := sh.runIn(t, home, start, `. "$HOME/path.sh"; printf %s "$PATH"`)
			if want := "/first:/usr/bin:/bin"; got != want {
				t.Fatalf("PATH = %q, want %q", got, want)
			}
		})
	}
}

func TestManagedScriptNeverEmptiesPathWhenRemovingRoot(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript(nil, []string{"/"}))
	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			got := sh.runIn(t, home, "/usr/bin:/:/bin", `. "$HOME/path.sh"; printf %s "$PATH"`)
			if got != "/usr/bin:/bin" {
				t.Fatalf("PATH = %q", got)
			}
		})
	}
}

// Sourcing path.sh is on the critical path of every new shell, so it must stay cheap even with a
// realistic number of directories. The first version called a PATH-walking helper once per
// directory (~100 ms per source); this guards against that shape coming back.
func TestManagedScriptIsFastWithARealisticPath(t *testing.T) {
	if testing.Short() {
		t.Skip("timing guard: skipped with -short (for example under CPU emulation)")
	}
	var dirs, removed, pathParts []string
	for i := range 40 {
		d := fmt.Sprintf("/opt/tool%02d/bin", i)
		dirs = append(dirs, d)
		pathParts = append(pathParts, d)
	}
	for i := range 6 {
		removed = append(removed, fmt.Sprintf("/opt/old%d/bin", i))
		pathParts = append(pathParts, fmt.Sprintf("/opt/old%d/bin/", i))
	}
	pathParts = append(pathParts, "/usr/bin", "/bin")
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript(dirs, removed))
	start := strings.Join(pathParts, ":")

	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			const reps = 20
			script := fmt.Sprintf(`base=$PATH; i=0; while [ $i -lt %d ]; do PATH=$base; . "$HOME/path.sh"; i=$((i+1)); done; printf %%s "$PATH"`, reps)
			t0 := time.Now()
			got := sh.runIn(t, home, start, script)
			per := time.Since(t0) / reps
			if per > 25*time.Millisecond {
				t.Fatalf("sourcing path.sh costs %s per shell start; want well under 25ms", per)
			}
			want := strings.Join(dirs, ":") + ":/usr/bin:/bin"
			if got != want {
				t.Fatalf("PATH = %q\nwant   %q", got, want)
			}
		})
	}
}

// Matching uses a string pattern internally; glob characters in a directory name must stay literal.
func TestManagedScriptTreatsGlobCharactersLiterally(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "path.sh"), renderManagedScript([]string{"/opt/a*b", "/opt/q?"}, []string{"/opt/[x]"}))
	for _, sh := range installedShells(t) {
		t.Run(sh.name, func(t *testing.T) {
			// /opt/aXb would match the glob /opt/a*b, /opt/qz would match /opt/q?, /opt/x the class [x].
			got := sh.runIn(t, home, "/opt/aXb:/opt/qz:/opt/x:/opt/[x]:/usr/bin", `. "$HOME/path.sh"; printf %s "$PATH"`)
			if want := "/opt/a*b:/opt/q?:/opt/aXb:/opt/qz:/opt/x:/usr/bin"; got != want {
				t.Fatalf("PATH = %q, want %q", got, want)
			}
		})
	}
}
